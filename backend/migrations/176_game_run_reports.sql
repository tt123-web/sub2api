CREATE TABLE IF NOT EXISTS game_run_reports (
    id BIGSERIAL PRIMARY KEY,
    report_id UUID NOT NULL UNIQUE,
    game_name VARCHAR(100) NOT NULL,
    stop_type VARCHAR(20) NOT NULL,
    stop_reason VARCHAR(500) NOT NULL DEFAULT '',
    turnover DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (turnover >= 0),
    balance DOUBLE PRECISION,
    rounds INTEGER NOT NULL DEFAULT 0 CHECK (rounds >= 0),
    reported_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT game_run_reports_stop_type_check
        CHECK (stop_type IN ('manual', 'abnormal'))
);

CREATE INDEX IF NOT EXISTS idx_game_run_reports_reported
    ON game_run_reports (reported_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_game_run_reports_game_reported
    ON game_run_reports (game_name, reported_at DESC);

CREATE INDEX IF NOT EXISTS idx_game_run_reports_stop_type_reported
    ON game_run_reports (stop_type, reported_at DESC);
