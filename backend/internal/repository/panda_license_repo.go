package repository

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const pandaLicenseColumns = `
	id, license_id, tenant_id, client_type, device_id, key_hash, key_version,
	verified, disabled, usage_date, used_seconds, created_at,
	verified_at, key_rotated_at, last_seen_at, updated_at, note`

type pandaLicenseRepository struct {
	db *sql.DB
}

func NewPandaLicenseRepository(db *sql.DB) service.PandaLicenseRepository {
	return &pandaLicenseRepository{db: db}
}

type pandaRowScanner interface {
	Scan(dest ...any) error
}

func scanPandaLicense(scanner pandaRowScanner) (*service.PandaLicense, error) {
	var item service.PandaLicense
	var verifiedAt sql.NullTime
	var lastSeenAt sql.NullTime
	err := scanner.Scan(
		&item.ID,
		&item.LicenseID,
		&item.TenantID,
		&item.ClientType,
		&item.DeviceID,
		&item.KeyHash,
		&item.KeyVersion,
		&item.Verified,
		&item.Disabled,
		&item.UsageDate,
		&item.UsedSeconds,
		&item.CreatedAt,
		&verifiedAt,
		&item.KeyRotatedAt,
		&lastSeenAt,
		&item.UpdatedAt,
		&item.Note,
	)
	if err != nil {
		return nil, err
	}
	if verifiedAt.Valid {
		value := verifiedAt.Time
		item.VerifiedAt = &value
	}
	if lastSeenAt.Valid {
		value := lastSeenAt.Time
		item.LastSeenAt = &value
	}
	return &item, nil
}

func (r *pandaLicenseRepository) Apply(ctx context.Context, params service.PandaLicenseApplyParams) (*service.PandaLicense, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "panda-license-apply"); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, params.DeviceID); err != nil {
		return nil, err
	}

	item, err := queryPandaLicenseTx(ctx, tx, `device_id = $1 AND client_type = $2 FOR UPDATE`, params.DeviceID, params.ClientType)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		if item.Disabled {
			return nil, service.ErrPandaLicenseDisabled
		}
		if params.CurrentKeyHash == "" || subtle.ConstantTimeCompare([]byte(item.KeyHash), []byte(params.CurrentKeyHash)) != 1 {
			return nil, service.ErrPandaLicenseExists
		}
		if err := normalizePandaUsageTx(ctx, tx, item, params.Today, params.Now); err != nil {
			return nil, err
		}
		row := tx.QueryRowContext(ctx, `
			UPDATE panda_licenses
			SET key_hash = $2,
				key_version = key_version + 1,
				key_rotated_at = $3,
				last_seen_at = $3,
				updated_at = $3
			WHERE license_id = $1
			RETURNING `+pandaLicenseColumns,
			item.LicenseID, params.NewKeyHash, params.Now,
		)
		item, err = scanPandaLicense(row)
		if err != nil {
			return nil, err
		}
		if err := insertPandaAudit(ctx, tx, item.LicenseID, nil, "self_reissue", map[string]any{
			"key_version": item.KeyVersion,
		}, params.Now); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return item, nil
	}

	tenantID := params.NewTenantID
	var hasLicenses bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM panda_licenses)`).Scan(&hasLicenses); err != nil {
		return nil, err
	}
	if !hasLicenses {
		tenantID = "legacy"
	}
	row := tx.QueryRowContext(ctx, `
		INSERT INTO panda_licenses (
			license_id, tenant_id, client_type, device_id, key_hash, key_version,
			verified, disabled, usage_date, used_seconds, created_at,
			key_rotated_at, last_seen_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, 1, FALSE, FALSE, $6, 0, $7, $7, $7, $7)
		RETURNING `+pandaLicenseColumns,
		params.NewLicenseID, tenantID, params.ClientType, params.DeviceID, params.NewKeyHash,
		params.Today, params.Now,
	)
	item, err = scanPandaLicense(row)
	if err != nil {
		return nil, err
	}
	if err := insertPandaAudit(ctx, tx, item.LicenseID, nil, "self_apply", map[string]any{
		"tenant_id": item.TenantID,
	}, params.Now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *pandaLicenseRepository) Activate(ctx context.Context, keyHash, deviceID, clientType string, today, now time.Time) (*service.PandaLicense, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	item, err := queryPandaLicenseTx(ctx, tx, `key_hash = $1 AND client_type = $2 FOR UPDATE`, keyHash, clientType)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPandaLicenseInvalidKey
	}
	if err != nil {
		return nil, err
	}
	if item.Disabled {
		return nil, service.ErrPandaLicenseDisabled
	}
	if subtle.ConstantTimeCompare([]byte(item.DeviceID), []byte(deviceID)) != 1 {
		return nil, service.ErrPandaLicenseDeviceMismatch
	}
	if err := normalizePandaUsageTx(ctx, tx, item, today, now); err != nil {
		return nil, err
	}
	if err := touchPandaLicenseTx(ctx, tx, item, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *pandaLicenseRepository) Status(ctx context.Context, licenseID string, today, now time.Time) (*service.PandaLicense, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	item, err := queryPandaLicenseTx(ctx, tx, `license_id = $1 FOR UPDATE`, licenseID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPandaLicenseNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := normalizePandaUsageTx(ctx, tx, item, today, now); err != nil {
		return nil, err
	}
	if err := touchPandaLicenseTx(ctx, tx, item, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *pandaLicenseRepository) Consume(ctx context.Context, licenseID string, keyVersion int, seconds float64, trialSeconds int, today, now time.Time) (*service.PandaLicense, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	item, err := queryPandaLicenseTx(ctx, tx, `license_id = $1 FOR UPDATE`, licenseID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPandaLicenseNotFound
	}
	if err != nil {
		return nil, err
	}
	if item.Disabled {
		return nil, service.ErrPandaLicenseDisabled
	}
	if keyVersion != item.KeyVersion {
		return nil, service.ErrPandaLicenseReissued
	}
	if err := normalizePandaUsageTx(ctx, tx, item, today, now); err != nil {
		return nil, err
	}
	if !item.Verified && seconds > 0 {
		item.UsedSeconds = math.Min(float64(trialSeconds), item.UsedSeconds+seconds)
	}
	item.LastSeenAt = timePointer(now)
	item.UpdatedAt = now
	if _, err := tx.ExecContext(ctx, `
		UPDATE panda_licenses
		SET used_seconds = $2, last_seen_at = $3, updated_at = $3
		WHERE license_id = $1`, item.LicenseID, item.UsedSeconds, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *pandaLicenseRepository) List(ctx context.Context, params pagination.PaginationParams, filter service.PandaLicenseListFilter) ([]service.PandaLicense, *pagination.PaginationResult, error) {
	where, args := buildPandaLicenseWhere(filter)
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM panda_licenses `+where, args...).Scan(&total); err != nil {
		return nil, nil, err
	}

	sortColumns := map[string]string{
		"license_id":   "license_id",
		"tenant_id":    "tenant_id",
		"verified":     "verified",
		"disabled":     "disabled",
		"used_seconds": "used_seconds",
		"last_seen_at": "last_seen_at",
		"created_at":   "created_at",
		"updated_at":   "updated_at",
	}
	sortColumn := sortColumns[params.SortBy]
	if sortColumn == "" {
		sortColumn = "created_at"
	}
	sortOrder := strings.ToUpper(params.NormalizedSortOrder(pagination.SortOrderDesc))
	limit := params.Limit()
	page := params.Page
	if page < 1 {
		page = 1
	}
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(
		`SELECT %s FROM panda_licenses %s ORDER BY %s %s NULLS LAST LIMIT $%d OFFSET $%d`,
		pandaLicenseColumns, where, sortColumn, sortOrder, len(args)-1, len(args),
	)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items := make([]service.PandaLicense, 0, limit)
	for rows.Next() {
		item, err := scanPandaLicense(rows)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	pages := int(math.Ceil(float64(total) / float64(limit)))
	if pages < 1 {
		pages = 1
	}
	return items, &pagination.PaginationResult{Total: total, Page: page, PageSize: limit, Pages: pages}, nil
}

func (r *pandaLicenseRepository) ListAll(ctx context.Context) ([]service.PandaLicense, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+pandaLicenseColumns+` FROM panda_licenses ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]service.PandaLicense, 0)
	for rows.Next() {
		item, err := scanPandaLicense(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

func (r *pandaLicenseRepository) ListAudits(ctx context.Context, licenseID string, params pagination.PaginationParams) ([]service.PandaLicenseAudit, *pagination.PaginationResult, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM panda_licenses WHERE license_id = $1)`, licenseID).Scan(&exists); err != nil {
		return nil, nil, err
	}
	if !exists {
		return nil, nil, service.ErrPandaLicenseNotFound
	}
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM panda_license_audits WHERE license_id = $1`, licenseID).Scan(&total); err != nil {
		return nil, nil, err
	}
	limit := params.Limit()
	page := params.Page
	if page < 1 {
		page = 1
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, license_id, actor_user_id, action, details, created_at
		FROM panda_license_audits
		WHERE license_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`, licenseID, limit, (page-1)*limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items := make([]service.PandaLicenseAudit, 0, limit)
	for rows.Next() {
		var item service.PandaLicenseAudit
		var actor sql.NullInt64
		var details []byte
		if err := rows.Scan(&item.ID, &item.LicenseID, &actor, &item.Action, &details, &item.CreatedAt); err != nil {
			return nil, nil, err
		}
		if actor.Valid {
			value := actor.Int64
			item.ActorUserID = &value
		}
		item.Details = map[string]any{}
		if len(details) > 0 {
			if err := json.Unmarshal(details, &item.Details); err != nil {
				return nil, nil, err
			}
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
	return items, &pagination.PaginationResult{Total: total, Page: page, PageSize: limit, Pages: pages}, nil
}

func (r *pandaLicenseRepository) SetVerified(ctx context.Context, licenseID string, verified bool, actorUserID int64, now time.Time) (*service.PandaLicense, error) {
	action := "unapprove"
	if verified {
		action = "approve"
	}
	return r.adminUpdate(ctx, licenseID, actorUserID, action, now, func(tx *sql.Tx) (*service.PandaLicense, error) {
		row := tx.QueryRowContext(ctx, `
			UPDATE panda_licenses
			SET verified = $2,
				verified_at = CASE
					WHEN $2 THEN $3::timestamptz
					ELSE NULL::timestamptz
				END,
				updated_at = $3
			WHERE license_id = $1
			RETURNING `+pandaLicenseColumns, licenseID, verified, now)
		return scanPandaLicense(row)
	})
}

func (r *pandaLicenseRepository) SetDisabled(ctx context.Context, licenseID string, disabled bool, actorUserID int64, now time.Time) (*service.PandaLicense, error) {
	action := "enable"
	if disabled {
		action = "disable"
	}
	return r.adminUpdate(ctx, licenseID, actorUserID, action, now, func(tx *sql.Tx) (*service.PandaLicense, error) {
		row := tx.QueryRowContext(ctx, `
			UPDATE panda_licenses
			SET disabled = $2, updated_at = $3
			WHERE license_id = $1
			RETURNING `+pandaLicenseColumns, licenseID, disabled, now)
		return scanPandaLicense(row)
	})
}

func (r *pandaLicenseRepository) SetNote(ctx context.Context, licenseID, note string, actorUserID int64, now time.Time) (*service.PandaLicense, error) {
	return r.adminUpdate(ctx, licenseID, actorUserID, "update_note", now, func(tx *sql.Tx) (*service.PandaLicense, error) {
		row := tx.QueryRowContext(ctx, `
			UPDATE panda_licenses
			SET note = $2, updated_at = $3
			WHERE license_id = $1
			RETURNING `+pandaLicenseColumns, licenseID, note, now)
		return scanPandaLicense(row)
	})
}

func (r *pandaLicenseRepository) ResetUsage(ctx context.Context, licenseID string, actorUserID int64, today, now time.Time) (*service.PandaLicense, error) {
	return r.adminUpdate(ctx, licenseID, actorUserID, "reset_usage", now, func(tx *sql.Tx) (*service.PandaLicense, error) {
		row := tx.QueryRowContext(ctx, `
			UPDATE panda_licenses
			SET usage_date = $2, used_seconds = 0, updated_at = $3
			WHERE license_id = $1
			RETURNING `+pandaLicenseColumns, licenseID, today, now)
		return scanPandaLicense(row)
	})
}

func (r *pandaLicenseRepository) Reissue(ctx context.Context, licenseID, keyHash string, actorUserID int64, now time.Time) (*service.PandaLicense, error) {
	return r.adminUpdate(ctx, licenseID, actorUserID, "reissue", now, func(tx *sql.Tx) (*service.PandaLicense, error) {
		row := tx.QueryRowContext(ctx, `
			UPDATE panda_licenses
			SET key_hash = $2,
				key_version = key_version + 1,
				key_rotated_at = $3,
				updated_at = $3
			WHERE license_id = $1
			RETURNING `+pandaLicenseColumns, licenseID, keyHash, now)
		return scanPandaLicense(row)
	})
}

func (r *pandaLicenseRepository) Delete(ctx context.Context, licenseID string, actorUserID int64, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM panda_licenses WHERE license_id = $1)`, licenseID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return service.ErrPandaLicenseNotFound
	}
	if err := insertPandaAudit(ctx, tx, licenseID, &actorUserID, "delete", map[string]any{}, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM panda_licenses WHERE license_id = $1`, licenseID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func (r *pandaLicenseRepository) Import(ctx context.Context, records []service.PandaLicenseImportRecord, source string, now time.Time) (service.PandaLicenseImportResult, error) {
	result := service.PandaLicenseImportResult{}
	if len(records) == 0 {
		return result, nil
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "panda-license-import"); err != nil {
		return result, err
	}
	for i := range records {
		record := records[i]
		res, err := tx.ExecContext(ctx, `
			INSERT INTO panda_licenses (
				license_id, tenant_id, client_type, device_id, key_hash, key_version,
				verified, disabled, usage_date, used_seconds, created_at,
				verified_at, key_rotated_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			ON CONFLICT DO NOTHING`,
			record.LicenseID, record.TenantID, record.ClientType, record.DeviceID,
			record.KeyHash, record.KeyVersion, record.Verified, record.Disabled,
			record.UsageDate, record.UsedSeconds, record.CreatedAt,
			record.VerifiedAt, record.KeyRotatedAt, record.UpdatedAt,
		)
		if err != nil {
			return result, err
		}
		rows, err := res.RowsAffected()
		if err != nil {
			return result, err
		}
		if rows == 0 {
			result.Skipped++
			continue
		}
		result.Imported++
		if err := insertPandaAudit(ctx, tx, record.LicenseID, nil, "import_legacy", map[string]any{
			"source": source,
		}, now); err != nil {
			return result, err
		}
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}

func (r *pandaLicenseRepository) adminUpdate(
	ctx context.Context,
	licenseID string,
	actorUserID int64,
	action string,
	now time.Time,
	update func(*sql.Tx) (*service.PandaLicense, error),
) (*service.PandaLicense, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	item, err := update(tx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPandaLicenseNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := insertPandaAudit(ctx, tx, item.LicenseID, &actorUserID, action, map[string]any{
		"key_version": item.KeyVersion,
	}, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return item, nil
}

func queryPandaLicenseTx(ctx context.Context, tx *sql.Tx, where string, args ...any) (*service.PandaLicense, error) {
	row := tx.QueryRowContext(ctx, `SELECT `+pandaLicenseColumns+` FROM panda_licenses WHERE `+where, args...)
	return scanPandaLicense(row)
}

func normalizePandaUsageTx(ctx context.Context, tx *sql.Tx, item *service.PandaLicense, today, now time.Time) error {
	if item.UsageDate.Format("2006-01-02") == today.Format("2006-01-02") {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE panda_licenses
		SET usage_date = $2, used_seconds = 0, updated_at = $3
		WHERE license_id = $1`, item.LicenseID, today, now); err != nil {
		return err
	}
	item.UsageDate = today
	item.UsedSeconds = 0
	item.UpdatedAt = now
	return nil
}

func touchPandaLicenseTx(ctx context.Context, tx *sql.Tx, item *service.PandaLicense, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE panda_licenses
		SET last_seen_at = $2, updated_at = $2
		WHERE license_id = $1`, item.LicenseID, now); err != nil {
		return err
	}
	item.LastSeenAt = timePointer(now)
	item.UpdatedAt = now
	return nil
}

func insertPandaAudit(ctx context.Context, tx *sql.Tx, licenseID string, actorUserID *int64, action string, details map[string]any, now time.Time) error {
	payload, err := json.Marshal(details)
	if err != nil {
		return err
	}
	var actor any
	if actorUserID != nil && *actorUserID > 0 {
		actor = *actorUserID
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO panda_license_audits (license_id, actor_user_id, action, details, created_at)
		VALUES ($1, $2, $3, $4, $5)`, licenseID, actor, action, payload, now)
	return err
}

func buildPandaLicenseWhere(filter service.PandaLicenseListFilter) (string, []any) {
	clauses := []string{"1 = 1"}
	args := make([]any, 0, 5)
	add := func(clause string, value any) {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf(clause, len(args)))
	}
	if clientType := strings.TrimSpace(filter.ClientType); clientType == service.PandaClientTypeRelay || clientType == service.PandaClientTypeBlackjack || clientType == service.PandaClientTypeNewApp {
		add(`client_type = $%d`, clientType)
	}

	if search := strings.TrimSpace(filter.Search); search != "" {
		args = append(args, "%"+search+"%")
		index := len(args)
		clauses = append(clauses, fmt.Sprintf(
			`(license_id ILIKE $%d OR tenant_id ILIKE $%d OR device_id ILIKE $%d OR note ILIKE $%d)`, index, index, index, index,
		))
	}
	switch filter.Authorization {
	case "verified":
		clauses = append(clauses, "verified = TRUE")
	case "trial":
		clauses = append(clauses, "verified = FALSE")
	}
	switch filter.State {
	case "enabled":
		clauses = append(clauses, "disabled = FALSE")
	case "disabled":
		clauses = append(clauses, "disabled = TRUE")
	}
	switch filter.Presence {
	case "online":
		add(`last_seen_at >= $%d`, filter.OnlineThreshold)
	case "offline":
		add(`(last_seen_at IS NULL OR last_seen_at < $%d)`, filter.OnlineThreshold)
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}

func timePointer(value time.Time) *time.Time {
	return &value
}
