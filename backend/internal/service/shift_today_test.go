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

func TestShiftToday(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-today.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	users := repo.NewUserRepository(pool)
	shifts := repo.NewShiftRepository(pool)
	employee := addUser(t, users, "scheduled@test.dev", domain.RoleEmployee)
	other := addUser(t, users, "unscheduled@test.dev", domain.RoleEmployee)
	night := domain.Shift{Code: "NIGHT", Name: "Malam", StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true, Active: true}
	if err := shifts.CreateShift(ctx, &night); err != nil {
		t.Fatal(err)
	}
	assignment := func(userID string) {
		t.Helper()
		if err := shifts.CreateAssignment(ctx, &domain.ShiftAssignment{
			UserID: userID, ShiftID: night.ID, StartDate: "2026-08-14", EndDate: "2026-08-14",
		}); err != nil {
			t.Fatal(err)
		}
	}
	assignment(employee.ID)

	svc := NewAttendanceService(repo.NewAttendanceRepository(pool), nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shifts)

	for _, tc := range []struct {
		name, userID string
		day, hour    int
		wantDate     string
	}{
		{"upcoming", employee.ID, 14, 9, "2026-08-14"},
		{"after midnight", employee.ID, 15, 2, "2026-08-14"},
		{"ended", employee.ID, 15, 7, ""},
		{"other employee", other.ID, 14, 9, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, date := svc.ShiftToday(ctx, tc.userID, time.Date(2026, 8, tc.day, tc.hour, 0, 0, 0, loc).UTC(), loc)
			if date != tc.wantDate || (tc.wantDate == "" && got != nil) ||
				(tc.wantDate != "" && (got == nil || got.ID != night.ID)) {
				t.Fatalf("got shift=%+v date=%q, want date=%q", got, date, tc.wantDate)
			}
		})
	}
}
