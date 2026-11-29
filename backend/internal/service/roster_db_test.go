package service

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

func TestRosterBulkSQLite(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "roster.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users, shifts := repo.NewUserRepository(pool), repo.NewShiftRepository(pool)
	first := addUser(t, users, "first@test.dev", domain.RoleEmployee)
	second := addUser(t, users, "second@test.dev", domain.RoleEmployee)
	shift := &domain.Shift{Code: "DAY", Name: "Day", StartTime: "08:00", EndTime: "17:00", Active: true}
	if err := shifts.CreateShift(ctx, shift); err != nil {
		t.Fatal(err)
	}
	// The trigger only fails when the first insert is already visible to the second.
	if _, err := pool.ExecContext(ctx, `CREATE TRIGGER reject_second BEFORE INSERT ON shift_assignments
		WHEN (SELECT COUNT(*) FROM shift_assignments) = 1 BEGIN
			SELECT RAISE(ABORT, 'second insert rejected');
		END`); err != nil {
		t.Fatal(err)
	}

	svc := NewRosterService(shifts, users)
	input := RosterInput{ShiftID: shift.ID, UserIDs: []string{first.ID, second.ID}, StartDate: "2026-08-10", EndDate: "2026-08-10"}
	if _, err := svc.AssignRoster(ctx, input); err == nil || !strings.Contains(err.Error(), "second insert rejected") {
		t.Fatalf("expected the second insert to fail via trigger, got %v", err)
	}
	if rows, err := svc.ListRoster(ctx, "", "", "", ""); err != nil || len(rows) != 0 {
		t.Fatalf("failed batch left rows: %+v, err=%v", rows, err)
	}
	if _, err := pool.ExecContext(ctx, `DROP TRIGGER reject_second`); err != nil {
		t.Fatal(err)
	}
	if rows, err := svc.AssignRoster(ctx, input); err != nil || len(rows) != 2 {
		t.Fatalf("one-day batch: %+v, err=%v", rows, err)
	}
	for _, tc := range []struct {
		from, to string
		count    int
	}{
		{"2026-08-01", "2026-08-10", 2},
		{"2026-08-10", "2026-08-31", 2},
		{"2026-08-01", "2026-08-09", 0},
		{"2026-08-11", "2026-08-31", 0},
	} {
		rows, err := svc.ListRoster(ctx, shift.ID, "", tc.from, tc.to)
		if err != nil || len(rows) != tc.count {
			t.Errorf("range [%s,%s]: got %d, want %d, err=%v", tc.from, tc.to, len(rows), tc.count, err)
		}
	}

	input.UserIDs = []string{first.ID}
	input.StartDate, input.EndDate = "2026-08-20", "2026-08-25"
	if _, err := svc.AssignRoster(ctx, input); err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{input.StartDate, input.EndDate} {
		rows, err := svc.ListRoster(ctx, shift.ID, first.ID, day, day)
		if err != nil || len(rows) != 1 || rows[0].StartDate != input.StartDate || rows[0].EndDate != input.EndDate {
			t.Errorf("range crossing %s: got %+v, err=%v", day, rows, err)
		}
	}
}

func TestRosterUnassignKeepsOpenNightShiftSQLite(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "night.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users, shifts := repo.NewUserRepository(pool), repo.NewShiftRepository(pool)
	user := addUser(t, users, "night@test.dev", domain.RoleEmployee)
	shift := &domain.Shift{Code: "NIGHT", Name: "Night", StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true, Active: true}
	if err := shifts.CreateShift(ctx, shift); err != nil {
		t.Fatal(err)
	}
	roster := NewRosterService(shifts, users)
	assignments, err := roster.AssignRoster(ctx, RosterInput{ShiftID: shift.ID, UserIDs: []string{user.ID}, StartDate: "2026-08-14", EndDate: "2026-08-14"})
	if err != nil {
		t.Fatal(err)
	}
	attendance := NewAttendanceService(repo.NewAttendanceRepository(pool), nil, nil, 9, OfficeConfig{})
	attendance.SetShiftProvider(shifts)
	loc := time.FixedZone("WIB", 7*3600)
	// Exercise the inclusive opening boundary with the fractional timestamp
	// produced by the real attendance writer.
	checkIn := time.Date(2026, 8, 14, 20, 0, 0, 500_000_000, loc)
	checkOut := time.Date(2026, 8, 15, 6, 30, 0, 0, loc)
	if _, err := attendance.CheckIn(ctx, AttendanceInput{UserID: user.ID, Type: domain.AttendanceCheckIn, Now: checkIn, Location: loc}); err != nil {
		t.Fatal(err)
	}
	for _, now := range []time.Time{checkIn, checkOut.Add(-time.Minute)} {
		roster.now = func() time.Time { return now }
		if err := roster.DeleteRoster(ctx, assignments[0].ID); !pkgerrors.IsConflict(err) {
			t.Fatalf("unassign at %s while open: got %v, want conflict", now, err)
		}
	}
	if _, err := attendance.CheckOut(ctx, AttendanceInput{UserID: user.ID, Type: domain.AttendanceCheckOut, Now: checkOut, Location: loc}); err != nil {
		t.Fatalf("morning checkout after rejected unassign: %v", err)
	}

}

// Guard unassign harus menolak penghapusan yang lewat end+2h selama sesi malam masih
// terbuka (check-in belum berpasangan check-out). Regresi review PR #97 putaran 3.
func TestRosterUnassignBeyondWindowKeepsOpenSessionSQLite(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "night-beyond.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users, shifts := repo.NewUserRepository(pool), repo.NewShiftRepository(pool)
	user := addUser(t, users, "beyond@test.dev", domain.RoleEmployee)
	shift := &domain.Shift{Code: "NIGHT2", Name: "Night 2", StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true, Active: true}
	if err := shifts.CreateShift(ctx, shift); err != nil {
		t.Fatal(err)
	}
	roster := NewRosterService(shifts, users)
	assignments, err := roster.AssignRoster(ctx, RosterInput{ShiftID: shift.ID, UserIDs: []string{user.ID}, StartDate: "2026-08-20", EndDate: "2026-08-20"})
	if err != nil {
		t.Fatal(err)
	}
	attendance := NewAttendanceService(repo.NewAttendanceRepository(pool), nil, nil, 9, OfficeConfig{})
	attendance.SetShiftProvider(shifts)
	loc := time.FixedZone("WIB", 7*3600)

	checkIn := time.Date(2026, 8, 20, 22, 5, 0, 0, loc)
	if _, err := attendance.CheckIn(ctx, AttendanceInput{UserID: user.ID, Type: domain.AttendanceCheckIn, Now: checkIn, Location: loc}); err != nil {
		t.Fatal(err)
	}
	// 08:30 keesokan hari = lewat end (06:00) + buffer 2 jam, sesi STILL terbuka.
	beyond := time.Date(2026, 8, 21, 8, 30, 0, 0, loc)
	roster.now = func() time.Time { return beyond }
	if err := roster.DeleteRoster(ctx, assignments[0].ID); !pkgerrors.IsConflict(err) {
		t.Fatalf("unassign %s (lewat end+2h, sesi terbuka): got %v, want conflict", beyond, err)
	}
	// KEPUTUSAN OWNER 2026-11-29 (aturan sesi, "Klarifikasi batas jendela"): windowEnd KERAS.
	// Check-out di luar jendela DITOLAK sebagai pasangan; sesi tetap terbuka + butuh tindakan.
	late := time.Date(2026, 8, 21, 8, 35, 0, 0, loc)
	if _, err := attendance.CheckOut(ctx, AttendanceInput{UserID: user.ID, Type: domain.AttendanceCheckOut, Now: late, Location: loc}); err == nil {
		t.Fatalf("check-out %s di luar windowEnd (08:00) harus DITOLAK, tetapi diterima", late)
	}
	roster.now = func() time.Time { return late.Add(time.Minute) }
	if err := roster.DeleteRoster(ctx, assignments[0].ID); !pkgerrors.IsConflict(err) {
		t.Fatalf("unassign setelah check-out ditolak (sesi masih terbuka): got %v, want conflict", err)
	}
	// Check-out DI DALAM jendela menutup sesi -> unassign boleh.
	inside := time.Date(2026, 8, 21, 6, 10, 0, 0, loc)
	if _, err := attendance.CheckOut(ctx, AttendanceInput{UserID: user.ID, Type: domain.AttendanceCheckOut, Now: inside, Location: loc}); err != nil {
		t.Fatalf("check-out dalam jendela (06:10): %v", err)
	}
	roster.now = func() time.Time { return inside.Add(time.Minute) }
	if err := roster.DeleteRoster(ctx, assignments[0].ID); err != nil {
		t.Fatalf("unassign setelah sesi ditutup: %v", err)
	}
}

// Guard tidak boleh berlebihan: di dalam jendela tapi belum ada check-in, atau sesi
// sudah ditutup check-out, unassign HARUS diizinkan (review PR #97 putaran 5).
func TestRosterUnassignAllowedInsideWindowWithoutOpenSessionSQLite(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "night-allow.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users, shifts := repo.NewUserRepository(pool), repo.NewShiftRepository(pool)
	user := addUser(t, users, "allow@test.dev", domain.RoleEmployee)
	shift := &domain.Shift{Code: "NIGHT3", Name: "Night 3", StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true, Active: true}
	if err := shifts.CreateShift(ctx, shift); err != nil {
		t.Fatal(err)
	}
	roster := NewRosterService(shifts, users)
	loc := time.FixedZone("WIB", 7*3600)

	// (a) di tengah jendela, tanpa check-in sama sekali -> boleh dihapus
	first, err := roster.AssignRoster(ctx, RosterInput{ShiftID: shift.ID, UserIDs: []string{user.ID}, StartDate: "2026-09-01", EndDate: "2026-09-01"})
	if err != nil {
		t.Fatal(err)
	}
	roster.now = func() time.Time { return time.Date(2026, 9, 1, 23, 0, 0, 0, loc) }
	if err := roster.DeleteRoster(ctx, first[0].ID); err != nil {
		t.Fatalf("unassign dalam jendela tanpa check-in harus boleh: %v", err)
	}

	// (b) di dalam jendela, check-in lalu check-out -> setelah check-out boleh dihapus
	second, err := roster.AssignRoster(ctx, RosterInput{ShiftID: shift.ID, UserIDs: []string{user.ID}, StartDate: "2026-09-02", EndDate: "2026-09-02"})
	if err != nil {
		t.Fatal(err)
	}
	attendance := NewAttendanceService(repo.NewAttendanceRepository(pool), nil, nil, 9, OfficeConfig{})
	attendance.SetShiftProvider(shifts)
	if _, err := attendance.CheckIn(ctx, AttendanceInput{UserID: user.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 9, 2, 22, 5, 0, 0, loc), Location: loc}); err != nil {
		t.Fatal(err)
	}
	if _, err := attendance.CheckOut(ctx, AttendanceInput{UserID: user.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 9, 3, 6, 5, 0, 0, loc), Location: loc}); err != nil {
		t.Fatal(err)
	}
	roster.now = func() time.Time { return time.Date(2026, 9, 3, 6, 30, 0, 0, loc) }
	if err := roster.DeleteRoster(ctx, second[0].ID); err != nil {
		t.Fatalf("unassign setelah check-out di dalam jendela harus boleh: %v", err)
	}
}

func TestRosterOptionsListsOnlyActiveRecordsSQLite(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "options.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users, shifts := repo.NewUserRepository(pool), repo.NewShiftRepository(pool)
	active := addUser(t, users, "active@test.dev", domain.RoleEmployee)
	inactive := addUser(t, users, "inactive@test.dev", domain.RoleEmployee)
	if _, err := pool.ExecContext(ctx, `UPDATE users SET is_active = 0 WHERE id = ?`, inactive.ID); err != nil {
		t.Fatal(err)
	}

	day := &domain.Shift{Code: "DAY", Name: "Day", StartTime: "08:00", EndTime: "17:00", Active: true}
	archived := &domain.Shift{Code: "OLD", Name: "Archived", StartTime: "08:00", EndTime: "17:00"}
	for _, shift := range []*domain.Shift{day, archived} {
		if err := shifts.CreateShift(ctx, shift); err != nil {
			t.Fatal(err)
		}
	}
	options, err := NewRosterService(shifts, users).Options(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (domain.RosterUserOption{ID: active.ID, Name: active.Name}); len(options.Users) != 1 || options.Users[0] != want {
		t.Errorf("user options = %+v, want [%+v]", options.Users, want)
	}
	if want := (domain.RosterShiftOption{ID: day.ID, Code: day.Code, Name: day.Name}); len(options.Shifts) != 1 || options.Shifts[0] != want {
		t.Errorf("shift options = %+v, want [%+v]", options.Shifts, want)
	}
}
