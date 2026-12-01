ALTER TABLE workstations
    ADD COLUMN IF NOT EXISTS shell_state text NOT NULL DEFAULT 'unconfigured',
    ADD COLUMN IF NOT EXISTS shell_state_changed_at timestamptz;

CREATE TABLE IF NOT EXISTS workstation_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workstation_id uuid NOT NULL REFERENCES workstations(id) ON DELETE CASCADE,
    actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    event_type text NOT NULL,
    details jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS workstation_events_time_idx
    ON workstation_events (occurred_at DESC);

CREATE TABLE IF NOT EXISTS master_security_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    event_type text NOT NULL,
    details jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS master_security_settings (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    totp_secret_ciphertext bytea,
    totp_enabled boolean NOT NULL DEFAULT false,
    failed_totp_attempts integer NOT NULL DEFAULT 0,
    totp_locked_until timestamptz
);

INSERT INTO master_security_settings (singleton)
VALUES (true)
ON CONFLICT (singleton) DO NOTHING;
