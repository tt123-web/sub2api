package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const gameRunReportColumns = `
	id, report_id, game_name, stop_type, stop_reason, turnover,
	balance, rounds, reported_at, received_at`

type gameRunReportRepository struct {
	db *sql.DB
}

func NewGameRunReportRepository(db *sql.DB) service.GameRunReportRepository {
	return &gameRunReportRepository{db: db}
}

func (r *gameRunReportRepository) Create(
	ctx context.Context,
	report service.GameRunReport,
	retentionBefore time.Time,
) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO game_run_reports (
			report_id, game_name, stop_type, stop_reason, turnover,
			balance, rounds, reported_at, received_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (report_id) DO NOTHING`,
		report.ReportID,
		report.GameName,
		report.StopType,
		report.StopReason,
		report.Turnover,
		report.Balance,
		report.Rounds,
		report.ReportedAt,
		report.ReceivedAt,
	)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM game_run_reports WHERE received_at < $1`,
		retentionBefore,
	); err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *gameRunReportRepository) List(
	ctx context.Context,
	params pagination.PaginationParams,
	filter service.GameRunReportFilter,
) ([]service.GameRunReport, *pagination.PaginationResult, error) {
	where, args := buildGameRunReportWhere(filter)

	var total int64
	if err := r.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM game_run_reports `+where,
		args...,
	).Scan(&total); err != nil {
		return nil, nil, err
	}

	limit := params.Limit()
	page := params.Page
	if page < 1 {
		page = 1
	}
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(
		`SELECT %s FROM game_run_reports %s
		 ORDER BY reported_at DESC, id DESC LIMIT $%d OFFSET $%d`,
		gameRunReportColumns,
		where,
		len(args)-1,
		len(args),
	)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	items := make([]service.GameRunReport, 0, limit)
	for rows.Next() {
		item, err := scanGameRunReport(rows)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	pages := int(math.Ceil(float64(total) / float64(limit)))
	if pages < 1 {
		pages = 1
	}
	return items, &pagination.PaginationResult{
		Total: total, Page: page, PageSize: limit, Pages: pages,
	}, nil
}

func buildGameRunReportWhere(
	filter service.GameRunReportFilter,
) (string, []any) {
	clauses := []string{"1 = 1"}
	args := make([]any, 0, 4)
	add := func(clause string, value any) {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf(clause, len(args)))
	}
	if filter.GameName != "" {
		add(`game_name ILIKE $%d`, "%"+filter.GameName+"%")
	}
	if filter.StopType != "" {
		add(`stop_type = $%d`, filter.StopType)
	}
	if filter.From != nil {
		add(`reported_at >= $%d`, filter.From.UTC())
	}
	if filter.To != nil {
		add(`reported_at <= $%d`, filter.To.UTC())
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}

type gameRunReportScanner interface {
	Scan(dest ...any) error
}

func scanGameRunReport(
	scanner gameRunReportScanner,
) (service.GameRunReport, error) {
	var item service.GameRunReport
	var balance sql.NullFloat64
	err := scanner.Scan(
		&item.ID,
		&item.ReportID,
		&item.GameName,
		&item.StopType,
		&item.StopReason,
		&item.Turnover,
		&balance,
		&item.Rounds,
		&item.ReportedAt,
		&item.ReceivedAt,
	)
	if err != nil {
		return service.GameRunReport{}, err
	}
	if balance.Valid {
		value := balance.Float64
		item.Balance = &value
	}
	return item, nil
}
