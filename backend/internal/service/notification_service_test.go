package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

// Reminder preference (rencana E1): default nonaktif + 08:45 + Asia/Jakarta,
// dan patch semantics (field yang tak dikirim tidak menghapus nilai lama).
// Memakai migrasi 022 sungguhan (bukan AutoMigrate) supaya kolom reminder_time/
// reminder_timezone baru divalidasi lewat skema nyata, termasuk FK
// notification_preferences.user_id -> users(id).
func newReminderTestEnv(t *testing.T) (*NotificationService, *repo.UserRepository) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reminder.db")
	pool, err := db.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	gdb, err := db.OpenGORM(path)
	if err != nil {
		t.Fatalf("db.OpenGORM: %v", err)
	}
	userRepo := repo.NewUserRepository(pool)
	notifRepo := repo.NewNotificationRepository(gdb)
	prefRepo := repo.NewNotificationPreferenceRepository(gdb)
	return NewNotificationService(notifRepo, prefRepo), userRepo
}

func TestReminderPreference_DefaultDisabledWithDefaultTimeAndZone(t *testing.T) {
	svc, users := newReminderTestEnv(t)
	u := addUser(t, users, "reminder-a@test.dev", domain.RoleEmployee)
	pref, err := svc.ReminderPreference(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("ReminderPreference: %v", err)
	}
	if pref.ReminderEnabled {
		t.Fatal("default harus nonaktif")
	}
	if pref.ReminderTime != domain.DefaultReminderTime {
		t.Fatalf("ReminderTime = %q, want %q", pref.ReminderTime, domain.DefaultReminderTime)
	}
	if pref.ReminderTimezone != domain.DefaultReminderTimezone {
		t.Fatalf("ReminderTimezone = %q, want %q", pref.ReminderTimezone, domain.DefaultReminderTimezone)
	}
}

func TestReminderPreference_UpdatePreservesUnsentFields(t *testing.T) {
	svc, users := newReminderTestEnv(t)
	u := addUser(t, users, "reminder-b@test.dev", domain.RoleEmployee)
	ctx := context.Background()

	// Enable only: time/timezone stay at defaults.
	pref, err := svc.UpdateReminderPreference(ctx, u.ID, ptr(true), nil, nil)
	if err != nil {
		t.Fatalf("UpdateReminderPreference(enable): %v", err)
	}
	if !pref.ReminderEnabled || pref.ReminderTime != domain.DefaultReminderTime || pref.ReminderTimezone != domain.DefaultReminderTimezone {
		t.Fatalf("hasil tidak sesuai: %+v", pref)
	}

	// Change only the time: enabled + timezone must survive untouched.
	pref, err = svc.UpdateReminderPreference(ctx, u.ID, nil, ptr("07:00"), nil)
	if err != nil {
		t.Fatalf("UpdateReminderPreference(time): %v", err)
	}
	if !pref.ReminderEnabled {
		t.Fatal("reminder_enabled seharusnya tetap aktif (patch semantics)")
	}
	if pref.ReminderTime != "07:00" {
		t.Fatalf("ReminderTime = %q, want 07:00", pref.ReminderTime)
	}
	if pref.ReminderTimezone != domain.DefaultReminderTimezone {
		t.Fatalf("ReminderTimezone seharusnya tetap default, dapat %q", pref.ReminderTimezone)
	}

	// Change only the timezone: time + enabled must survive untouched.
	pref, err = svc.UpdateReminderPreference(ctx, u.ID, nil, nil, ptr("Asia/Makassar"))
	if err != nil {
		t.Fatalf("UpdateReminderPreference(timezone): %v", err)
	}
	if pref.ReminderTime != "07:00" || !pref.ReminderEnabled {
		t.Fatalf("time/enabled seharusnya tetap, dapat: %+v", pref)
	}
	if pref.ReminderTimezone != "Asia/Makassar" {
		t.Fatalf("ReminderTimezone = %q, want Asia/Makassar", pref.ReminderTimezone)
	}

	// Re-fetch to confirm persistence survives a fresh Get.
	fresh, err := svc.ReminderPreference(ctx, u.ID)
	if err != nil {
		t.Fatalf("ReminderPreference (re-fetch): %v", err)
	}
	if fresh.ReminderEnabled != pref.ReminderEnabled || fresh.ReminderTime != pref.ReminderTime || fresh.ReminderTimezone != pref.ReminderTimezone {
		t.Fatalf("Get setelah Update tidak konsisten: %+v vs %+v", fresh, pref)
	}
}

func TestReminderPreference_UsersAreIsolated(t *testing.T) {
	svc, users := newReminderTestEnv(t)
	a := addUser(t, users, "reminder-c@test.dev", domain.RoleEmployee)
	b := addUser(t, users, "reminder-d@test.dev", domain.RoleEmployee)
	ctx := context.Background()

	if _, err := svc.UpdateReminderPreference(ctx, a.ID, ptr(true), ptr("06:00"), ptr("Asia/Makassar")); err != nil {
		t.Fatalf("UpdateReminderPreference(user a): %v", err)
	}

	other, err := svc.ReminderPreference(ctx, b.ID)
	if err != nil {
		t.Fatalf("ReminderPreference(user b): %v", err)
	}
	if other.ReminderEnabled || other.ReminderTime != domain.DefaultReminderTime || other.ReminderTimezone != domain.DefaultReminderTimezone {
		t.Fatalf("user b harus tetap default, dapat: %+v", other)
	}
}
