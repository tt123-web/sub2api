package service

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

const (
	maxPandaRelayLogBatch   = 100
	pandaRelayLogRetention  = 30 * 24 * time.Hour
	maxPandaRelayLogContext = 4096
	maxPandaRelayLogMessage = 1000
)

var (
	ErrPandaRelayLogsInvalid = infraerrors.BadRequest(
		"PANDA_RELAY_LOGS_INVALID", "日志数据无效",
	)
	pandaBearerPattern      = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]+`)
	pandaSecretPattern      = regexp.MustCompile(`(?i)((?:token|authorization|license[_-]?key|secret|password|cookie|device[_-]?id)\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s,;]+)`)
	pandaJWTTextPattern     = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{12,}\.[A-Za-z0-9_-]{12,}\.[A-Za-z0-9_-]{8,}`)
	pandaPlainKeyPattern    = regexp.MustCompile(`(?i)PR-[A-F0-9]{12}-[A-Za-z0-9_-]{16,}`)
	pandaLongNumericPattern = regexp.MustCompile(`[0-9]{8,18}`)
)

type PandaRelayLogInput struct {
	EventID       string         `json:"event_id"`
	Timestamp     int64          `json:"timestamp"`
	Level         string         `json:"level"`
	Event         string         `json:"event"`
	LicenseID     string         `json:"license_id"`
	TenantID      string         `json:"tenant_id"`
	AccountSuffix string         `json:"account_suffix"`
	Operation     string         `json:"operation"`
	Code          string         `json:"code"`
	Message       string         `json:"message"`
	Context       map[string]any `json:"context"`
}

type PandaRelayLog struct {
	ID            int64          `json:"id"`
	EventID       string         `json:"event_id"`
	ReportedAt    time.Time      `json:"reported_at"`
	ReceivedAt    time.Time      `json:"received_at"`
	Level         string         `json:"level"`
	Event         string         `json:"event"`
	LicenseID     string         `json:"license_id"`
	TenantID      string         `json:"tenant_id"`
	AccountSuffix string         `json:"account_suffix"`
	Operation     string         `json:"operation"`
	Code          string         `json:"code"`
	Message       string         `json:"message"`
	Context       map[string]any `json:"context"`
}

type PandaRelayLogFilter struct {
	Search   string
	Level    string
	TenantID string
	Event    string
	From     *time.Time
	To       *time.Time
}

type PandaRelayLogIngestResult struct {
	Accepted int `json:"accepted"`
}

func (s *PandaLicenseService) IngestLogs(ctx context.Context, inputs []PandaRelayLogInput) (PandaRelayLogIngestResult, error) {
	if len(inputs) == 0 || len(inputs) > maxPandaRelayLogBatch {
		return PandaRelayLogIngestResult{}, ErrPandaRelayLogsInvalid
	}

	now := timezone.Now()
	items := make([]PandaRelayLog, 0, len(inputs))
	for i := range inputs {
		item, err := normalizePandaRelayLog(inputs[i], now)
		if err != nil {
			return PandaRelayLogIngestResult{}, err
		}
		items = append(items, item)
	}
	accepted, err := s.repo.IngestLogs(ctx, items, now.Add(-pandaRelayLogRetention))
	if err != nil {
		return PandaRelayLogIngestResult{}, err
	}
	return PandaRelayLogIngestResult{Accepted: accepted}, nil
}

func (s *PandaLicenseService) ListLogs(
	ctx context.Context,
	params pagination.PaginationParams,
	filter PandaRelayLogFilter,
) ([]PandaRelayLog, *pagination.PaginationResult, error) {
	filter.Search = truncatePandaLogField(strings.TrimSpace(filter.Search), 100)
	filter.TenantID = truncatePandaLogField(strings.TrimSpace(filter.TenantID), 80)
	filter.Event = normalizePandaLogIdentifier(filter.Event, 64, "")
	filter.Level = normalizePandaLogLevel(filter.Level)
	return s.repo.ListLogs(ctx, params, filter)
}

func (s *PandaLicenseService) ClearLogs(ctx context.Context) (int64, error) {
	return s.repo.ClearLogs(ctx)
}

func normalizePandaRelayLog(input PandaRelayLogInput, now time.Time) (PandaRelayLog, error) {
	eventID := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(input.EventID), "-", ""))
	if len(eventID) != 32 {
		return PandaRelayLog{}, ErrPandaRelayLogsInvalid
	}
	if _, err := hex.DecodeString(eventID); err != nil {
		return PandaRelayLog{}, ErrPandaRelayLogsInvalid
	}

	reportedAt := time.UnixMilli(input.Timestamp)
	if input.Timestamp <= 0 || reportedAt.Before(now.Add(-pandaRelayLogRetention)) || reportedAt.After(now.Add(5*time.Minute)) {
		reportedAt = now
	}
	level := normalizePandaLogLevel(input.Level)
	if level == "" {
		level = "info"
	}
	event := normalizePandaLogIdentifier(input.Event, 64, "runtime_log")
	licenseID := strings.ToUpper(truncatePandaLogField(strings.TrimSpace(input.LicenseID), 12))
	tenantID := truncatePandaLogField(strings.TrimSpace(input.TenantID), 80)
	accountSuffix := truncatePandaLogField(strings.TrimSpace(input.AccountSuffix), 16)
	operation := normalizePandaLogIdentifier(input.Operation, 40, "")
	code := truncatePandaLogField(strings.TrimSpace(input.Code), 64)
	message := redactPandaLogText(truncatePandaLogField(strings.TrimSpace(input.Message), maxPandaRelayLogMessage))
	if message == "" {
		message = event
	}

	return PandaRelayLog{
		EventID:       eventID,
		ReportedAt:    reportedAt,
		ReceivedAt:    now,
		Level:         level,
		Event:         event,
		LicenseID:     licenseID,
		TenantID:      tenantID,
		AccountSuffix: accountSuffix,
		Operation:     operation,
		Code:          code,
		Message:       message,
		Context:       sanitizePandaLogContext(input.Context),
	}, nil
}

func normalizePandaLogLevel(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return "debug"
	case "warn", "warning":
		return "warning"
	case "error":
		return "error"
	case "critical", "fatal":
		return "critical"
	case "":
		return ""
	default:
		return "info"
	}
}

func normalizePandaLogIdentifier(value string, limit int, fallback string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var out strings.Builder
	previousSeparator := false
	for _, current := range value {
		if unicode.IsLetter(current) || unicode.IsDigit(current) {
			out.WriteRune(current)
			previousSeparator = false
			continue
		}
		if !previousSeparator && out.Len() > 0 {
			out.WriteByte('_')
			previousSeparator = true
		}
	}
	result := strings.Trim(out.String(), "_")
	if result == "" {
		return fallback
	}
	return truncatePandaLogField(result, limit)
}

func redactPandaLogText(value string) string {
	value = pandaBearerPattern.ReplaceAllString(value, "${1}<redacted>")
	value = pandaSecretPattern.ReplaceAllString(value, "${1}<redacted>")
	value = pandaJWTTextPattern.ReplaceAllString(value, "<redacted-jwt>")
	value = pandaPlainKeyPattern.ReplaceAllString(value, "PR-<redacted>")
	return pandaLongNumericPattern.ReplaceAllStringFunc(value, func(match string) string {
		if len(match) <= 6 {
			return match
		}
		return "***" + match[len(match)-6:]
	})
}

func sanitizePandaLogContext(input map[string]any) map[string]any {
	if len(input) == 0 {
		return map[string]any{}
	}
	output := make(map[string]any, len(input))
	for key, value := range input {
		cleanKey := truncatePandaLogField(strings.TrimSpace(key), 80)
		if cleanKey != "" {
			output[cleanKey] = sanitizePandaLogContextValue(cleanKey, value, 0)
		}
	}
	if encoded, err := json.Marshal(output); err != nil || len(encoded) > maxPandaRelayLogContext {
		return map[string]any{"truncated": true}
	}
	return output
}

func sanitizePandaLogContextValue(key string, value any, depth int) any {
	if isSensitivePandaLogKey(key) {
		return "<redacted>"
	}
	if depth >= 4 {
		return "<truncated>"
	}
	switch typed := value.(type) {
	case string:
		return redactPandaLogText(truncatePandaLogField(typed, 500))
	case map[string]any:
		output := make(map[string]any, len(typed))
		for childKey, childValue := range typed {
			cleanKey := truncatePandaLogField(childKey, 80)
			if cleanKey != "" {
				output[cleanKey] = sanitizePandaLogContextValue(childKey, childValue, depth+1)
			}
		}
		return output
	case []any:
		limit := len(typed)
		if limit > 20 {
			limit = 20
		}
		output := make([]any, 0, limit)
		for i := 0; i < limit; i++ {
			output = append(output, sanitizePandaLogContextValue("", typed[i], depth+1))
		}
		return output
	default:
		return value
	}
}

func isSensitivePandaLogKey(key string) bool {
	key = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(key), "-", "_"))
	if key == "key_version" {
		return false
	}
	for _, marker := range []string{
		"token", "authorization", "secret", "password", "cookie",
		"device_id", "license_key", "key_hash", "request_headers", "response_headers",
	} {
		if strings.Contains(key, marker) {
			return true
		}
	}
	return key == "headers"
}

func truncatePandaLogField(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
