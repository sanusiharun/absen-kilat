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
		{"ended at nominal end without check-in", employee.ID, 15, 6, ""},
		{"ended", employee.ID, 15, 7, ""},
		{"other employee", other.ID, 14, 9, ""},
		{"other employee after midnight", other.ID, 15, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, date, err := svc.ShiftToday(ctx, tc.userID, time.Date(2026, 8, tc.day, tc.hour, 0, 0, 0, loc).UTC(), loc)
			if err != nil || date != tc.wantDate || (tc.wantDate == "" && got != nil) ||
				(tc.wantDate != "" && (got == nil || got.ID != night.ID)) {
				t.Fatalf("got shift=%+v date=%q err=%v, want date=%q", got, date, err, tc.wantDate)
			}
		})
	}

	check := func(at time.Time, want *domain.Shift, wantDate string) {
		t.Helper()
		got, date, err := svc.ShiftToday(ctx, employee.ID, at.UTC(), loc)
		if err != nil || date != wantDate || (want == nil && got != nil) || (want != nil && (got == nil || got.ID != want.ID)) {
			t.Fatalf("at %s: shift=%+v date=%q err=%v, want shift=%+v date=%q", at, got, date, err, want, wantDate)
		}
	}
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, 8, day, hour, minute, 0, 0, loc)
	}
	input := func(at time.Time) AttendanceInput {
		return AttendanceInput{UserID: employee.ID, Now: at, Location: loc}
	}
	if _, err := svc.CheckOut(ctx, input(at(15, 2, 0))); !errors.Is(err, ErrCheckOutBeforeCheckIn) {
		t.Fatalf("checkout without check-in: %v", err)
	}
	if in, err := svc.CheckIn(ctx, input(at(14, 20, 0))); err != nil || in.Status != domain.StatusOnTime {
		t.Fatalf("check-in at window start: %+v, %v", in, err)
	}
	check(at(15, 2, 0), &night, "2026-08-14")
	check(at(15, 6, 0), &night, "2026-08-14")
	check(at(15, 7, 59), &night, "2026-08-14")
	check(at(15, 8, 0), nil, "")
	check(at(15, 8, 1), nil, "")
	if _, err := svc.CheckOut(ctx, input(at(15, 8, 0))); !errors.Is(err, ErrCheckOutBeforeCheckIn) {
		t.Fatalf("checkout at exclusive window end: %v", err)
	}
	got, date, err := svc.ShiftToday(ctx, other.ID, at(15, 2, 0), loc)
	if err != nil || got != nil || date != "" {
		t.Fatalf("other employee got shift=%+v date=%q err=%v", got, date, err)
	}

	day := domain.Shift{Code: "DAY", Name: "Pagi", StartTime: "08:00", EndTime: "17:00", Active: true}
	if err := shifts.CreateShift(ctx, &day); err != nil {
		t.Fatal(err)
	}
	assign := func(shiftID, date string) {
		t.Helper()
		if err := shifts.CreateAssignment(ctx, &domain.ShiftAssignment{
			UserID: employee.ID, ShiftID: shiftID, StartDate: date, EndDate: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	assign(night.ID, "2026-08-15")
	check(at(15, 4, 0), &night, "2026-08-14")
	if _, err := svc.CheckOut(ctx, input(at(15, 5, 0))); err != nil {
		t.Fatal(err)
	}
	check(at(15, 5, 0), &night, "2026-08-15")
	check(at(15, 5, 1), &night, "2026-08-15")
	if _, err := svc.CheckIn(ctx, input(at(15, 20, 0))); err != nil {
		t.Fatalf("check-in for consecutive shift: %v", err)
	}

	assign(day.ID, "2026-08-16")
	check(at(16, 4, 0), &night, "2026-08-15")
	if _, err := svc.CheckOut(ctx, input(at(16, 5, 0))); err != nil {
		t.Fatal(err)
	}
	check(at(16, 5, 1), &day, "2026-08-16")
	if _, err := svc.CheckIn(ctx, input(at(16, 7, 30))); err != nil {
		t.Fatalf("check-in after transition to regular shift: %v", err)
	}
	check(at(16, 7, 45), &day, "2026-08-16")
	if out, err := svc.CheckOut(ctx, input(at(16, 16, 30))); err != nil || !out.EarlyLeave {
		t.Fatalf("checkout for regular shift: %+v, %v", out, err)
	}

	long := domain.Shift{Code: "LONG", Name: "Panjang", StartTime: "22:00", EndTime: "21:00", CrossesMidnight: true, Active: true}
	if err := shifts.CreateShift(ctx, &long); err != nil {
		t.Fatal(err)
	}
	assign(long.ID, "2026-08-17")
	assign(night.ID, "2026-08-18")
	if _, err := svc.CheckIn(ctx, input(at(17, 22, 0))); err != nil {
		t.Fatal(err)
	}
	check(at(18, 20, 59), &long, "2026-08-17")
	check(at(18, 21, 59), &long, "2026-08-17")
	check(at(18, 22, 0), &night, "2026-08-18")
	if out, err := svc.CheckOut(ctx, input(at(18, 21, 0))); err != nil || out.EarlyLeave {
		t.Fatalf("checkout during overlap: %+v, %v", out, err)
	}
	check(at(18, 21, 1), &night, "2026-08-18")
	if _, err := svc.CheckIn(ctx, input(at(18, 21, 1))); err != nil {
		t.Fatalf("check-in after overlap: %v", err)
	}
	check(at(19, 2, 0), &night, "2026-08-18")

	// The next shift's window opens on the previous date. With no shift
	// assigned on that previous date, only session resolution can find it.
	early := domain.Shift{Code: "EARLY", Name: "Dini hari", StartTime: "01:00", EndTime: "00:30", CrossesMidnight: true, Active: true}
	if err := shifts.CreateShift(ctx, &early); err != nil {
		t.Fatal(err)
	}
	assign(early.ID, "2026-08-21")
	check(at(20, 22, 59), nil, "")
	check(at(20, 23, 0), &early, "2026-08-21")
	if _, err := svc.CheckIn(ctx, input(at(20, 23, 0))); err != nil {
		t.Fatalf("check-in at window start on previous date: %v", err)
	}
	state, err := svc.Today(ctx, employee.ID, at(21, 0, 0), loc)
	if err != nil || !state.CheckedIn || state.CheckedOut {
		t.Fatalf("attendance for early shift: %+v, %v", state, err)
	}
	check(at(21, 0, 0), &early, "2026-08-21")

	records, err := svc.ListByDate(ctx, employee.ID, at(17, 12, 0), loc)
	if err != nil || len(records) != 2 || records[1].Type != domain.AttendanceCheckOut || records[1].EarlyLeave {
		t.Fatalf("history for overlapping shift: %+v, %v", records, err)
	}
	records, err = svc.ListByDate(ctx, employee.ID, at(18, 12, 0), loc)
	if err != nil || len(records) != 1 || records[0].Type != domain.AttendanceCheckIn {
		t.Fatalf("history for following overnight shift: %+v, %v", records, err)
	}
}

// erroringShiftProvider simulates a repo-level failure (e.g. connection
// reset), distinct from the normal "no assignment" case where the repo call
// succeeds with an empty/typed result.
type erroringShiftProvider struct {
	assignmentsErr error
	findErr        error
}

func (p erroringShiftProvider) AssignmentsForUser(context.Context, string, string, string) ([]domain.ShiftAssignment, error) {
	if p.assignmentsErr != nil {
		return nil, p.assignmentsErr
	}
	return []domain.ShiftAssignment{{ShiftID: "any"}}, nil
}

func (p erroringShiftProvider) FindShiftByID(context.Context, string) (*domain.Shift, error) {
	return nil, p.findErr
}

// A real shift-repo failure (AssignmentsForUser or FindShiftByID returning a
// non-ErrShiftNotFound error) must propagate out of ShiftToday, never be
// swallowed into a "no shift scheduled" 200.
func TestShiftToday_RepoErrorPropagates(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-today-err.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	dbErr := errors.New("db: connection reset")
	for _, tc := range []struct {
		name string
		prov erroringShiftProvider
	}{
		{"AssignmentsForUser fails", erroringShiftProvider{assignmentsErr: dbErr}},
		{"FindShiftByID fails", erroringShiftProvider{findErr: dbErr}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewAttendanceService(repo.NewAttendanceRepository(pool), nil, nil, 9, OfficeConfig{})
			svc.SetShiftProvider(tc.prov)

			shift, date, err := svc.ShiftToday(ctx, "u1", time.Date(2026, 8, 14, 9, 0, 0, 0, loc).UTC(), loc)
			if err == nil {
				t.Fatalf("got shift=%+v date=%q err=nil, want the repo error propagated", shift, date)
			}
			if !errors.Is(err, dbErr) {
				t.Fatalf("err=%v, want it to wrap %v", err, dbErr)
			}
		})
	}
}

// FindShiftByID returning domain.ErrShiftNotFound is a normal business
// outcome (stale assignment pointing at a deleted shift), not a repo
// failure: it must not propagate as an error.
func TestShiftToday_ShiftNotFoundIsNotAnError(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-today-notfound.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	svc := NewAttendanceService(repo.NewAttendanceRepository(pool), nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(erroringShiftProvider{findErr: domain.ErrShiftNotFound})

	shift, date, err := svc.ShiftToday(ctx, "u1", time.Date(2026, 8, 14, 9, 0, 0, 0, loc).UTC(), loc)
	if err != nil || shift != nil || date != "" {
		t.Fatalf("got shift=%+v date=%q err=%v, want nil shift/date, no error", shift, date, err)
	}
}

func TestShiftTodayAttendanceReadErrorPropagates(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-today-attendance-error.db"))
	if err != nil {
		t.Fatal(err)
	}
	attendance := repo.NewAttendanceRepository(pool)
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}

	svc := NewAttendanceService(attendance, nil, nil, 9, OfficeConfig{})
	shift, date, err := svc.ShiftToday(ctx, "u1", time.Now(), time.UTC)
	if err == nil || shift != nil || date != "" {
		t.Fatalf("ShiftToday = (%+v, %q, %v), want nil shift, empty date, and read error", shift, date, err)
	}
}
