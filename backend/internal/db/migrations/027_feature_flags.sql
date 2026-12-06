-- 027_feature_flags.sql — typed feature-flag/entitlement model (AF-02,
-- issue #172 / #109 §C). Aditif: tidak menyentuh settings atau tabel lain.
-- Unknown/new flags default off (ditangani di application, bukan di DB).
-- revision dipakai untuk optimistic concurrency saat update.

CREATE TABLE IF NOT EXISTS feature_flags (
    key         TEXT PRIMARY KEY,
    enabled     INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    kind        TEXT NOT NULL DEFAULT 'release'
        CHECK (kind IN ('release', 'operational', 'entitlement')),
    description TEXT NOT NULL DEFAULT '',
    owner       TEXT NOT NULL DEFAULT '',
    expires_at  TEXT,                       -- RFC3339 UTC, nullable
    revision    INTEGER NOT NULL DEFAULT 1,
    updated_at  TEXT NOT NULL,
    updated_by  TEXT NOT NULL DEFAULT ''
);

-- Append-only through application code; no UPDATE/DELETE path is exposed.
CREATE TABLE IF NOT EXISTS feature_flag_audit_logs (
    id         TEXT PRIMARY KEY,
    key        TEXT NOT NULL,
    old_value  INTEGER,                     -- nullable: NULL on first creation
    new_value  INTEGER NOT NULL CHECK (new_value IN (0, 1)),
    actor_id   TEXT NOT NULL DEFAULT '',
    reason     TEXT NOT NULL DEFAULT '',
    revision   INTEGER NOT NULL,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_feature_flag_audit_logs_key ON feature_flag_audit_logs (key);
