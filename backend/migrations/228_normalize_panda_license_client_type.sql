ALTER TABLE panda_licenses
    ADD COLUMN IF NOT EXISTS client_type VARCHAR(32) NOT NULL DEFAULT 'panda_relay';

UPDATE panda_licenses
SET client_type = 'panda_relay'
WHERE client_type IS NULL OR BTRIM(client_type) = '';

ALTER TABLE panda_licenses
    ALTER COLUMN client_type SET DEFAULT 'panda_relay',
    ALTER COLUMN client_type SET NOT NULL;
