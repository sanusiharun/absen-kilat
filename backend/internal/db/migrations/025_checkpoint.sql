-- 025_checkpoint.sql — pengajuan checkpoint / regularisasi absensi (issue #27). Aditif.
-- Nomor 012 pada issue sudah terpakai. Record attendances asli tidak diubah.
-- UNIQUE (user_id, date) sekaligus menjadi index (user_id, date).
CREATE TABLE IF NOT EXISTS checkpoint_requests (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES users(id),
    date             TEXT NOT NULL,                 -- YYYY-MM-DD (tanggal kerja, lokal)
    check_in_at      TEXT,                          -- RFC3339 UTC
    check_out_at     TEXT,                          -- RFC3339 UTC
    reason           TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected')),
    decided_by       TEXT,                          -- users.id
    decided_at       TEXT,                          -- RFC3339 UTC
    rejection_reason TEXT NOT NULL DEFAULT '',
    attendance_id    TEXT REFERENCES attendances(id),
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    UNIQUE (user_id, date)
);
