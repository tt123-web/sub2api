ALTER TABLE panda_licenses
    ADD COLUMN IF NOT EXISTS client_type VARCHAR(32) NOT NULL DEFAULT 'panda_relay';

ALTER TABLE panda_licenses
    DROP CONSTRAINT IF EXISTS panda_licenses_device_id_key;

CREATE UNIQUE INDEX IF NOT EXISTS idx_panda_licenses_client_device
    ON panda_licenses (client_type, device_id);

CREATE INDEX IF NOT EXISTS idx_panda_licenses_client_type
    ON panda_licenses (client_type, created_at DESC);
