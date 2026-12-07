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

// newWorkWindowEnv memakai DB hasil migrasi supaya seed 006/024 ikut teruji.
func newWorkWindowEnv(t *testing.T, cutoffHour int) (*AttendanceService, *SettingsService, *repo.SettingsRepository) {
	t.Helper()
	pool, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	sr := repo.NewSettingsRepository(pool)
	ss := NewSettingsService(sr)
	return NewAttendanceService(&fakeAttendanceRepo{}, nil, ss, cutoffHour, OfficeConfig{}), ss, sr
}

func assertStatus(t *testing.T, svc *AttendanceService, now time.Time, want domain.AttendanceStatus) {
	t.Helper()
	if got := svc.checkInStatus(context.Background(), "u1", now, wib); got != want {
		t.Fatalf("status %s = %q, want %q", now.Format("Mon 15:04:05"), got, want)
	}
}

func TestStatusForUsesWorkStartWithGrace(t *testing.T) {
	svc, ss, sr := newWorkWindowEnv(t, 9)
	friday := func(h, m, s int) time.Time { return time.Date(2026, 8, 14, h, m, s, 0, wib) }

	if raw, err := sr.All(context.Background()); err != nil || raw["late_grace_minutes"] != "10" {
		t.Fatalf("seed late_grace_minutes = %q, err %v", raw["late_grace_minutes"], err)
	}
	assertStatus(t, svc, friday(9, 5, 0), domain.StatusOnTime)
	assertStatus(t, svc, friday(9, 10, 0), domain.StatusOnTime)
	assertStatus(t, svc, friday(9, 10, 1), domain.StatusLate)

	// Perubahan di /pengaturan berlaku pada service yang sama (tanpa restart).
	start := "08:00"
	if _, err := ss.Update(context.Background(), SettingsUpdate{WorkStart: &start}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	assertStatus(t, svc, friday(8, 11, 0), domain.StatusLate)

	if err := sr.Set(context.Background(), "late_grace_minutes", "0"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	assertStatus(t, svc, friday(8, 0, 1), domain.StatusLate)
}

func TestStatusForWeekdayOutsideWorkdays(t *testing.T) {
	svc, ss, _ := newWorkWindowEnv(t, 9)
	saturday := time.Date(2026, 8, 15, 13, 0, 0, 0, wib)
	assertStatus(t, svc, saturday, domain.StatusOnTime)
	// Hari dinilai menurut zona lokal: instan ini masih Jumat di UTC.
	assertStatus(t, svc, time.Date(2026, 8, 14, 20, 0, 0, 0, time.UTC), domain.StatusOnTime)

	days := []string{"sat"}
	if _, err := ss.Update(context.Background(), SettingsUpdate{Workdays: &days}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	assertStatus(t, svc, saturday, domain.StatusLate)
}

func TestStatusForFallsBackWhenSettingsMissing(t *testing.T) {
	svc, _, sr := newWorkWindowEnv(t, 9)
	if err := sr.Set(context.Background(), "work_start", ""); err != nil {
		t.Fatalf("Set: %v", err)
	}
	// Perilaku lama: cutoff CUTOFF_HOUR, tanpa grace, tanpa pengecualian hari.
	for _, day := range []int{14, 15} {
		assertStatus(t, svc, time.Date(2026, 8, day, 9, 0, 0, 0, wib), domain.StatusOnTime)
		assertStatus(t, svc, time.Date(2026, 8, day, 9, 0, 1, 0, wib), domain.StatusLate)
	}
}

func TestCheckOutEarlyMarksEarlyLeave(t *testing.T) {
	svc, _, sr := newWorkWindowEnv(t, 9)
	ctx := context.Background()
	// checkOut menjalankan satu hari absen untuk user tersendiri, lalu membaca
	// ulang lewat Today supaya penanda turunan saat baca ikut teruji.
	checkOut := func(user string, at time.Time) bool {
		t.Helper()
		in := AttendanceInput{UserID: user, PhotoPath: "p.jpg", Location: wib,
			Now: time.Date(at.Year(), at.Month(), at.Day(), 9, 0, 0, 0, wib)}
		if _, err := svc.CheckIn(ctx, in); err != nil {
			t.Fatalf("CheckIn: %v", err)
		}
		in.Now = at
		co, err := svc.CheckOut(ctx, in)
		if err != nil {
			t.Fatalf("CheckOut: %v", err) // mark tidak pernah menolak
		}
		today, err := svc.Today(ctx, user, at, wib)
		if err != nil {
			t.Fatalf("Today: %v", err)
		}
		last := today.Records[len(today.Records)-1]
		if last.EarlyLeave != co.EarlyLeave {
			t.Fatalf("Today early_leave = %v, CheckOut = %v", last.EarlyLeave, co.EarlyLeave)
		}
		return co.EarlyLeave
	}
	friday := func(h, m int) time.Time { return time.Date(2026, 8, 14, h, m, 0, 0, wib) }

	if !checkOut("u-early", friday(16, 59)) {
		t.Fatal("default mark: 16:59 harus early_leave")
	}
	if checkOut("u-end", friday(17, 0)) || checkOut("u-after", friday(17, 5)) {
		t.Fatal("pada/sesudah work_end tidak boleh early_leave")
	}
	if checkOut("u-weekend", time.Date(2026, 8, 15, 12, 0, 0, 0, wib)) {
		t.Fatal("hari non-kerja tidak ditandai")
	}
	if err := sr.Set(ctx, "attendance_window_mode", AttendanceWindowOff); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if checkOut("u-off", friday(12, 0)) {
		t.Fatal("mode off tidak menandai early_leave")
	}
}

func TestCheckInOutsideWindowBlockMode(t *testing.T) {
	svc, _, sr := newWorkWindowEnv(t, 9)
	ctx := context.Background()
	if err := sr.Set(ctx, "attendance_window_mode", AttendanceWindowBlock); err != nil {
		t.Fatalf("Set: %v", err)
	}
	friday := func(h, m int) time.Time { return time.Date(2026, 8, 14, h, m, 0, 0, wib) }

	checkIn := func(user string, at time.Time) error {
		t.Helper()
		_, err := svc.CheckIn(ctx, AttendanceInput{UserID: user, PhotoPath: "p.jpg", Location: wib, Now: at})
		return err
	}

	if err := checkIn("u-early", friday(7, 0)); !errors.Is(err, ErrOutsideAttendanceWindow) {
		t.Fatalf("07:00 harus ditolak ErrOutsideAttendanceWindow, got %v", err)
	}
	if err := checkIn("u-late", friday(20, 0)); !errors.Is(err, ErrOutsideAttendanceWindow) {
		t.Fatalf("20:00 harus ditolak ErrOutsideAttendanceWindow, got %v", err)
	}
	if err := checkIn("u-weekend", time.Date(2026, 8, 15, 7, 0, 0, 0, wib)); err != nil {
		t.Fatalf("hari non-kerja tidak boleh ditolak oleh block, got %v", err)
	}
}

func TestCheckInWithinGrace(t *testing.T) {
	svc, _, sr := newWorkWindowEnv(t, 9)
	ctx := context.Background()
	if err := sr.Set(ctx, "attendance_window_mode", AttendanceWindowBlock); err != nil {
		t.Fatalf("Set: %v", err)
	}
	friday := func(h, m int) time.Time { return time.Date(2026, 8, 14, h, m, 0, 0, wib) }

	checkIn := func(user string, at time.Time) error {
		t.Helper()
		_, err := svc.CheckIn(ctx, AttendanceInput{UserID: user, PhotoPath: "p.jpg", Location: wib, Now: at})
		return err
	}

	// work_start 09:00, grace 10 menit → jendela mulai 08:50.
	if err := checkIn("u-grace-edge", friday(8, 50)); err != nil {
		t.Fatalf("08:50 (work_start-grace) harus diizinkan, got %v", err)
	}
	if err := checkIn("u-within", friday(9, 7)); err != nil {
		t.Fatalf("09:07 harus diizinkan, got %v", err)
	}
	if err := checkIn("u-end-edge", friday(17, 0)); err != nil {
		t.Fatalf("17:00 (work_end) harus diizinkan, got %v", err)
	}

	co, err := svc.CheckOut(ctx, AttendanceInput{UserID: "u-within", PhotoPath: "p.jpg", Location: wib, Now: friday(17, 5)})
	if err != nil {
		t.Fatalf("check-out tidak pernah ditolak oleh block, got %v", err)
	}
	if co.EarlyLeave {
		t.Fatal("check-out 17:05 (setelah work_end) tidak boleh early_leave")
	}
}
