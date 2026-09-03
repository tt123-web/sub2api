package service

import (
	"context"
	"math"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/google/uuid"
)

const (
	GameRunStopTypeManual   = "manual"
	GameRunStopTypeAbnormal = "abnormal"
	gameRunReportRetention  = 3 * 24 * time.Hour
)

type GameRunReport struct {
	ID         int64     `json:"id"`
	ReportID   string    `json:"report_id"`
	GameName   string    `json:"game_name"`
	StopType   string    `json:"stop_type"`
	StopReason string    `json:"stop_reason"`
	Turnover   float64   `json:"turnover"`
	Balance    *float64  `json:"balance"`
	Rounds     int       `json:"rounds"`
	ReportedAt time.Time `json:"reported_at"`
	ReceivedAt time.Time `json:"received_at"`
}

type GameRunReportInput struct {
	ReportID   string    `json:"report_id"`
	GameName   string    `json:"game_name"`
	StopType   string    `json:"stop_type"`
	StopReason string    `json:"stop_reason"`
	Turnover   float64   `json:"turnover"`
	Balance    *float64  `json:"balance"`
	Rounds     int       `json:"rounds"`
	ReportedAt time.Time `json:"reported_at"`
}

type GameRunReportFilter struct {
	GameName string
	StopType string
	From     *time.Time
	To       *time.Time
}

type GameRunReportRepository interface {
	Create(ctx context.Context, report GameRunReport, retentionBefore time.Time) (bool, error)
	List(
		ctx context.Context,
		params pagination.PaginationParams,
		filter GameRunReportFilter,
	) ([]GameRunReport, *pagination.PaginationResult, error)
}

type GameRunReportService struct {
	repo GameRunReportRepository
}

func NewGameRunReportService(repo GameRunReportRepository) *GameRunReportService {
	return &GameRunReportService{repo: repo}
}

func (s *GameRunReportService) Record(
	ctx context.Context,
	input GameRunReportInput,
) (bool, error) {
	input.ReportID = strings.TrimSpace(input.ReportID)
	input.GameName = strings.TrimSpace(input.GameName)
	input.StopType = strings.ToLower(strings.TrimSpace(input.StopType))
	input.StopReason = strings.TrimSpace(input.StopReason)

	if _, err := uuid.Parse(input.ReportID); err != nil {
		return false, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_ID",
			"report_id must be a UUID",
		)
	}
	if input.GameName == "" || len(input.GameName) > 100 {
		return false, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_GAME",
			"game_name must contain 1 to 100 characters",
		)
	}
	if input.StopType != GameRunStopTypeManual &&
		input.StopType != GameRunStopTypeAbnormal {
		return false, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_STOP_TYPE",
			"stop_type must be manual or abnormal",
		)
	}
	if len(input.StopReason) > 500 {
		return false, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_REASON",
			"stop_reason must not exceed 500 characters",
		)
	}
	if input.Turnover < 0 || math.IsNaN(input.Turnover) ||
		math.IsInf(input.Turnover, 0) {
		return false, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_TURNOVER",
			"turnover must be a finite non-negative number",
		)
	}
	if input.Balance != nil &&
		(math.IsNaN(*input.Balance) || math.IsInf(*input.Balance, 0)) {
		return false, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_BALANCE",
			"balance must be a finite number",
		)
	}
	if input.Rounds < 0 {
		return false, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_ROUNDS",
			"rounds must be non-negative",
		)
	}
	if input.ReportedAt.IsZero() {
		return false, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_TIME",
			"reported_at is required",
		)
	}

	receivedAt := time.Now().UTC()
	return s.repo.Create(ctx, GameRunReport{
		ReportID:   input.ReportID,
		GameName:   input.GameName,
		StopType:   input.StopType,
		StopReason: input.StopReason,
		Turnover:   math.Round(input.Turnover*100) / 100,
		Balance:    input.Balance,
		Rounds:     input.Rounds,
		ReportedAt: input.ReportedAt.UTC(),
		ReceivedAt: receivedAt,
	}, receivedAt.Add(-gameRunReportRetention))
}

func (s *GameRunReportService) List(
	ctx context.Context,
	params pagination.PaginationParams,
	filter GameRunReportFilter,
) ([]GameRunReport, *pagination.PaginationResult, error) {
	filter.GameName = strings.TrimSpace(filter.GameName)
	filter.StopType = strings.ToLower(strings.TrimSpace(filter.StopType))
	if filter.StopType != "" &&
		filter.StopType != GameRunStopTypeManual &&
		filter.StopType != GameRunStopTypeAbnormal {
		return nil, nil, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_STOP_TYPE",
			"stop_type must be manual or abnormal",
		)
	}
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return nil, nil, infraerrors.BadRequest(
			"GAME_RUN_REPORT_INVALID_TIME_RANGE",
			"from must be before to",
		)
	}
	return s.repo.List(ctx, params, filter)
}
