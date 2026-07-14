CREATE TABLE IF NOT EXISTS panda_licenses (
    id BIGSERIAL PRIMARY KEY,
    license_id VARCHAR(12) NOT NULL UNIQUE,
    tenant_id VARCHAR(80) NOT NULL UNIQUE,
    device_id CHAR(64) NOT NULL UNIQUE,
    key_hash CHAR(64) NOT NULL UNIQUE,
    key_version INTEGER NOT NULL DEFAULT 1 CHECK (key_version > 0),
    verified BOOLEAN NOT NULL DEFAULT FALSE,
    disabled BOOLEAN NOT NULL DEFAULT FALSE,
    usage_date DATE NOT NULL DEFAULT ((CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai')::date),
    used_seconds DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (used_seconds >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    verified_at TIMESTAMPTZ,
    key_rotated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_panda_licenses_verified_disabled
    ON panda_licenses (verified, disabled);
CREATE INDEX IF NOT EXISTS idx_panda_licenses_last_seen_at
    ON panda_licenses (last_seen_at DESC);

CREATE TABLE IF NOT EXISTS panda_license_audits (
    id BIGSERIAL PRIMARY KEY,
    license_id VARCHAR(12) NOT NULL REFERENCES panda_licenses(license_id) ON DELETE CASCADE,
    actor_user_id BIGINT,
    action VARCHAR(40) NOT NULL,
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_panda_license_audits_license_created
    ON panda_license_audits (license_id, created_at DESC);
