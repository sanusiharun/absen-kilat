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

// Regresi yang dijaga berkas ini: kolom attendances.status dibatasi
// CHECK (status IN ('on_time','late')) oleh migrasi 001. Kalau check-out menulis
// status 'early_leave', INSERT ditolak SQLite di DB nyata — sementara tes dengan
// fake repo tetap hijau. Tes di bawah memakai DB hasil migrasi sungguhan.
func TestShiftCheckOutPersistsAgainstRealSchema(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-status.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)

	u := addUser(t, userRepo, "shift-db@test.dev", domain.RoleEmployee)

	sh := &domain.Shift{Code: "PAGI", Name: "Shift Pagi", StartTime: "08:00", EndTime: "17:00",
		GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u.ID, StartDate: "2026-08-01", EndDate: "2026-08-31",
	}); err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}

	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{}) // CUTOFF_HOUR legacy 09:00
	svc.SetShiftProvider(shiftRepo)

	// Check-in 08:30 → masih dalam grace 15 menit (08:15)? tidak: 08:30 > 08:15 → late.
	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 8, 30, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn: %v", err)
	}

	// Check-out 16:30 → lebih awal dari end 17:00. Dulu ini menulis status
	// 'early_leave' dan GAGAL di DB nyata; sekarang harus tersimpan.
	co, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 14, 16, 30, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut harus tersimpan di skema nyata, dapat error: %v", err)
	}
	if co.Status != domain.StatusOnTime {
		t.Fatalf("status tersimpan = %q, want on_time (CHECK migrasi 001)", co.Status)
	}
	if !co.EarlyLeave {
		t.Fatal("flag EarlyLeave harus true untuk check-out 16:30 (shift berakhir 17:00)")
	}

	// Nilai tersimpan di DB: status hanya on_time/late, tidak pernah early_leave.
	var stored string
	if err := pool.QueryRowContext(ctx,
		`SELECT status FROM attendances WHERE user_id = ? AND type = 'check_out'`, u.ID).Scan(&stored); err != nil {
		t.Fatalf("baca status tersimpan: %v", err)
	}
	if stored != "on_time" {
		t.Fatalf("status di DB = %q, want on_time", stored)
	}

	// Jalur baca harus menurunkan early-leave kembali.
	list, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 14, 12, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate: %v", err)
	}
	var sawCheckOut bool
	for _, a := range list {
		if a.Type != domain.AttendanceCheckOut {
			continue
		}
		sawCheckOut = true
		if !a.EarlyLeave {
			t.Fatal("ListByDate harus menandai EarlyLeave pada record check_out 16:30")
		}
	}
	if !sawCheckOut {
		t.Fatal("record check_out tidak ditemukan saat baca ulang")
	}
}

// TestShiftCrossMidnightPersistsAgainstRealSchema adalah invarian S4 #64
// (resolusi tanggal shift lintas tengah malam) terhadap DB nyata: ListByUserDate
// memakai rentang waktu UTC yang dihitung dari zona lokal, jadi perlu diuji
// terhadap SQLite sungguhan — bukan hanya fakeAttendanceRepo di memori — agar
// konversi zona waktu/boundary tidak meleset diam-diam.
func TestShiftCrossMidnightPersistsAgainstRealSchema(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-midnight.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)

	u := addUser(t, userRepo, "shift-midnight@test.dev", domain.RoleEmployee)

	sh := &domain.Shift{Code: "MALAM", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u.ID, StartDate: "2026-08-01", EndDate: "2026-08-31",
	}); err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}

	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)

	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 23, 50, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn 23:50: %v", err)
	}

	// Check-out 07:10 keesokan harinya harus dipasangkan dengan check-in
	// kemarin terhadap skema/kueri SQL sungguhan, bukan ditolak sebagai
	// "check-out tanpa check-in".
	co, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 7, 10, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 07:10 harus berhasil terhadap DB nyata: %v", err)
	}
	if co.EarlyLeave {
		t.Fatal("check-out 07:10 (setelah end 06:00) tidak boleh early_leave")
	}

	var n int
	if err := pool.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM attendances WHERE user_id = ?`, u.ID).Scan(&n); err != nil {
		t.Fatalf("hitung baris: %v", err)
	}
	if n != 2 {
		t.Fatalf("baris attendances = %d, want 2", n)
	}

	// Riwayat tetap menyimpan pasangan pada tanggal mulai sesi.
	records, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 14, 12, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate: %v", err)
	}
	if len(records) != 2 || records[1].ID != co.ID {
		t.Fatalf("history = %+v, want check-in and matched check-out", records)
	}

	// Home beralih ke tanggal kalender setelah check-out sesi malam tersimpan.
	st, err := svc.Today(ctx, u.ID, time.Date(2026, 8, 15, 7, 11, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if st.CheckedIn || st.CheckedOut {
		t.Fatalf("Today after checkout = %+v, want next day's attendance state", st)
	}
}

// TestShiftCrossMidnightWindowEndHardBoundary mengunci keputusan owner
// 2026-11-29 (docs/reengineering/features/shift-crossing-session-rule.md,
// "Klarifikasi batas jendela") terhadap DB nyata, memakai nilai baku dari
// keputusan: shift 22:00-06:00, check-in 22:05.
//   - check-out 06:10 (dalam jendela, windowEnd=08:00) -> pasangan utuh pada
//     tanggal anchor, sesi tertutup.
//   - check-out 08:30 (DI LUAR jendela) -> DITOLAK sebagai pasangan; sesi
//     tetap TERBUKA (hanya baris check-in yang tersimpan, tidak ada
//     checkout yang menutupnya) dan pembacaan tanggal setelahnya tidak
//     menampilkan baris sesi malam.
func TestShiftCrossMidnightWindowEndHardBoundary(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-window-boundary.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)

	sh := &domain.Shift{Code: "MALAM", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}

	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)

	assign := func(userID string) {
		t.Helper()
		if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
			ShiftID: sh.ID, UserID: userID, StartDate: "2026-08-01", EndDate: "2026-08-31",
		}); err != nil {
			t.Fatalf("CreateAssignment: %v", err)
		}
	}

	// Skenario (a): check-out 06:10 dalam jendela -> pasangan utuh, tertutup.
	uPaired := addUser(t, userRepo, "window-paired@test.dev", domain.RoleEmployee)
	assign(uPaired.ID)
	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: uPaired.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 5, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn 22:05: %v", err)
	}
	co, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: uPaired.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 6, 10, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 06:10 harus berhasil dipasangkan dengan check-in 22:05: %v", err)
	}
	if co.EarlyLeave {
		t.Fatal("check-out 06:10 (setelah end 06:00) tidak boleh early_leave")
	}
	records, err := svc.ListByDate(ctx, uPaired.ID, time.Date(2026, 8, 14, 12, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate (paired): %v", err)
	}
	if len(records) != 2 || records[0].Type != domain.AttendanceCheckIn || records[1].Type != domain.AttendanceCheckOut {
		t.Fatalf("history (paired) = %+v, want check-in dan check-out berpasangan pada tanggal anchor", records)
	}
	var n int
	if err := pool.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM attendances WHERE user_id = ?`, uPaired.ID).Scan(&n); err != nil {
		t.Fatalf("hitung baris (paired): %v", err)
	}
	if n != 2 {
		t.Fatalf("baris attendances (paired) = %d, want 2", n)
	}

	// Skenario (b): check-out 08:30 di luar jendela (windowEnd=08:00) -> DITOLAK.
	uRejected := addUser(t, userRepo, "window-rejected@test.dev", domain.RoleEmployee)
	assign(uRejected.ID)
	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: uRejected.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 5, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn 22:05: %v", err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: uRejected.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 8, 30, 0, 0, loc), Location: loc,
	}); !errors.Is(err, ErrCheckOutBeforeCheckIn) {
		t.Fatalf("CheckOut 08:30 (luar jendela) = %v, want ErrCheckOutBeforeCheckIn", err)
	}

	// Sesi tetap TERBUKA: hanya baris check-in yang tersimpan, tidak ada
	// checkout yang menutupnya (tidak "dipasangkan karena sesi masih terbuka").
	if err := pool.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM attendances WHERE user_id = ?`, uRejected.ID).Scan(&n); err != nil {
		t.Fatalf("hitung baris (rejected): %v", err)
	}
	if n != 1 {
		t.Fatalf("baris attendances (rejected) = %d, want 1 (hanya check-in, checkout ditolak)", n)
	}
	records, err = svc.ListByDate(ctx, uRejected.ID, time.Date(2026, 8, 14, 12, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate (rejected): %v", err)
	}
	if len(records) != 1 || records[0].Type != domain.AttendanceCheckIn {
		t.Fatalf("history (rejected) = %+v, want hanya check-in (sesi masih terbuka, belum dipasangkan)", records)
	}

	// Pembacaan tanggal setelahnya (16 Agustus) tidak menampilkan baris sesi
	// malam yang masih terbuka — tidak diserap diam-diam ke hari berikutnya.
	records, err = svc.ListByDate(ctx, uRejected.ID, time.Date(2026, 8, 16, 12, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate (hari setelahnya): %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("history (hari setelahnya) = %+v, want kosong (sesi malam tidak diserap ke hari lain)", records)
	}
}

func TestCalendarCheckOutDuringNextShiftWindowSQLite(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "next-shift-window.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	user := addUser(t, repo.NewUserRepository(pool), "next-shift@test.dev", domain.RoleEmployee)
	shifts := repo.NewShiftRepository(pool)
	shift := &domain.Shift{Code: "EARLY", Name: "Early overnight", StartTime: "01:00", EndTime: "00:30", CrossesMidnight: true, Active: true}
	if err := shifts.CreateShift(ctx, shift); err != nil {
		t.Fatal(err)
	}
	if err := shifts.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: shift.ID, UserID: user.ID, StartDate: "2026-08-15", EndDate: "2026-08-15",
	}); err != nil {
		t.Fatal(err)
	}

	svc := NewAttendanceService(repo.NewAttendanceRepository(pool), nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shifts)
	checkIn := time.Date(2026, 8, 14, 8, 0, 0, 0, loc)
	checkOut := time.Date(2026, 8, 14, 23, 15, 0, 0, loc)
	if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: user.ID, Now: checkIn, Location: loc}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: user.ID, Now: checkOut, Location: loc}); err != nil {
		t.Fatalf("calendar check-out in the next shift's window: %v", err)
	}
	for _, tc := range []struct {
		date time.Time
		want int
	}{
		{checkIn, 2},
		{checkIn.AddDate(0, 0, 1), 0},
	} {
		rows, err := svc.ListByDate(ctx, user.ID, tc.date, loc)
		if err != nil || len(rows) != tc.want {
			t.Fatalf("history on %s: got %d rows, err=%v, want %d rows", tc.date.Format(time.DateOnly), len(rows), err, tc.want)
		}
	}
}
