package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

type gameRunReportRetentionRepo struct {
	report          GameRunReport
	retentionBefore time.Time
}

func (r *gameRunReportRetentionRepo) Create(
	_ context.Context,
	report GameRunReport,
	retentionBefore time.Time,
) (bool, error) {
	r.report = report
	r.retentionBefore = retentionBefore
	return true, nil
}

func (r *gameRunReportRetentionRepo) List(
	context.Context,
	pagination.PaginationParams,
	GameRunReportFilter,
) ([]GameRunReport, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func TestGameRunReportRecordUsesThreeDayRetention(t *testing.T) {
	repo := &gameRunReportRetentionRepo{}
	service := NewGameRunReportService(repo)
	before := time.Now().UTC()
	created, err := service.Record(context.Background(), GameRunReportInput{
		ReportID:   "de4a638b-8fad-4ee8-a60d-00d52f84b9d7",
		GameName:   "test-game",
		StopType:   GameRunStopTypeManual,
		ReportedAt: before,
	})
	after := time.Now().UTC()
	if err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	if !created {
		t.Fatal("Record() created = false, want true")
	}
	if repo.report.ReceivedAt.Before(before) || repo.report.ReceivedAt.After(after) {
		t.Fatalf("ReceivedAt = %v, want between %v and %v", repo.report.ReceivedAt, before, after)
	}
	want := repo.report.ReceivedAt.Add(-3 * 24 * time.Hour)
	if !repo.retentionBefore.Equal(want) {
		t.Fatalf("retentionBefore = %v, want %v", repo.retentionBefore, want)
	}
}
