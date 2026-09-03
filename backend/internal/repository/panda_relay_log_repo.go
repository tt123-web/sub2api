package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const pandaRelayLogColumns = `
	id, event_id, reported_at, received_at, level, event, license_id,
	tenant_id, account_suffix, operation, code, message, context`

func (r *pandaLicenseRepository) IngestLogs(
	ctx context.Context,
	items []service.PandaRelayLog,
	retentionBefore time.Time,
) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	accepted := 0
	for i := range items {
		contextData, err := json.Marshal(items[i].Context)
		if err != nil {
			return 0, err
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO panda_relay_logs (
				event_id, reported_at, received_at, level, event, license_id,
				tenant_id, account_suffix, operation, code, message, context
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (event_id) DO NOTHING`,
			items[i].EventID, items[i].ReportedAt, items[i].ReceivedAt,
			items[i].Level, items[i].Event, items[i].LicenseID,
			items[i].TenantID, items[i].AccountSuffix, items[i].Operation,
			items[i].Code, items[i].Message, contextData,
		)
		if err != nil {
			return 0, err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		accepted += int(rows)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM panda_relay_logs WHERE received_at < $1`, retentionBefore,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return accepted, nil
}

func (r *pandaLicenseRepository) ListLogs(
	ctx context.Context,
	params pagination.PaginationParams,
	filter service.PandaRelayLogFilter,
) ([]service.PandaRelayLog, *pagination.PaginationResult, error) {
	where, args := buildPandaRelayLogWhere(filter)
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM panda_relay_logs `+where, args...).Scan(&total); err != nil {
		return nil, nil, err
	}

	sortColumns := map[string]string{
		"reported_at": "reported_at",
		"received_at": "received_at",
		"level":       "level",
		"event":       "event",
		"tenant_id":   "tenant_id",
	}
	sortColumn := sortColumns[params.SortBy]
	if sortColumn == "" {
		sortColumn = "reported_at"
	}
	sortOrder := strings.ToUpper(params.NormalizedSortOrder(pagination.SortOrderDesc))
	limit := params.Limit()
	page := params.Page
	if page < 1 {
		page = 1
	}
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(
		`SELECT %s FROM panda_relay_logs %s ORDER BY %s %s, id DESC LIMIT $%d OFFSET $%d`,
		pandaRelayLogColumns, where, sortColumn, sortOrder, len(args)-1, len(args),
	)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items := make([]service.PandaRelayLog, 0, limit)
	for rows.Next() {
		item, err := scanPandaRelayLog(rows)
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

func (r *pandaLicenseRepository) ClearLogs(ctx context.Context) (int64, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM panda_relay_logs`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func scanPandaRelayLog(scanner pandaRowScanner) (service.PandaRelayLog, error) {
	var item service.PandaRelayLog
	var contextData []byte
	err := scanner.Scan(
		&item.ID, &item.EventID, &item.ReportedAt, &item.ReceivedAt,
		&item.Level, &item.Event, &item.LicenseID, &item.TenantID,
		&item.AccountSuffix, &item.Operation, &item.Code, &item.Message,
		&contextData,
	)
	if err != nil {
		return service.PandaRelayLog{}, err
	}
	item.Context = map[string]any{}
	if len(contextData) > 0 {
		if err := json.Unmarshal(contextData, &item.Context); err != nil {
			return service.PandaRelayLog{}, err
		}
	}
	return item, nil
}

func buildPandaRelayLogWhere(filter service.PandaRelayLogFilter) (string, []any) {
	clauses := []string{"1 = 1"}
	args := make([]any, 0, 6)
	add := func(clause string, value any) {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf(clause, len(args)))
	}
	if filter.Search != "" {
		args = append(args, "%"+filter.Search+"%")
		index := len(args)
		clauses = append(clauses, fmt.Sprintf(
			`(message ILIKE $%d OR event ILIKE $%d OR code ILIKE $%d OR tenant_id ILIKE $%d OR license_id ILIKE $%d OR account_suffix ILIKE $%d)`,
			index, index, index, index, index, index,
		))
	}
	if filter.Level != "" {
		add(`level = $%d`, filter.Level)
	}
	if filter.TenantID != "" {
		add(`tenant_id ILIKE $%d`, "%"+filter.TenantID+"%")
	}
	if filter.Event != "" {
		add(`event = $%d`, filter.Event)
	}
	if filter.From != nil {
		add(`reported_at >= $%d`, *filter.From)
	}
	if filter.To != nil {
		add(`reported_at <= $%d`, *filter.To)
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}
