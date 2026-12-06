-- 026_attendance_source_checkpoint.sql — izinkan source='checkpoint' pada
-- attendances (issue #30, approve checkpoint). SQLite tidak bisa ALTER CHECK
-- in place, jadi tabel dibangun ulang: salin data lama -> buat tabel baru
-- dengan CHECK diperlebar -> ganti nama. db.go sudah mematikan foreign_keys
-- di sekitar setiap file migrasi (lihat komentar "rebuild" di db.go), jadi
-- pola ini aman dijalankan di sini. Aditif untuk data: tidak ada baris yang
-- dihapus atau diubah nilainya.

CREATE TABLE attendances_new (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type            TEXT NOT NULL CHECK (type IN ('check_in', 'check_out')),
    status          TEXT NOT NULL CHECK (status IN ('on_time', 'late')),
    photo_path      TEXT NOT NULL DEFAULT '',
    latitude        REAL,
    longitude       REAL,
    occurred_at     TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    distance_m      INTEGER,
    address         TEXT NOT NULL DEFAULT '',
    notes           TEXT NOT NULL DEFAULT '',
    device          TEXT NOT NULL DEFAULT '',
    ip_address      TEXT NOT NULL DEFAULT '',
    source          TEXT NOT NULL DEFAULT 'app'
        CHECK (source IN ('app', 'qr', 'manual', 'checkpoint')),
    approval_status TEXT NOT NULL DEFAULT 'pending'
        CHECK (approval_status IN ('pending', 'approved', 'rejected')),
    approved_by     TEXT,
    approved_at     TEXT,
    rejection_reason TEXT NOT NULL DEFAULT '',
    location_id     TEXT REFERENCES locations(id),
    shift_id        TEXT NULL REFERENCES shifts(id)
);

INSERT INTO attendances_new (id, user_id, type, status, photo_path, latitude,
    longitude, occurred_at, created_at, distance_m, address, notes, device,
    ip_address, source, approval_status, approved_by, approved_at,
    rejection_reason, location_id, shift_id)
SELECT id, user_id, type, status, photo_path, latitude,
    longitude, occurred_at, created_at, distance_m, address, notes, device,
    ip_address, source, approval_status, approved_by, approved_at,
    rejection_reason, location_id, shift_id
FROM attendances;

DROP TABLE attendances;
ALTER TABLE attendances_new RENAME TO attendances;

CREATE INDEX IF NOT EXISTS idx_attendances_user_date
    ON attendances (user_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_attendances_user_type_date
    ON attendances (user_id, type, occurred_at);
CREATE INDEX IF NOT EXISTS idx_attendances_shift
    ON attendances (shift_id);
