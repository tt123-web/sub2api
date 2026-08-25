CREATE TABLE IF NOT EXISTS panda_relay_logs (
    id BIGSERIAL PRIMARY KEY,
    event_id CHAR(32) NOT NULL UNIQUE,
    reported_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    level VARCHAR(10) NOT NULL,
    event VARCHAR(64) NOT NULL,
    license_id VARCHAR(12) NOT NULL DEFAULT '',
    tenant_id VARCHAR(80) NOT NULL DEFAULT '',
    account_suffix VARCHAR(16) NOT NULL DEFAULT '',
    operation VARCHAR(40) NOT NULL DEFAULT '',
    code VARCHAR(64) NOT NULL DEFAULT '',
    message VARCHAR(1000) NOT NULL,
    context JSONB NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT panda_relay_logs_level_check
        CHECK (level IN ('debug', 'info', 'warning', 'error', 'critical'))
);

CREATE INDEX IF NOT EXISTS idx_panda_relay_logs_reported
    ON panda_relay_logs (reported_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_panda_relay_logs_tenant_reported
    ON panda_relay_logs (tenant_id, reported_at DESC);

CREATE INDEX IF NOT EXISTS idx_panda_relay_logs_level_reported
    ON panda_relay_logs (level, reported_at DESC);

CREATE INDEX IF NOT EXISTS idx_panda_relay_logs_event_reported
    ON panda_relay_logs (event, reported_at DESC);

CREATE INDEX IF NOT EXISTS idx_panda_relay_logs_received
    ON panda_relay_logs (received_at);
