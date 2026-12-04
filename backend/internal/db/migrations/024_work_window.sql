-- Toleransi telat (menit) setelah settings.work_start. Nilai yang sudah ada tidak ditimpa.
INSERT OR IGNORE INTO settings (key, value) VALUES ('late_grace_minutes', '10');
