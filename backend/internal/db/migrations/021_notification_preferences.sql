-- 021_notification_preferences.sql — preferensi reminder absen per user.
-- Default NONAKTIF: tanpa baris berarti reminder_enabled = 0 (lihat repo).

CREATE TABLE IF NOT EXISTS notification_preferences (
    user_id          TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    reminder_enabled INTEGER NOT NULL DEFAULT 0,          -- 0/1, default NONAKTIF
    updated_at       TEXT NOT NULL
);
