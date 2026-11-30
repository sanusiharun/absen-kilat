-- 022_notification_preferences_reminder_time.sql — tambah jam & zona waktu
-- reminder (rencana E1). Default 08:45 / Asia/Jakarta berlaku untuk baris
-- lama (backfill via DEFAULT) maupun user baru tanpa preferensi tersimpan.

ALTER TABLE notification_preferences ADD COLUMN reminder_time TEXT NOT NULL DEFAULT '08:45';
ALTER TABLE notification_preferences ADD COLUMN reminder_timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta';
