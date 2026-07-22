package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type gameRunReportRepoStub struct {
	report   GameRunReport
	accepted bool
}

func (s *gameRunReportRepoStub) Create(
	_ context.Context,
	report GameRunReport,
) (bool, error) {
	s.report = report
	return s.accepted, nil
}

func (s *gameRunReportRepoStub) List(
	_ context.Context,
	_ pagination.PaginationParams,
	_ GameRunReportFilter,
) ([]GameRunReport, *pagination.PaginationResult, error) {
	return nil, &pagination.PaginationResult{}, nil
}

func TestGameRunReportRecordNormalizesAndStores(t *testing.T) {
	repo := &gameRunReportRepoStub{accepted: true}
	svc := NewGameRunReportService(repo)
	balance := 123.45
	reportedAt := time.Date(
		2026, time.July, 21, 8, 30, 0, 0,
		time.FixedZone("CST", 8*60*60),
	)

	accepted, err := svc.Record(context.Background(), GameRunReportInput{
		ReportID:   "6ba7b810-9dad-11d1-80b4-00c04fd430c8",
		GameName:   " PT_American ",
		StopType:   " ABNORMAL ",
		StopReason: " transport closed ",
		Turnover:   12.345,
		Balance:    &balance,
		Rounds:     6,
		ReportedAt: reportedAt,
	})

	require.NoError(t, err)
	require.True(t, accepted)
	require.Equal(t, "PT_American", repo.report.GameName)
	require.Equal(t, GameRunStopTypeAbnormal, repo.report.StopType)
	require.Equal(t, "transport closed", repo.report.StopReason)
	require.Equal(t, 12.35, repo.report.Turnover)
	require.Equal(t, reportedAt.UTC(), repo.report.ReportedAt)
	require.False(t, repo.report.ReceivedAt.IsZero())
}

func TestGameRunReportRejectsInvalidInput(t *testing.T) {
	now := time.Now()
	tests := []GameRunReportInput{
		{ReportID: "bad", GameName: "PT", StopType: "manual", ReportedAt: now},
		{ReportID: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", StopType: "manual", ReportedAt: now},
		{ReportID: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", GameName: "PT", StopType: "other", ReportedAt: now},
		{ReportID: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", GameName: "PT", StopType: "manual", Turnover: -1, ReportedAt: now},
		{ReportID: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", GameName: "PT", StopType: "manual", Rounds: -1, ReportedAt: now},
		{ReportID: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", GameName: "PT", StopType: "manual"},
	}

	for _, input := range tests {
		_, err := NewGameRunReportService(
			&gameRunReportRepoStub{},
		).Record(context.Background(), input)
		require.Error(t, err)
	}
}
