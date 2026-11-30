package repo

import (
	"context"
	"sync"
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

// Patch harus ATOMIK dan PARTIAL: dua patch paralel pada field berbeda tidak boleh
// saling menimpa (regresi review PR #102 putaran 3 — sebelumnya Get lalu Set seluruh kolom).
func TestNotificationPreferencePatch_ConcurrentDifferentFieldsBothPersist(t *testing.T) {
	ctx := context.Background()
	g := openTestGORM(t)
	if err := g.AutoMigrate(&notificationPreferenceRow{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	r := NewNotificationPreferenceRepository(g)

	enabled := true
	zone := "Asia/Makassar"
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, errs[0] = r.Patch(ctx, "user-par", &enabled, nil, nil)
	}()
	go func() {
		defer wg.Done()
		<-start
		_, errs[1] = r.Patch(ctx, "user-par", nil, nil, &zone)
	}()
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("patch %d: %v", i, err)
		}
	}
	pref, err := r.Get(ctx, "user-par")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !pref.ReminderEnabled {
		t.Fatalf("reminder_enabled hilang (lost update): %+v", pref)
	}
	if pref.ReminderTimezone != zone {
		t.Fatalf("reminder_timezone = %q, want %q (lost update)", pref.ReminderTimezone, zone)
	}
	if pref.ReminderTime != domain.DefaultReminderTime {
		t.Fatalf("reminder_time = %q, harus tetap default %q", pref.ReminderTime, domain.DefaultReminderTime)
	}
}

// Patch dengan field yang tidak dikirim harus mempertahankan nilai lama.
func TestNotificationPreferencePatch_PartialKeepsUnsentFields(t *testing.T) {
	ctx := context.Background()
	g := openTestGORM(t)
	if err := g.AutoMigrate(&notificationPreferenceRow{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	r := NewNotificationPreferenceRepository(g)

	timeStr := "07:15"
	if _, err := r.Patch(ctx, "user-u", nil, &timeStr, nil); err != nil {
		t.Fatalf("Patch time: %v", err)
	}
	zone := "Asia/Jayapura"
	pref, err := r.Patch(ctx, "user-u", nil, nil, &zone)
	if err != nil {
		t.Fatalf("Patch zone: %v", err)
	}
	if pref.ReminderTime != timeStr {
		t.Fatalf("reminder_time = %q, want %q (nilai lama harus dipertahankan)", pref.ReminderTime, timeStr)
	}
	if pref.ReminderTimezone != zone {
		t.Fatalf("reminder_timezone = %q, want %q", pref.ReminderTimezone, zone)
	}
}
