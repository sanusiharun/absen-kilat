package repo

import (
	"context"
	"testing"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

func TestNotificationPreferenceRepository(t *testing.T) {
	ctx := context.Background()
	g := openTestGORM(t)
	if err := g.AutoMigrate(&notificationPreferenceRow{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	r := NewNotificationPreferenceRepository(g)

	// No row yet: default is disabled + 08:45 + Asia/Jakarta (NONAKTIF, rencana E1).
	pref, err := r.Get(ctx, "user-a")
	if err != nil {
		t.Fatalf("Get (no row): %v", err)
	}
	if pref.ReminderEnabled {
		t.Fatal("default ReminderEnabled should be false")
	}
	if pref.ReminderTime != domain.DefaultReminderTime {
		t.Fatalf("default ReminderTime = %q, want %q", pref.ReminderTime, domain.DefaultReminderTime)
	}
	if pref.ReminderTimezone != domain.DefaultReminderTimezone {
		t.Fatalf("default ReminderTimezone = %q, want %q", pref.ReminderTimezone, domain.DefaultReminderTimezone)
	}

	// Enable it and change time/timezone.
	if err := r.Set(ctx, "user-a", domain.NotificationPreference{
		ReminderEnabled: true, ReminderTime: "07:30", ReminderTimezone: "Asia/Makassar",
	}); err != nil {
		t.Fatalf("Set (enabled): %v", err)
	}
	pref, err = r.Get(ctx, "user-a")
	if err != nil {
		t.Fatalf("Get (enabled): %v", err)
	}
	if !pref.ReminderEnabled || pref.ReminderTime != "07:30" || pref.ReminderTimezone != "Asia/Makassar" {
		t.Fatalf("preference tersimpan tidak sesuai: %+v", pref)
	}

	// Other users are unaffected.
	other, err := r.Get(ctx, "user-b")
	if err != nil {
		t.Fatalf("Get (user-b): %v", err)
	}
	if other.ReminderEnabled || other.ReminderTime != domain.DefaultReminderTime || other.ReminderTimezone != domain.DefaultReminderTimezone {
		t.Fatalf("user-b harus tetap default, dapat: %+v", other)
	}

	// Disable again (upsert path, not just insert); time/timezone carried by caller.
	if err := r.Set(ctx, "user-a", domain.NotificationPreference{
		ReminderEnabled: false, ReminderTime: "07:30", ReminderTimezone: "Asia/Makassar",
	}); err != nil {
		t.Fatalf("Set (disabled): %v", err)
	}
	pref, err = r.Get(ctx, "user-a")
	if err != nil {
		t.Fatalf("Get (re-disabled): %v", err)
	}
	if pref.ReminderEnabled {
		t.Fatal("ReminderEnabled should be false after disabling")
	}
	if pref.ReminderTime != "07:30" || pref.ReminderTimezone != "Asia/Makassar" {
		t.Fatalf("time/timezone seharusnya tetap tersimpan: %+v", pref)
	}
}
