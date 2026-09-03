-- app_call_logs records mqpk app business calls.
CREATE TABLE IF NOT EXISTS app_call_logs (
    id BIGSERIAL PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL DEFAULT '',
    room VARCHAR(64) NOT NULL DEFAULT '',
    action VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_app_call_logs_user_time ON app_call_logs (user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_app_call_logs_room_time ON app_call_logs (room, created_at);
CREATE INDEX IF NOT EXISTS idx_app_call_logs_action_time ON app_call_logs (action, created_at);

COMMENT ON TABLE app_call_logs IS 'External mqpk app business call records';
COMMENT ON COLUMN app_call_logs.user_id IS 'External mqpk user ID; empty for inject_off';
COMMENT ON COLUMN app_call_logs.room IS 'External mqpk room number; empty for inject_off';
COMMENT ON COLUMN app_call_logs.action IS 'inject, inject_off, or peek';
COMMENT ON COLUMN app_call_logs.created_at IS 'Call time';
