package repo

import (
	"context"
	"testing"
)

func TestNotificationPreferenceRepository(t *testing.T) {
	ctx := context.Background()
	g := openTestGORM(t)
	if err := g.AutoMigrate(&notificationPreferenceRow{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	r := NewNotificationPreferenceRepository(g)

	// No row yet: default is disabled (NONAKTIF).
	pref, err := r.Get(ctx, "user-a")
	if err != nil {
		t.Fatalf("Get (no row): %v", err)
	}
	if pref.ReminderEnabled {
		t.Fatal("default ReminderEnabled should be false")
	}

	// Enable it.
	if err := r.SetReminderEnabled(ctx, "user-a", true); err != nil {
		t.Fatalf("SetReminderEnabled(true): %v", err)
	}
	pref, err = r.Get(ctx, "user-a")
	if err != nil {
		t.Fatalf("Get (enabled): %v", err)
	}
	if !pref.ReminderEnabled {
		t.Fatal("ReminderEnabled should be true after enabling")
	}

	// Other users are unaffected.
	other, err := r.Get(ctx, "user-b")
	if err != nil {
		t.Fatalf("Get (user-b): %v", err)
	}
	if other.ReminderEnabled {
		t.Fatal("user-b should still default to disabled")
	}

	// Disable again (upsert path, not just insert).
	if err := r.SetReminderEnabled(ctx, "user-a", false); err != nil {
		t.Fatalf("SetReminderEnabled(false): %v", err)
	}
	pref, err = r.Get(ctx, "user-a")
	if err != nil {
		t.Fatalf("Get (re-disabled): %v", err)
	}
	if pref.ReminderEnabled {
		t.Fatal("ReminderEnabled should be false after disabling")
	}
}
