package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestGameRunReportCreateDeletesExpiredRowsInTransaction(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)
	cutoff := now.Add(-3 * 24 * time.Hour)
	mock.ExpectBegin()
	mock.ExpectExec(`(?s)INSERT INTO game_run_reports`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM game_run_reports WHERE received_at < $1`)).
		WithArgs(cutoff).
		WillReturnResult(sqlmock.NewResult(0, 4))
	mock.ExpectCommit()

	repo := NewGameRunReportRepository(db)
	created, err := repo.Create(context.Background(), service.GameRunReport{
		ReportID:   "de4a638b-8fad-4ee8-a60d-00d52f84b9d7",
		GameName:   "test-game",
		StopType:   service.GameRunStopTypeManual,
		ReportedAt: now,
		ReceivedAt: now,
	}, cutoff)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if !created {
		t.Fatal("Create() created = false, want true")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
