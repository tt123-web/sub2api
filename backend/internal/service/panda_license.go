package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

const (
	defaultPandaTrialSeconds = 300
	defaultPandaDelaySeconds = 60
	defaultPandaOnlineTTL    = 15
	PandaClientTypeRelay     = "panda_relay"
	PandaClientTypeBlackjack = "blackjack_desktop"
	PandaClientTypeNewApp    = "new_app"
)

var (
	ErrPandaLicenseNotFound = infraerrors.NotFound(
		"PANDA_LICENSE_NOT_FOUND", "密钥不存在",
	)
	ErrPandaLicenseInvalidKey = infraerrors.Unauthorized(
		"PANDA_LICENSE_INVALID_KEY", "密钥无效",
	)
	ErrPandaLicenseInvalidDevice = infraerrors.BadRequest(
		"PANDA_LICENSE_INVALID_DEVICE", "设备标识无效",
	)
	ErrPandaLicenseExists = infraerrors.Conflict(
		"PANDA_LICENSE_EXISTS", "本设备已申请过密钥，请使用原密钥激活或联系管理员重新签发",
	)
	ErrPandaLicenseDisabled = infraerrors.Forbidden(
		"PANDA_LICENSE_DISABLED", "密钥已被停用",
	)
	ErrPandaLicenseDeviceMismatch = infraerrors.Forbidden(
		"PANDA_LICENSE_DEVICE_MISMATCH", "该密钥已绑定其他设备",
	)
	ErrPandaLicenseTrialExpired = infraerrors.Forbidden(
		"PANDA_LICENSE_TRIAL_EXPIRED", "今日五分钟试用时间已用完",
	)
	ErrPandaLicenseReissued = infraerrors.Conflict(
		"PANDA_LICENSE_REISSUED", "密钥已重新签发",
	)
	ErrPandaLicenseInvalidImport = infraerrors.BadRequest(
		"PANDA_LICENSE_INVALID_IMPORT", "导入的密钥数据无效",
	)
)

type PandaLicense struct {
	ID           int64
	LicenseID    string
	TenantID     string
	ClientType   string
	DeviceID     string
	KeyHash      string
	KeyVersion   int
	Verified     bool
	Disabled     bool
	UsageDate    time.Time
	UsedSeconds  float64
	CreatedAt    time.Time
	VerifiedAt   *time.Time
	KeyRotatedAt time.Time
	LastSeenAt   *time.Time
	UpdatedAt    time.Time
	Note         string
}

type PandaLicenseAudit struct {
	ID          int64          `json:"id"`
	LicenseID   string         `json:"license_id"`
	ActorUserID *int64         `json:"actor_user_id"`
	Action      string         `json:"action"`
	Details     map[string]any `json:"details"`
	CreatedAt   time.Time      `json:"created_at"`
}

type PandaLicenseStatus struct {
	LicenseID        string     `json:"license_id"`
	TenantID         string     `json:"tenant_id"`
	ClientType       string     `json:"client_type"`
	Verified         bool       `json:"verified"`
	Disabled         bool       `json:"disabled"`
	RemainingSeconds *int       `json:"remaining_seconds"`
	DelaySeconds     int        `json:"delay_seconds"`
	UsageDate        string     `json:"usage_date"`
	UsedSeconds      float64    `json:"used_seconds"`
	TrialSeconds     int        `json:"trial_seconds_per_day"`
	KeyVersion       int        `json:"key_version"`
	DeviceSuffix     string     `json:"device_suffix"`
	Online           bool       `json:"online"`
	CreatedAt        time.Time  `json:"created_at"`
	VerifiedAt       *time.Time `json:"verified_at"`
	KeyRotatedAt     time.Time  `json:"key_rotated_at"`
	LastSeenAt       *time.Time `json:"last_seen_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	Note             string     `json:"note"`
}

type PandaLicenseIssue struct {
	Status     PandaLicenseStatus `json:"status"`
	LicenseKey string             `json:"license_key"`
}

type PandaLicenseApplyParams struct {
	ClientType     string
	DeviceID       string
	CurrentKeyHash string
	NewLicenseID   string
	NewTenantID    string
	NewKeyHash     string
	Today          time.Time
	Now            time.Time
}

type PandaLicenseListFilter struct {
	Search          string
	Authorization   string
	State           string
	Presence        string
	ClientType      string
	OnlineThreshold time.Time
}

type PandaLicenseImportRecord struct {
	LicenseID    string
	TenantID     string
	ClientType   string
	DeviceID     string
	KeyHash      string
	KeyVersion   int
	Verified     bool
	Disabled     bool
	UsageDate    time.Time
	UsedSeconds  float64
	CreatedAt    time.Time
	VerifiedAt   *time.Time
	KeyRotatedAt time.Time
	UpdatedAt    time.Time
}

type PandaLicenseImportResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

type PandaLicenseRepository interface {
	Apply(context.Context, PandaLicenseApplyParams) (*PandaLicense, error)
	Activate(ctx context.Context, keyHash, deviceID, clientType string, today, now time.Time) (*PandaLicense, error)
	Status(ctx context.Context, licenseID string, today, now time.Time) (*PandaLicense, error)
	Consume(ctx context.Context, licenseID string, keyVersion int, seconds float64, trialSeconds int, today, now time.Time) (*PandaLicense, error)
	List(ctx context.Context, params pagination.PaginationParams, filter PandaLicenseListFilter) ([]PandaLicense, *pagination.PaginationResult, error)
	ListAll(ctx context.Context) ([]PandaLicense, error)
	ListAudits(ctx context.Context, licenseID string, params pagination.PaginationParams) ([]PandaLicenseAudit, *pagination.PaginationResult, error)
	SetVerified(ctx context.Context, licenseID string, verified bool, actorUserID int64, now time.Time) (*PandaLicense, error)
	SetDisabled(ctx context.Context, licenseID string, disabled bool, actorUserID int64, now time.Time) (*PandaLicense, error)
	SetNote(ctx context.Context, licenseID, note string, actorUserID int64, now time.Time) (*PandaLicense, error)
	ResetUsage(ctx context.Context, licenseID string, actorUserID int64, today, now time.Time) (*PandaLicense, error)
	Reissue(ctx context.Context, licenseID, keyHash string, actorUserID int64, now time.Time) (*PandaLicense, error)
	Delete(ctx context.Context, licenseID string, actorUserID int64, now time.Time) error
	Import(ctx context.Context, records []PandaLicenseImportRecord, source string, now time.Time) (PandaLicenseImportResult, error)
	IngestLogs(ctx context.Context, items []PandaRelayLog, retentionBefore time.Time) (int, error)
	ListLogs(ctx context.Context, params pagination.PaginationParams, filter PandaRelayLogFilter) ([]PandaRelayLog, *pagination.PaginationResult, error)
	ClearLogs(ctx context.Context) (int64, error)
}

type PandaLicenseService struct {
	repo         PandaLicenseRepository
	trialSeconds int
	delaySeconds int
	onlineTTL    time.Duration
}

func NewPandaLicenseService(repo PandaLicenseRepository, cfg *config.Config) *PandaLicenseService {
	trialSeconds := defaultPandaTrialSeconds
	delaySeconds := defaultPandaDelaySeconds
	onlineTTLSeconds := defaultPandaOnlineTTL
	if cfg != nil {
		if cfg.PandaLicense.TrialSecondsPerDay > 0 {
			trialSeconds = cfg.PandaLicense.TrialSecondsPerDay
		}
		if cfg.PandaLicense.TrialDelaySeconds >= 0 {
			delaySeconds = cfg.PandaLicense.TrialDelaySeconds
		}
		if cfg.PandaLicense.OnlineTTLSeconds > 0 {
			onlineTTLSeconds = cfg.PandaLicense.OnlineTTLSeconds
		}
	}
	return &PandaLicenseService{
		repo:         repo,
		trialSeconds: trialSeconds,
		delaySeconds: delaySeconds,
		onlineTTL:    time.Duration(onlineTTLSeconds) * time.Second,
	}
}

func (s *PandaLicenseService) TrialSeconds() int { return s.trialSeconds }
func (s *PandaLicenseService) DelaySeconds() int { return s.delaySeconds }

func (s *PandaLicenseService) Apply(ctx context.Context, deviceID, currentKey string) (*PandaLicenseIssue, error) {
	return s.ApplyForClient(ctx, deviceID, currentKey, PandaClientTypeRelay)
}

func (s *PandaLicenseService) ApplyForClient(ctx context.Context, deviceID, currentKey, clientType string) (*PandaLicenseIssue, error) {
	clientType = normalizePandaClientType(clientType)
	deviceID, err := normalizePandaDeviceID(deviceID)
	if err != nil {
		return nil, err
	}
	licenseID, err := randomPandaHex(6)
	if err != nil {
		return nil, fmt.Errorf("generate panda license id: %w", err)
	}
	licenseID = strings.ToUpper(licenseID)
	key, keyHash, err := newPandaLicenseKey(licenseID)
	if err != nil {
		return nil, err
	}
	now := timezone.Now()
	item, err := s.repo.Apply(ctx, PandaLicenseApplyParams{
		ClientType:     clientType,
		DeviceID:       deviceID,
		CurrentKeyHash: hashPandaLicenseKey(strings.TrimSpace(currentKey)),
		NewLicenseID:   licenseID,
		NewTenantID:    "tenant-" + strings.ToLower(licenseID),
		NewKeyHash:     keyHash,
		Today:          timezone.Today(),
		Now:            now,
	})
	if err != nil {
		return nil, err
	}
	return &PandaLicenseIssue{Status: s.status(item, now), LicenseKey: key}, nil
}

func (s *PandaLicenseService) Activate(ctx context.Context, key, deviceID string) (*PandaLicenseStatus, error) {
	return s.ActivateForClient(ctx, key, deviceID, PandaClientTypeRelay)
}

func (s *PandaLicenseService) ActivateForClient(ctx context.Context, key, deviceID, clientType string) (*PandaLicenseStatus, error) {
	clientType = normalizePandaClientType(clientType)
	deviceID, err := normalizePandaDeviceID(deviceID)
	if err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, ErrPandaLicenseInvalidKey
	}
	now := timezone.Now()
	item, err := s.repo.Activate(ctx, hashPandaLicenseKey(key), deviceID, clientType, timezone.Today(), now)
	if err != nil {
		return nil, err
	}
	status := s.status(item, now)
	if !status.Verified && status.RemainingSeconds != nil && *status.RemainingSeconds <= 0 {
		return nil, ErrPandaLicenseTrialExpired
	}
	return &status, nil
}

func (s *PandaLicenseService) Status(ctx context.Context, licenseID string) (*PandaLicenseStatus, error) {
	now := timezone.Now()
	item, err := s.repo.Status(ctx, normalizePandaLicenseID(licenseID), timezone.Today(), now)
	if err != nil {
		return nil, err
	}
	status := s.status(item, now)
	return &status, nil
}

func (s *PandaLicenseService) Consume(ctx context.Context, licenseID string, keyVersion int, seconds float64) (*PandaLicenseStatus, error) {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return nil, infraerrors.BadRequest("PANDA_LICENSE_INVALID_USAGE", "使用时长无效")
	}
	now := timezone.Now()
	item, err := s.repo.Consume(
		ctx, normalizePandaLicenseID(licenseID), keyVersion, seconds,
		s.trialSeconds, timezone.Today(), now,
	)
	if err != nil {
		return nil, err
	}
	status := s.status(item, now)
	return &status, nil
}

func (s *PandaLicenseService) List(ctx context.Context, params pagination.PaginationParams, filter PandaLicenseListFilter) ([]PandaLicenseStatus, *pagination.PaginationResult, error) {
	now := timezone.Now()
	filter.OnlineThreshold = now.Add(-s.onlineTTL)
	items, page, err := s.repo.List(ctx, params, filter)
	if err != nil {
		return nil, nil, err
	}
	out := make([]PandaLicenseStatus, 0, len(items))
	for i := range items {
		out = append(out, s.status(&items[i], now))
	}
	return out, page, nil
}

func (s *PandaLicenseService) ListAll(ctx context.Context) ([]PandaLicenseStatus, error) {
	now := timezone.Now()
	items, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PandaLicenseStatus, 0, len(items))
	for i := range items {
		out = append(out, s.status(&items[i], now))
	}
	return out, nil
}

func (s *PandaLicenseService) ListAudits(ctx context.Context, licenseID string, params pagination.PaginationParams) ([]PandaLicenseAudit, *pagination.PaginationResult, error) {
	return s.repo.ListAudits(ctx, normalizePandaLicenseID(licenseID), params)
}

func (s *PandaLicenseService) SetVerified(ctx context.Context, licenseID string, verified bool, actorUserID int64) (*PandaLicenseStatus, error) {
	now := timezone.Now()
	item, err := s.repo.SetVerified(ctx, normalizePandaLicenseID(licenseID), verified, actorUserID, now)
	if err != nil {
		return nil, err
	}
	status := s.status(item, now)
	return &status, nil
}

func (s *PandaLicenseService) SetDisabled(ctx context.Context, licenseID string, disabled bool, actorUserID int64) (*PandaLicenseStatus, error) {
	now := timezone.Now()
	item, err := s.repo.SetDisabled(ctx, normalizePandaLicenseID(licenseID), disabled, actorUserID, now)
	if err != nil {
		return nil, err
	}
	status := s.status(item, now)
	return &status, nil
}

func (s *PandaLicenseService) SetNote(ctx context.Context, licenseID, note string, actorUserID int64) (*PandaLicenseStatus, error) {
	now := timezone.Now()
	noteRunes := []rune(strings.TrimSpace(note))
	if len(noteRunes) > 200 {
		noteRunes = noteRunes[:200]
	}
	item, err := s.repo.SetNote(ctx, normalizePandaLicenseID(licenseID), string(noteRunes), actorUserID, now)
	if err != nil {
		return nil, err
	}
	status := s.status(item, now)
	return &status, nil
}

func (s *PandaLicenseService) ResetUsage(ctx context.Context, licenseID string, actorUserID int64) (*PandaLicenseStatus, error) {
	now := timezone.Now()
	item, err := s.repo.ResetUsage(ctx, normalizePandaLicenseID(licenseID), actorUserID, timezone.Today(), now)
	if err != nil {
		return nil, err
	}
	status := s.status(item, now)
	return &status, nil
}

func (s *PandaLicenseService) Reissue(ctx context.Context, licenseID string, actorUserID int64) (*PandaLicenseIssue, error) {
	licenseID = normalizePandaLicenseID(licenseID)
	key, keyHash, err := newPandaLicenseKey(licenseID)
	if err != nil {
		return nil, err
	}
	now := timezone.Now()
	item, err := s.repo.Reissue(ctx, licenseID, keyHash, actorUserID, now)
	if err != nil {
		return nil, err
	}
	return &PandaLicenseIssue{Status: s.status(item, now), LicenseKey: key}, nil
}

func (s *PandaLicenseService) Delete(ctx context.Context, licenseID string, actorUserID int64) error {
	return s.repo.Delete(ctx, normalizePandaLicenseID(licenseID), actorUserID, timezone.Now())
}

func (s *PandaLicenseService) Import(ctx context.Context, records []PandaLicenseImportRecord, source string) (PandaLicenseImportResult, error) {
	if len(records) > 1000 {
		return PandaLicenseImportResult{}, ErrPandaLicenseInvalidImport
	}
	for i := range records {
		if err := normalizePandaImportRecord(&records[i]); err != nil {
			return PandaLicenseImportResult{}, err
		}
	}
	return s.repo.Import(ctx, records, strings.TrimSpace(source), timezone.Now())
}

func (s *PandaLicenseService) status(item *PandaLicense, now time.Time) PandaLicenseStatus {
	usedSeconds := math.Max(0, item.UsedSeconds)
	var remaining *int
	delaySeconds := 0
	if !item.Verified {
		value := int(math.Ceil(math.Max(0, float64(s.trialSeconds)-usedSeconds)))
		remaining = &value
		delaySeconds = s.delaySeconds
	}
	deviceSuffix := item.DeviceID
	if len(deviceSuffix) > 8 {
		deviceSuffix = deviceSuffix[len(deviceSuffix)-8:]
	}
	online := !item.Disabled && item.LastSeenAt != nil && item.LastSeenAt.After(now.Add(-s.onlineTTL))
	return PandaLicenseStatus{
		LicenseID:        item.LicenseID,
		TenantID:         item.TenantID,
		ClientType:       normalizePandaClientType(item.ClientType),
		Verified:         item.Verified,
		Disabled:         item.Disabled,
		RemainingSeconds: remaining,
		DelaySeconds:     delaySeconds,
		UsageDate:        item.UsageDate.Format("2006-01-02"),
		UsedSeconds:      usedSeconds,
		TrialSeconds:     s.trialSeconds,
		KeyVersion:       item.KeyVersion,
		DeviceSuffix:     deviceSuffix,
		Online:           online,
		CreatedAt:        item.CreatedAt,
		VerifiedAt:       item.VerifiedAt,
		KeyRotatedAt:     item.KeyRotatedAt,
		LastSeenAt:       item.LastSeenAt,
		UpdatedAt:        item.UpdatedAt,
		Note:             item.Note,
	}
}

func normalizePandaClientType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case PandaClientTypeBlackjack:
		return PandaClientTypeBlackjack
	case PandaClientTypeNewApp:
		return PandaClientTypeNewApp
	default:
		return PandaClientTypeRelay
	}
}

func normalizePandaDeviceID(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) != 64 {
		return "", ErrPandaLicenseInvalidDevice
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", ErrPandaLicenseInvalidDevice
	}
	return value, nil
}

func normalizePandaLicenseID(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func hashPandaLicenseKey(key string) string {
	if key == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func newPandaLicenseKey(licenseID string) (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate panda license key: %w", err)
	}
	key := "PR-" + licenseID + "-" + base64.RawURLEncoding.EncodeToString(raw)
	return key, hashPandaLicenseKey(key), nil
}

func randomPandaHex(size int) (string, error) {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func normalizePandaImportRecord(record *PandaLicenseImportRecord) error {
	record.LicenseID = normalizePandaLicenseID(record.LicenseID)
	if len(record.LicenseID) != 12 {
		return ErrPandaLicenseInvalidImport
	}
	if _, err := hex.DecodeString(strings.ToLower(record.LicenseID)); err != nil {
		return ErrPandaLicenseInvalidImport
	}
	record.TenantID = strings.TrimSpace(record.TenantID)
	if record.TenantID == "" || len(record.TenantID) > 80 {
		return ErrPandaLicenseInvalidImport
	}
	record.ClientType = normalizePandaClientType(record.ClientType)
	deviceID, err := normalizePandaDeviceID(record.DeviceID)
	if err != nil {
		return ErrPandaLicenseInvalidImport
	}
	record.DeviceID = deviceID
	record.KeyHash = strings.ToLower(strings.TrimSpace(record.KeyHash))
	if len(record.KeyHash) != 64 {
		return ErrPandaLicenseInvalidImport
	}
	if _, err := hex.DecodeString(record.KeyHash); err != nil {
		return ErrPandaLicenseInvalidImport
	}
	if record.KeyVersion < 1 || math.IsNaN(record.UsedSeconds) || math.IsInf(record.UsedSeconds, 0) || record.UsedSeconds < 0 {
		return ErrPandaLicenseInvalidImport
	}
	if record.UsageDate.IsZero() {
		record.UsageDate = timezone.Today()
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = timezone.Now()
	}
	if record.KeyRotatedAt.IsZero() {
		record.KeyRotatedAt = record.CreatedAt
	}
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = record.KeyRotatedAt
	}
	return nil
}
