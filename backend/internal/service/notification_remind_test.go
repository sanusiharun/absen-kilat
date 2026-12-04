package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

func TestRemindNotCheckedIn(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "remind.db")
	pool, err := db.Open(ctx, path)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	gdb, err := db.OpenGORM(path)
	if err != nil {
		t.Fatalf("db.OpenGORM: %v", err)
	}
	users := repo.NewUserRepository(pool)
	attendances := repo.NewAttendanceRepository(pool)
	svc := NewNotificationService(repo.NewNotificationRepository(gdb), repo.NewNotificationPreferenceRepository(gdb))

	add := func(email string, active, enabled bool) string {
		u := &domain.User{Email: email, Name: "U", PasswordHash: "x", Role: domain.RoleEmployee, NotificationEnabled: enabled}
		if err := users.Create(ctx, u); err != nil {
			t.Fatalf("create: %v", err)
		}
		if !active { // Create always starts accounts active
			u.IsActive = false
			if err := users.Update(ctx, u); err != nil {
				t.Fatalf("deactivate: %v", err)
			}
		}
		return u.ID
	}
	// The service uses the real clock for created_at, so "now" must be today.
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	checkIn := func(userID string, at time.Time) {
		a := &domain.Attendance{UserID: userID, Type: domain.AttendanceCheckIn, Status: domain.StatusLate, OccurredAt: at}
		if err := attendances.Create(ctx, a); err != nil {
			t.Fatalf("check in: %v", err)
		}
	}
	missing := add("missing@test.dev", true, true)
	yesterday := add("yesterday@test.dev", true, true)
	checkIn(yesterday, midnight.Add(-time.Second))
	present := add("present@test.dev", true, true)
	checkIn(present, midnight)
	inactive := add("inactive@test.dev", false, true)
	optedOut := add("optout@test.dev", true, false)

	for i, want := range []int{2, 0} { // second trigger must not duplicate
		sent, err := svc.RemindNotCheckedIn(ctx, now)
		if err != nil {
			t.Fatalf("RemindNotCheckedIn: %v", err)
		}
		if sent != want {
			t.Fatalf("trigger %d: sent = %d, want %d", i+1, sent, want)
		}
	}
	for id, want := range map[string]int{missing: 1, yesterday: 1, present: 0, inactive: 0, optedOut: 0} {
		list, err := svc.List(ctx, id)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(list) != want {
			t.Fatalf("user %s: %d notifications, want %d", id, len(list), want)
		}
	}
}
