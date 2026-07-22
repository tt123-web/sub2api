package repository

import (
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBuildGameRunReportWhere(t *testing.T) {
	from := time.Date(2026, time.July, 21, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	where, args := buildGameRunReportWhere(service.GameRunReportFilter{
		GameName: "PP_美式",
		StopType: service.GameRunStopTypeAbnormal,
		From:     &from,
		To:       &to,
	})

	require.True(t, strings.HasPrefix(where, "WHERE 1 = 1"))
	require.Contains(t, where, "game_name ILIKE $1")
	require.Contains(t, where, "stop_type = $2")
	require.Contains(t, where, "reported_at >= $3")
	require.Contains(t, where, "reported_at <= $4")
	require.Equal(t, []any{"%PP_美式%", service.GameRunStopTypeAbnormal, from, to}, args)
}

func TestBuildGameRunReportWhereEmpty(t *testing.T) {
	where, args := buildGameRunReportWhere(service.GameRunReportFilter{})
	require.Equal(t, "WHERE 1 = 1", where)
	require.Empty(t, args)
}

type gameRunReportScanStub struct {
	values []any
}

func (s gameRunReportScanStub) Scan(dest ...any) error {
	for i := range dest {
		switch value := dest[i].(type) {
		case *int64:
			*value = s.values[i].(int64)
		case *string:
			*value = s.values[i].(string)
		case *float64:
			*value = s.values[i].(float64)
		case *int:
			*value = s.values[i].(int)
		case interface{ Scan(any) error }:
			if err := value.Scan(s.values[i]); err != nil {
				return err
			}
		case *time.Time:
			*value = s.values[i].(time.Time)
		default:
			return nil
		}
	}
	return nil
}

func TestScanGameRunReport(t *testing.T) {
	reported := time.Date(2026, time.July, 21, 1, 2, 3, 0, time.UTC)
	received := reported.Add(time.Minute)
	balance := 100.25
	item, err := scanGameRunReport(gameRunReportScanStub{values: []any{
		int64(7), "6ba7b810-9dad-11d1-80b4-00c04fd430c8", "PP_美式",
		"abnormal", "transport closed", 12.5, balance, 4, reported, received,
	}})

	require.NoError(t, err)
	require.Equal(t, int64(7), item.ID)
	require.Equal(t, "PP_美式", item.GameName)
	require.NotNil(t, item.Balance)
	require.Equal(t, balance, *item.Balance)
	require.Equal(t, reported, item.ReportedAt)
	require.Equal(t, received, item.ReceivedAt)
}
