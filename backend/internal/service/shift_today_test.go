package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

func TestShiftTodayAndNeedsActionSQLite(t *testing.T) {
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
	other := addUser(t, users, "isolated@test.dev", domain.RoleEmployee)
	closed := addUser(t, users, "closed@test.dev", domain.RoleEmployee)
	dayWorker := addUser(t, users, "day-worker@test.dev", domain.RoleEmployee)
	neverCheckedIn := addUser(t, users, "never-checked-in@test.dev", domain.RoleEmployee)
	night := domain.Shift{Code: "NIGHT", Name: "Malam", StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true, Active: true}
	if err := shifts.CreateShift(ctx, &night); err != nil {
		t.Fatal(err)
	}
	if err := shifts.CreateAssignment(ctx, &domain.ShiftAssignment{UserID: employee.ID, ShiftID: night.ID, StartDate: "2026-08-14", EndDate: "2026-08-14"}); err != nil {
		t.Fatal(err)
	}
	if err := shifts.CreateAssignment(ctx, &domain.ShiftAssignment{UserID: closed.ID, ShiftID: night.ID, StartDate: "2026-08-14", EndDate: "2026-08-14"}); err != nil {
		t.Fatal(err)
	}
	if err := shifts.CreateAssignment(ctx, &domain.ShiftAssignment{UserID: neverCheckedIn.ID, ShiftID: night.ID, StartDate: "2026-08-14", EndDate: "2026-08-14"}); err != nil {
		t.Fatal(err)
	}
	day := domain.Shift{Code: "DAY", Name: "Siang", StartTime: "09:00", EndTime: "17:00", Active: true}
	if err := shifts.CreateShift(ctx, &day); err != nil {
		t.Fatal(err)
	}
	if err := shifts.CreateAssignment(ctx, &domain.ShiftAssignment{UserID: dayWorker.ID, ShiftID: day.ID, StartDate: "2026-08-15", EndDate: "2026-08-15"}); err != nil {
		t.Fatal(err)
	}
	svc := NewAttendanceService(repo.NewAttendanceRepository(pool), nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shifts)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 8, day, hour, minute, 0, 0, loc) }
	state, err := svc.ShiftToday(ctx, employee.ID, at(15, 2, 0), loc)
	if err != nil || state.Shift == nil || state.Date != "2026-08-14" || state.NeedsAction {
		t.Fatalf("scheduled state=%+v err=%v", state, err)
	}
	if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: employee.ID, Now: at(14, 22, 5), Location: loc}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: employee.ID, Now: at(15, 8, 30), Location: loc}); !errors.Is(err, ErrCheckOutBeforeCheckIn) {
		t.Fatalf("outside checkout err=%v", err)
	}
	state, err = svc.ShiftToday(ctx, employee.ID, at(15, 8, 30), loc)
	if err != nil || !state.NeedsAction || state.NeedsActionReason != needsActionOpenShiftExpired {
		t.Fatalf("expired state=%+v err=%v", state, err)
	}
	isolated, err := svc.ShiftToday(ctx, other.ID, at(15, 8, 30), loc)
	if err != nil || isolated.NeedsAction || isolated.Shift != nil {
		t.Fatalf("isolated state=%+v err=%v", isolated, err)
	}
	if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: closed.ID, Now: at(14, 22, 5), Location: loc}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: closed.ID, Now: at(15, 6, 10), Location: loc}); err != nil {
		t.Fatal(err)
	}
	closedState, err := svc.ShiftToday(ctx, closed.ID, at(15, 8, 30), loc)
	if err != nil || closedState.NeedsAction {
		t.Fatalf("closed state=%+v err=%v", closedState, err)
	}
	dayState, err := svc.ShiftToday(ctx, dayWorker.ID, at(15, 12, 0), loc)
	if err != nil || dayState.Shift == nil || dayState.Shift.ID != day.ID || dayState.NeedsAction {
		t.Fatalf("plain day-shift state=%+v err=%v", dayState, err)
	}
	neverState, err := svc.ShiftToday(ctx, neverCheckedIn.ID, at(15, 8, 30), loc)
	if err != nil || neverState.NeedsAction {
		t.Fatalf("night shift without check-in state=%+v err=%v", neverState, err)
	}
}

func TestShiftTodayRepoErrorsFailClosed(t *testing.T) {
	boom := errors.New("db: connection reset")
	cases := []struct {
		name     string
		provider *fakeShiftProvider
	}{
		{"assignments", &fakeShiftProvider{assignErr: boom}},
		{"find", &fakeShiftProvider{assignments: []domain.ShiftAssignment{{UserID: "u1", ShiftID: "s1", StartDate: "2026-08-01", EndDate: "2026-08-31"}}, findErr: boom}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewAttendanceService(&fakeAttendanceRepo{}, nil, nil, 9, OfficeConfig{})
			svc.SetShiftProvider(tc.provider)
			state, err := svc.ShiftToday(context.Background(), "u1", time.Date(2026, 8, 14, 9, 0, 0, 0, wib), wib)
			if state != nil || !errors.Is(err, boom) {
				t.Fatalf("state=%+v err=%v", state, err)
			}
		})
	}
}

func TestShiftTodayShiftNotFoundIsNoShift(t *testing.T) {
	provider := &fakeShiftProvider{assignments: []domain.ShiftAssignment{{UserID: "u1", ShiftID: "missing", StartDate: "2026-08-01", EndDate: "2026-08-31"}}, shifts: map[string]domain.Shift{}}
	svc := NewAttendanceService(&fakeAttendanceRepo{}, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(provider)
	state, err := svc.ShiftToday(context.Background(), "u1", time.Date(2026, 8, 14, 9, 0, 0, 0, wib), wib)
	if err != nil || state == nil || state.Shift != nil || state.NeedsAction {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}

func TestHistoricalCheckoutOutsideWindowKeepsAnchorAttribution(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "historical-outside.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	user := addUser(t, repo.NewUserRepository(pool), "historical@test.dev", domain.RoleEmployee)
	shiftRepo := repo.NewShiftRepository(pool)
	shift := domain.Shift{Code: "OLD-NIGHT", Name: "Malam", StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true, Active: true}
	if err := shiftRepo.CreateShift(ctx, &shift); err != nil {
		t.Fatal(err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{UserID: user.ID, ShiftID: shift.ID, StartDate: "2026-08-14", EndDate: "2026-08-14"}); err != nil {
		t.Fatal(err)
	}
	attendanceRepo := repo.NewAttendanceRepository(pool)
	for _, row := range []domain.Attendance{
		{UserID: user.ID, Type: domain.AttendanceCheckIn, Status: domain.StatusOnTime, OccurredAt: time.Date(2026, 8, 14, 22, 5, 0, 0, loc).UTC()},
		{UserID: user.ID, Type: domain.AttendanceCheckOut, Status: domain.StatusOnTime, OccurredAt: time.Date(2026, 8, 15, 8, 30, 0, 0, loc).UTC()},
	} {
		row := row
		if err := attendanceRepo.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewAttendanceService(attendanceRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)
	anchor, err := svc.ListByDate(ctx, user.ID, time.Date(2026, 8, 14, 12, 0, 0, 0, loc), loc)
	if err != nil || len(anchor) != 2 || anchor[1].Type != domain.AttendanceCheckOut {
		t.Fatalf("anchor rows=%+v err=%v", anchor, err)
	}
	next, err := svc.ListByDate(ctx, user.ID, time.Date(2026, 8, 15, 12, 0, 0, 0, loc), loc)
	if err != nil || len(next) != 0 {
		t.Fatalf("next-day rows=%+v err=%v", next, err)
	}
	state, err := svc.ShiftToday(ctx, user.ID, time.Date(2026, 8, 15, 8, 30, 0, 0, loc), loc)
	if err != nil || state.NeedsAction {
		t.Fatalf("legacy orphan closes both history and needs_action state=%+v err=%v", state, err)
	}
}
