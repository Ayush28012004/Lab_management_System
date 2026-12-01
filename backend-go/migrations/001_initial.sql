CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    student_id text UNIQUE,
    full_name text NOT NULL,
    password_hash text NOT NULL,
    role text NOT NULL CHECK (role IN ('admin', 'student')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS workstations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    hostname text NOT NULL UNIQUE,
    ip_address inet,
    mac_address macaddr,
    operating_system text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'offline',
    assigned_student_id uuid REFERENCES users(id) ON DELETE SET NULL,
    active_application text,
    cpu_percent integer NOT NULL DEFAULT 0 CHECK (cpu_percent BETWEEN 0 AND 100),
    memory_percent integer NOT NULL DEFAULT 0 CHECK (memory_percent BETWEEN 0 AND 100),
    last_heartbeat_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tools (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    display_name text NOT NULL,
    launch_command text NOT NULL,
    install_command text NOT NULL,
    activated boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS workstation_tools (
    workstation_id uuid NOT NULL REFERENCES workstations(id) ON DELETE CASCADE,
    tool_id uuid NOT NULL REFERENCES tools(id) ON DELETE CASCADE,
    installed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workstation_id, tool_id)
);

CREATE TABLE IF NOT EXISTS sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workstation_id uuid REFERENCES workstations(id) ON DELETE CASCADE,
    login_at timestamptz NOT NULL DEFAULT now(),
    logout_at timestamptz,
    active boolean NOT NULL DEFAULT true
);

ALTER TABLE sessions ALTER COLUMN workstation_id DROP NOT NULL;

CREATE TABLE IF NOT EXISTS activity_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    workstation_id uuid NOT NULL REFERENCES workstations(id) ON DELETE CASCADE,
    event_type text NOT NULL,
    application_name text,
    cpu_percent integer,
    memory_percent integer,
    occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS workstation_commands (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workstation_id uuid NOT NULL REFERENCES workstations(id) ON DELETE CASCADE,
    command_type text NOT NULL,
    tool_id text,
    created_at timestamptz NOT NULL DEFAULT now(),
    delivered_at timestamptz
);

ALTER TABLE workstation_commands ADD COLUMN IF NOT EXISTS tool_id text;

CREATE INDEX IF NOT EXISTS activity_events_workstation_time_idx
    ON activity_events (workstation_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS sessions_active_idx
    ON sessions (active) WHERE active = true;

\getenv master_admin_password LAB_MASTER_ADMIN_PASSWORD

INSERT INTO users (student_id, full_name, password_hash, role)
SELECT 'admin', 'Lab Administrator', crypt(:'master_admin_password', gen_salt('bf')), 'admin'
WHERE NOT EXISTS (SELECT 1 FROM users WHERE student_id = 'admin');

UPDATE users
SET full_name = 'Lab Administrator',
    active = true,
    updated_at = now()
WHERE student_id = 'admin' AND role = 'admin';

INSERT INTO tools (display_name, launch_command, install_command, activated)
SELECT 'Visual Studio Code', 'code', 'Microsoft.VisualStudioCode', true
WHERE NOT EXISTS (SELECT 1 FROM tools WHERE display_name = 'Visual Studio Code');

INSERT INTO tools (display_name, launch_command, install_command, activated)
SELECT 'Windows Terminal', 'powershell.exe', 'Microsoft.WindowsTerminal', true
WHERE NOT EXISTS (SELECT 1 FROM tools WHERE display_name = 'Windows Terminal');

INSERT INTO tools (display_name, launch_command, install_command, activated)
SELECT 'Text Editor (Notepad)', 'notepad.exe', 'notepad.exe', true
WHERE NOT EXISTS (SELECT 1 FROM tools WHERE display_name = 'Text Editor (Notepad)');

INSERT INTO tools (display_name, launch_command, install_command, activated)
SELECT 'Temp Files Space', 'explorer.exe', 'explorer.exe', true
WHERE NOT EXISTS (SELECT 1 FROM tools WHERE display_name = 'Temp Files Space');
