package service

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizePandaRelayLogRedactsSensitiveData(t *testing.T) {
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	item, err := normalizePandaRelayLog(PandaRelayLogInput{
		EventID:       strings.Repeat("a", 32),
		Timestamp:     now.UnixMilli(),
		Level:         "warn",
		Event:         "Order Refresh Failed",
		LicenseID:     "abcdef123456",
		TenantID:      "tenant-test",
		AccountSuffix: "043887",
		Operation:     "settled",
		Message:       `跟单账号 15520006345 刷新失败 token=secret-value payload={"authorization":"json-secret"} code=0403001`,
		Context: map[string]any{
			"attempt":     float64(2),
			"device_id":   strings.Repeat("d", 64),
			"key_version": float64(3),
			"nested": map[string]any{
				"authorization": "Bearer secret-value",
			},
		},
	}, now)
	if err != nil {
		t.Fatalf("normalize log: %v", err)
	}
	if item.Level != "warning" {
		t.Fatalf("level = %q, want warning", item.Level)
	}
	if item.Event != "order_refresh_failed" {
		t.Fatalf("event = %q", item.Event)
	}
	if item.LicenseID != "ABCDEF123456" {
		t.Fatalf("license id = %q", item.LicenseID)
	}
	if strings.Contains(item.Message, "secret-value") {
		t.Fatalf("message was not redacted: %q", item.Message)
	}
	if strings.Contains(item.Message, "json-secret") {
		t.Fatalf("json credential was not redacted: %q", item.Message)
	}
	if strings.Contains(item.Message, "15520006345") {
		t.Fatalf("long account id was not redacted: %q", item.Message)
	}
	if !strings.Contains(item.Message, "***006345") {
		t.Fatalf("account suffix was not retained: %q", item.Message)
	}
	if item.Context["device_id"] != "<redacted>" {
		t.Fatalf("device id was not redacted: %#v", item.Context)
	}
	if item.Context["key_version"] != float64(3) {
		t.Fatalf("safe key version was removed: %#v", item.Context)
	}
	nested, ok := item.Context["nested"].(map[string]any)
	if !ok || nested["authorization"] != "<redacted>" {
		t.Fatalf("nested authorization was not redacted: %#v", item.Context)
	}
}

func TestNormalizePandaRelayLogRejectsInvalidEventID(t *testing.T) {
	_, err := normalizePandaRelayLog(PandaRelayLogInput{
		EventID:   "not-an-event-id",
		Timestamp: time.Now().UnixMilli(),
		Message:   "test",
	}, time.Now())
	if err == nil {
		t.Fatal("expected invalid event id to be rejected")
	}
}

func TestNormalizePandaRelayLogUsesServerTimeForSkewedClock(t *testing.T) {
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	item, err := normalizePandaRelayLog(PandaRelayLogInput{
		EventID:   strings.Repeat("b", 32),
		Timestamp: now.Add(24 * time.Hour).UnixMilli(),
		Message:   "test",
	}, now)
	if err != nil {
		t.Fatalf("normalize log: %v", err)
	}
	if !item.ReportedAt.Equal(now) {
		t.Fatalf("reported at = %v, want %v", item.ReportedAt, now)
	}
}

func TestNormalizePandaRelayLogAppliesTenDayRetentionWindow(t *testing.T) {
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	insideWindow := now.Add(-10*24*time.Hour + time.Second)
	outsideWindow := now.Add(-10*24*time.Hour - time.Second)

	inside, err := normalizePandaRelayLog(PandaRelayLogInput{
		EventID:   strings.Repeat("c", 32),
		Timestamp: insideWindow.UnixMilli(),
		Message:   "inside retention window",
	}, now)
	if err != nil {
		t.Fatalf("normalize inside-window log: %v", err)
	}
	if !inside.ReportedAt.Equal(insideWindow) {
		t.Fatalf("inside-window reported at = %v, want %v", inside.ReportedAt, insideWindow)
	}

	outside, err := normalizePandaRelayLog(PandaRelayLogInput{
		EventID:   strings.Repeat("d", 32),
		Timestamp: outsideWindow.UnixMilli(),
		Message:   "outside retention window",
	}, now)
	if err != nil {
		t.Fatalf("normalize outside-window log: %v", err)
	}
	if !outside.ReportedAt.Equal(now) {
		t.Fatalf("outside-window reported at = %v, want server time %v", outside.ReportedAt, now)
	}
	if pandaRelayLogRetention != 10*24*time.Hour {
		t.Fatalf("retention = %v, want 10 days", pandaRelayLogRetention)
	}
}
