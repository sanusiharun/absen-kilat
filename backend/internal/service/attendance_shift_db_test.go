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

	// review S4 #64 temuan #2: atribusi riwayat harus ke tanggal MULAI
	// shift (14 Agustus) — keduanya (check-in + check-out) muncul di sana,
	// dengan id dan jenis yang tepat — dan TIDAK muncul lagi saat melihat
	// tanggal 15 Agustus sendiri (hanya tanggal kalender tempat check-out
	// paginya jatuh, bukan atribusinya).
	list14, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 14, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 14 Agustus: %v", err)
	}
	if len(list14) != 2 {
		t.Fatalf("ListByDate 14 Agustus = %d baris, want 2 (check-in + check-out)", len(list14))
	}
	if list14[0].Type != domain.AttendanceCheckIn {
		t.Fatalf("baris pertama 14 Agustus = %+v, want check_in", list14[0])
	}
	if list14[1].Type != domain.AttendanceCheckOut || list14[1].ID != co.ID {
		t.Fatalf("baris kedua 14 Agustus = %+v, want check_out id=%q", list14[1], co.ID)
	}

	list15, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 15, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 15 Agustus: %v", err)
	}
	if len(list15) != 0 {
		t.Fatalf("ListByDate 15 Agustus = %d baris, want 0 (sesi sudah diatribusikan ke 14 Agustus)", len(list15))
	}

	// review S4 #64 temuan #1/#4: pegawai punya shift malam LAGI pada 15
	// Agustus (penugasan sebulan penuh). Setelah sesi 14→15 ditutup, sesi
	// baru 15→16 harus bisa diselesaikan tanpa tertukar dengan sisa sesi
	// sebelumnya (ErrAlreadyCheckedIn/ErrAlreadyCheckedOut palsu) pada DB
	// nyata yang sama.
	ciNext, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 15, 22, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 15 Agustus 22:00 (sesi berikutnya) harus berhasil: %v", err)
	}

	st, err := svc.Today(ctx, u.ID, time.Date(2026, 8, 15, 22, 1, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if !st.CheckedIn || st.CheckedOut {
		t.Fatalf("Today 15 Agustus 22:01 = %+v, want CheckedIn=true CheckedOut=false (sesi baru, bukan sisa sesi lama)", st)
	}

	coNext, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 16, 7, 10, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 16 Agustus 07:10 (sesi berikutnya) harus berhasil: %v", err)
	}

	list15Again, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 15, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 15 Agustus (setelah sesi kedua): %v", err)
	}
	if len(list15Again) != 2 {
		t.Fatalf("ListByDate 15 Agustus = %d baris, want 2 (check-in + check-out sesi kedua)", len(list15Again))
	}
	if list15Again[0].ID != ciNext.ID || list15Again[1].ID != coNext.ID {
		t.Fatalf("ListByDate 15 Agustus ids = [%q %q], want [%q %q]",
			list15Again[0].ID, list15Again[1].ID, ciNext.ID, coNext.ID)
	}
}

// TestShiftLongCrossMidnightBackToBackPairsAtEndTime adalah regresi review S4
// #64 (fix round) temuan #1: shift lintas tengah malam yang sangat panjang
// (22:00-21:00, hampir 24 jam) dua hari berturut-turut — check-out TEPAT di
// jam selesai sesi pertama (21:00) jatuh di dalam jendela awal sesi KEDUA
// (start 22:00 - earlyCheckInWindow 2 jam = 20:00), sehingga tanpa prioritas
// §5 ("sesi dengan check-in belum berpasangan check-out menang") check-out
// itu bisa salah dicocokkan ke sesi kedua yang belum punya check-in — gagal
// sebagai "check-out tanpa check-in". Diuji terhadap DB nyata karena
// pencocokan lintas-tanggal bergantung pada kueri rentang waktu SQL.
func TestShiftLongCrossMidnightBackToBackPairsAtEndTime(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-long-crossing.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)

	u := addUser(t, userRepo, "shift-long-crossing@test.dev", domain.RoleEmployee)

	sh := &domain.Shift{Code: "PANJANG", Name: "Shift Panjang", StartTime: "22:00", EndTime: "21:00",
		CrossesMidnight: true, GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u.ID, StartDate: "2026-08-14", EndDate: "2026-08-17",
	}); err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}

	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)

	ci1, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 14/8 22:00 (sesi 1): %v", err)
	}

	// Check-out TEPAT 21:00 15 Agustus = jam selesai sesi 1, DAN di dalam
	// jendela awal sesi 2 (20:00-22:00). Harus dipasangkan ke sesi 1.
	co1, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 21, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 15/8 21:00 harus dipasangkan ke sesi 1: %v", err)
	}
	if co1.EarlyLeave {
		t.Fatal("check-out tepat jam selesai (21:00) tidak boleh early_leave")
	}

	list14, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 14, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 14 Agustus: %v", err)
	}
	if len(list14) != 2 || list14[0].ID != ci1.ID || list14[1].ID != co1.ID {
		t.Fatalf("ListByDate 14 Agustus = %+v, want [check_in=%q check_out=%q]", list14, ci1.ID, co1.ID)
	}

	// Sesi 2 (15/8 22:00 - 16/8 21:00) harus bisa dimulai bersih, tidak
	// tertukar dengan sisa sesi 1 yang baru ditutup.
	ci2, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 15, 22, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 15/8 22:00 (sesi 2) harus berhasil: %v", err)
	}
	st, err := svc.Today(ctx, u.ID, time.Date(2026, 8, 15, 22, 1, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if !st.CheckedIn || st.CheckedOut {
		t.Fatalf("Today 15/8 22:01 = %+v, want CheckedIn=true CheckedOut=false (sesi 2 baru)", st)
	}

	co2, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 16, 21, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 16/8 21:00 (sesi 2) harus dipasangkan ke sesi 2: %v", err)
	}
	if co2.EarlyLeave {
		t.Fatal("check-out sesi 2 tepat jam selesai tidak boleh early_leave")
	}

	list15, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 15, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 15 Agustus: %v", err)
	}
	if len(list15) != 2 || list15[0].ID != ci2.ID || list15[1].ID != co2.ID {
		t.Fatalf("ListByDate 15 Agustus = %+v, want [check_in=%q check_out=%q] (sesi 2, bukan sisa sesi 1)", list15, ci2.ID, co2.ID)
	}
}

// TestShiftCrossMidnightTransitionsToRegularShift adalah regresi review S4
// #64 (fix round) temuan #2: setelah sesi malam ditutup, pegawai masuk shift
// BIASA pukul 09:00 hari berikutnya. Check-in itu harus berhasil (bukan
// diserap sisa jendela sesi malam) dan riwayat (ListByDate) hari berikutnya
// harus menampilkan baris shift biasa itu sendiri, bukan kosong karena
// terbuang ke sesi malam semalam.
func TestShiftCrossMidnightTransitionsToRegularShift(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-to-regular.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)

	u := addUser(t, userRepo, "shift-to-regular@test.dev", domain.RoleEmployee)

	night := &domain.Shift{Code: "MALAM-T", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, night); err != nil {
		t.Fatalf("CreateShift malam: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: night.ID, UserID: u.ID, StartDate: "2026-08-14", EndDate: "2026-08-14",
	}); err != nil {
		t.Fatalf("CreateAssignment malam: %v", err)
	}

	day := &domain.Shift{Code: "PAGI-T", Name: "Shift Pagi", StartTime: "09:00", EndTime: "17:00",
		GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, day); err != nil {
		t.Fatalf("CreateShift pagi: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: day.ID, UserID: u.ID, StartDate: "2026-08-15", EndDate: "2026-08-15",
	}); err != nil {
		t.Fatalf("CreateAssignment pagi: %v", err)
	}

	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)

	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 0, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn malam: %v", err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 6, 10, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckOut malam 06:10: %v", err)
	}

	ciDay, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 15, 9, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn shift biasa 09:00 harus berhasil, bukan diserap sesi malam semalam: %v", err)
	}
	if ciDay.Status != domain.StatusOnTime {
		t.Fatalf("check-in 09:00 status = %q, want on_time (rumus shift biasa, bukan sesi malam)", ciDay.Status)
	}

	coDay, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 17, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut shift biasa 17:00: %v", err)
	}
	if coDay.EarlyLeave {
		t.Fatal("check-out 17:00 (tepat end_time shift biasa) tidak boleh early_leave")
	}

	list15, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 15, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 15 Agustus: %v", err)
	}
	if len(list15) != 2 || list15[0].ID != ciDay.ID || list15[1].ID != coDay.ID {
		t.Fatalf("ListByDate 15 Agustus = %+v, want [check_in=%q check_out=%q] (shift biasa, bukan sisa sesi malam)", list15, ciDay.ID, coDay.ID)
	}

	list14, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 14, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 14 Agustus: %v", err)
	}
	if len(list14) != 2 {
		t.Fatalf("ListByDate 14 Agustus = %d baris, want 2 (sesi malam)", len(list14))
	}
}

// TestShiftCrossMidnightTransitionsToNoShiftDay adalah regresi review S4 #64
// (fix round) temuan #2 untuk varian kedua: hari berikutnya TANPA penugasan
// shift sama sekali. Jalur lama (CUTOFF_HOUR) harus tetap berjalan — check-in/
// check-out hari itu tidak boleh diserap sisa sesi malam semalam.
func TestShiftCrossMidnightTransitionsToNoShiftDay(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-to-no-shift.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)

	u := addUser(t, userRepo, "shift-to-none@test.dev", domain.RoleEmployee)

	night := &domain.Shift{Code: "MALAM-N", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, night); err != nil {
		t.Fatalf("CreateShift malam: %v", err)
	}
	// Hanya ditugaskan 14 Agustus — 15 Agustus sengaja TANPA penugasan apa pun.
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: night.ID, UserID: u.ID, StartDate: "2026-08-14", EndDate: "2026-08-14",
	}); err != nil {
		t.Fatalf("CreateAssignment malam: %v", err)
	}

	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{}) // CUTOFF_HOUR legacy 09:00
	svc.SetShiftProvider(shiftRepo)

	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 0, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn malam: %v", err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 6, 5, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckOut malam 06:05: %v", err)
	}

	// 15 Agustus tanpa shift: check-in 09:30 → fallback CUTOFF_HOUR 09:00 →
	// late, dan HARUS berhasil (bukan diserap sesi malam semalam yang sudah
	// ditutup atau ditolak sebagai duplikat).
	ciNone, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 15, 9, 30, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 09:30 tanpa shift harus berhasil: %v", err)
	}
	if ciNone.Status != domain.StatusLate {
		t.Fatalf("check-in 09:30 tanpa shift status = %q, want late (fallback cutoff 09:00)", ciNone.Status)
	}

	coNone, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 17, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut tanpa shift: %v", err)
	}
	if coNone.EarlyLeave {
		t.Fatal("check-out tanpa penugasan shift tidak boleh early_leave")
	}

	list15, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 15, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 15 Agustus: %v", err)
	}
	if len(list15) != 2 || list15[0].ID != ciNone.ID || list15[1].ID != coNone.ID {
		t.Fatalf("ListByDate 15 Agustus = %+v, want [check_in=%q check_out=%q] (hari tanpa shift)", list15, ciNone.ID, coNone.ID)
	}

	list14, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 14, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 14 Agustus: %v", err)
	}
	if len(list14) != 2 {
		t.Fatalf("ListByDate 14 Agustus = %d baris, want 2 (sesi malam)", len(list14))
	}
}

// TestShiftCrossMidnightTodayAndHistoryConsistentAfterCheckOut adalah
// regresi review S4 #64 (fix round) temuan #3: begitu check-out pagi
// tersimpan, Today() yang dipanggil TEPAT setelahnya tidak boleh kehilangan
// status sesi yang baru selesai (CheckedOut harus tetap true, bukan jatuh ke
// false karena sesi dianggap "sudah tidak relevan"). Riwayat (ListByDate)
// juga harus tetap menampilkan EarlyLeave yang benar meski dibaca SETELAH
// sesi berikutnya (malam kedua) sudah dimulai.
func TestShiftCrossMidnightTodayAndHistoryConsistentAfterCheckOut(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-today-history.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)

	u := addUser(t, userRepo, "shift-today-history@test.dev", domain.RoleEmployee)

	sh := &domain.Shift{Code: "MALAM-H", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	// Dua hari berturut-turut, supaya sesi kedua bisa dimulai setelah sesi
	// pertama ditutup (bagian dari skenario: riwayat dibaca SETELAH itu).
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u.ID, StartDate: "2026-08-14", EndDate: "2026-08-15",
	}); err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}

	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)

	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 0, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn: %v", err)
	}

	// 05:40, sebelum ambang early-leave (end 06:00 - grace 15m = 05:45).
	co, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 5, 40, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 05:40: %v", err)
	}
	if !co.EarlyLeave {
		t.Fatal("check-out 05:40 harus early_leave saat disimpan")
	}

	// Today() DIPANGGIL TEPAT SETELAH check-out (1 menit kemudian, hari
	// kalender yang sama) — sesi yang baru selesai harus TETAP terlihat.
	stRightAfter, err := svc.Today(ctx, u.ID, time.Date(2026, 8, 15, 5, 41, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today tepat setelah check-out: %v", err)
	}
	if !stRightAfter.CheckedIn || !stRightAfter.CheckedOut {
		t.Fatalf("Today 05:41 = %+v, want CheckedIn=true CheckedOut=true (sesi baru selesai, bukan hilang)", stRightAfter)
	}
	var sawEarlyLeave bool
	for _, a := range stRightAfter.Records {
		if a.Type == domain.AttendanceCheckOut {
			sawEarlyLeave = a.EarlyLeave
		}
	}
	if !sawEarlyLeave {
		t.Fatal("Today 05:41 harus menandai EarlyLeave=true pada check-out yang baru tersimpan")
	}

	// Mulai sesi malam KEDUA (15/8 22:00) — riwayat sesi pertama dibaca
	// SETELAH ini, saat sesi pertama sudah "lama" selesai dan sesi lain aktif.
	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 15, 22, 0, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn sesi kedua: %v", err)
	}

	list14, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 8, 14, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 14 Agustus (setelah sesi kedua dimulai): %v", err)
	}
	if len(list14) != 2 {
		t.Fatalf("ListByDate 14 Agustus = %d baris, want 2", len(list14))
	}
	if list14[1].Type != domain.AttendanceCheckOut || list14[1].ID != co.ID {
		t.Fatalf("ListByDate 14 Agustus baris kedua = %+v, want check_out id=%q", list14[1], co.ID)
	}
	if !list14[1].EarlyLeave {
		t.Fatal("ListByDate 14 Agustus harus tetap menandai EarlyLeave=true meski sesi kedua sudah dimulai")
	}

	// Today() untuk sesi KEDUA harus menunjukkan sesi baru, bukan sisa sesi
	// pertama (sanity tambahan, bukan ulangan: dibaca setelah history juga).
	stSecond, err := svc.Today(ctx, u.ID, time.Date(2026, 8, 15, 22, 1, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today sesi kedua: %v", err)
	}
	if !stSecond.CheckedIn || stSecond.CheckedOut {
		t.Fatalf("Today 15/8 22:01 = %+v, want CheckedIn=true CheckedOut=false (sesi kedua, bukan sesi pertama)", stSecond)
	}
}

// TestShiftCrossMidnightWindowEndHardBoundaryAgainstRealSchema adalah tes
// wajib keputusan owner 2026-11-29 (batas keras windowEnd) terhadap DB nyata
// — bukan fake repo — karena pencocokan sesi bergantung pada kueri rentang
// waktu SQL (ListByUserDate) yang sama dipakai TestShiftCrossMidnightPersists
// AgainstRealSchema. Tiga skenario baku dari keputusan owner:
//
//  1. Check-in 22:05, check-out 06:10 (DALAM jendela, windowEnd 08:00) →
//     pasangan utuh pada tanggal anchor, sesi tertutup.
//  2. Check-out 08:30 (DI LUAR jendela) pada sesi malam LAIN → ditolak
//     sebagai pasangan; sesi tetap TERBUKA (hanya baris check-in tersimpan),
//     bukan ditutup diam-diam dan bukan menyerap baris tanggal berikutnya.
//  3. Pembacaan tanggal setelah anchor (15 Agustus untuk sesi 1, 17 Agustus
//     untuk sesi 2) tidak menampilkan baris sesi malam itu.
func TestShiftCrossMidnightWindowEndHardBoundaryAgainstRealSchema(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "shift-window-end-boundary.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)

	sh := &domain.Shift{Code: "MALAM-W", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, GraceMinutes: 15, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}

	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)

	// --- Skenario 1: check-out 06:10, DALAM jendela (windowEnd 08:00). ---
	u1 := addUser(t, userRepo, "shift-window-pair@test.dev", domain.RoleEmployee)
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u1.ID, StartDate: "2026-08-14", EndDate: "2026-08-14",
	}); err != nil {
		t.Fatalf("CreateAssignment u1: %v", err)
	}
	ci1, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u1.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 5, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 22:05 (u1): %v", err)
	}
	co1, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: u1.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 6, 10, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 06:10 (dalam jendela) harus dipasangkan ke sesi anchor: %v", err)
	}

	list14u1, err := svc.ListByDate(ctx, u1.ID, time.Date(2026, 8, 14, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 14 Agustus (u1): %v", err)
	}
	if len(list14u1) != 2 || list14u1[0].ID != ci1.ID || list14u1[1].ID != co1.ID {
		t.Fatalf("ListByDate 14 Agustus (u1) = %+v, want [check_in=%q check_out=%q] (pasangan utuh di tanggal anchor)",
			list14u1, ci1.ID, co1.ID)
	}

	list15u1, err := svc.ListByDate(ctx, u1.ID, time.Date(2026, 8, 15, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 15 Agustus (u1): %v", err)
	}
	if len(list15u1) != 0 {
		t.Fatalf("ListByDate 15 Agustus (u1) = %d baris, want 0 (tidak menampilkan baris sesi malam)", len(list15u1))
	}

	// --- Skenario 2: check-out 08:30, DI LUAR jendela (windowEnd 08:00). ---
	u2 := addUser(t, userRepo, "shift-window-reject@test.dev", domain.RoleEmployee)
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u2.ID, StartDate: "2026-08-16", EndDate: "2026-08-16",
	}); err != nil {
		t.Fatalf("CreateAssignment u2: %v", err)
	}
	ci2, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: u2.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 16, 22, 5, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 22:05 (u2): %v", err)
	}

	_, err = svc.CheckOut(ctx, AttendanceInput{
		UserID: u2.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 17, 8, 30, 0, 0, loc), Location: loc,
	})
	if err != ErrCheckOutBeforeCheckIn {
		t.Fatalf("CheckOut 08:30 (di luar windowEnd) = %v, want ErrCheckOutBeforeCheckIn — check-out di luar jendela TIDAK boleh dipasangkan", err)
	}

	// Sesi tetap TERBUKA terhadap DB nyata: hanya baris check-in tersimpan,
	// tidak ada check-out apa pun — tidak ditutup diam-diam.
	var n2 int
	if err := pool.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM attendances WHERE user_id = ?`, u2.ID).Scan(&n2); err != nil {
		t.Fatalf("hitung baris (u2): %v", err)
	}
	if n2 != 1 {
		t.Fatalf("baris attendances (u2) = %d, want 1 (hanya check-in, check-out ditolak)", n2)
	}

	list16u2, err := svc.ListByDate(ctx, u2.ID, time.Date(2026, 8, 16, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 16 Agustus (u2): %v", err)
	}
	if len(list16u2) != 1 || list16u2[0].ID != ci2.ID || list16u2[0].Type != domain.AttendanceCheckIn {
		t.Fatalf("ListByDate 16 Agustus (u2) = %+v, want 1 baris check_in id=%q (sesi bertanda terbuka)", list16u2, ci2.ID)
	}

	// Baris sesi malam ini juga TIDAK boleh menyerap/muncul di tanggal
	// berikutnya (17 Agustus) — check-out yang ditolak tidak boleh
	// meninggalkan jejak lain di sana.
	list17u2, err := svc.ListByDate(ctx, u2.ID, time.Date(2026, 8, 17, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 17 Agustus (u2): %v", err)
	}
	if len(list17u2) != 0 {
		t.Fatalf("ListByDate 17 Agustus (u2) = %d baris, want 0 (check-out ditolak tidak menyerap tanggal berikutnya)", len(list17u2))
	}
}

// TestShiftClosedNightSessionDoesNotClaimLaterCalendarRows — review S4 #64 putaran 4 temuan #1.
// Shift malam 22:00-06:00 ditutup 06:10. Check-in 07:00 (masih di dalam jendela 08:00) HARUS
// menjadi baris hari kalender: terlihat di Today, dapat check-out, dan muncul di riwayat tanggal
// kalender itu — bukan diserap lalu dibuang oleh sesi malam yang sudah ditutup.
func TestShiftClosedNightSessionDoesNotClaimLaterCalendarRows(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "closed-claim.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer pool.Close()
	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)
	u := addUser(t, userRepo, "closed-claim@test.dev", domain.RoleEmployee)
	sh := &domain.Shift{Code: "MALAM-CC", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u.ID, StartDate: "2026-09-01", EndDate: "2026-09-01"}); err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}
	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)
	loc := time.FixedZone("WIB", 7*3600)

	if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 9, 1, 22, 5, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckIn malam: %v", err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 9, 2, 6, 10, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckOut pagi: %v", err)
	}
	// Check-in 07:00 — sesi malam SUDAH ditutup, jadi ini baris kalender 2 September.
	if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 9, 2, 7, 0, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckIn 07:00 harus diterima sebagai baris kalender: %v", err)
	}
	today, err := svc.Today(ctx, u.ID, time.Date(2026, 9, 2, 7, 5, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	var sawMorning bool
	for _, a := range today.Records {
		if a.Type == domain.AttendanceCheckIn && a.OccurredAt.In(loc).Hour() == 7 {
			sawMorning = true
		}
	}
	if !sawMorning {
		t.Fatalf("Today 07:05 harus memuat check-in 07:00 (baris kalender), dapat: %+v", today.Records)
	}
	// Check-out 07:10 memasangkan baris 07:00 (bukan sesi malam).
	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 9, 2, 7, 10, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckOut 07:10 harus memasangkan check-in 07:00: %v", err)
	}
	// Riwayat: tanggal kalender 2 September memuat baris 07:00 & 07:10, bukan baris sesi malam.
	day2, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 9, 2, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 2 Sep: %v", err)
	}
	var morningIn, morningOut int
	for _, a := range day2 {
		if a.OccurredAt.In(loc).Hour() == 7 {
			if a.Type == domain.AttendanceCheckIn {
				morningIn++
			} else {
				morningOut++
			}
		}
		if a.OccurredAt.In(loc).Hour() == 22 {
			t.Fatalf("riwayat 2 Sep tidak boleh memuat baris sesi malam: %+v", a)
		}
	}
	if morningIn != 1 || morningOut != 1 {
		t.Fatalf("riwayat 2 Sep harus memuat 1 check-in & 1 check-out jam 07:00, dapat in=%d out=%d (%+v)",
			morningIn, morningOut, day2)
	}
	// Riwayat tanggal anchor tetap memuat pasangan sesi malam saja.
	day1, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 9, 1, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 1 Sep: %v", err)
	}
	if len(day1) != 2 {
		t.Fatalf("riwayat tanggal anchor harus 2 baris (check-in malam + check-out pagi), dapat %d: %+v", len(day1), day1)
	}
}

// TestShiftLongCrossMidnightCheckOutOnAnchorPlusTwo — review S4 #64 putaran 4 temuan #2.
// Shift 23:00-22:30 (hampir 24 jam) tanpa shift malam berikutnya: windowEnd = 00:30 pada anchor+2.
// Check-out 00:15 (anchor+2) diterima dan harus tampil TEPAT SEKALI pada riwayat tanggal anchor.
func TestShiftLongCrossMidnightCheckOutOnAnchorPlusTwo(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "anchor-plus-two.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer pool.Close()
	userRepo := repo.NewUserRepository(pool)
	attRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)
	u := addUser(t, userRepo, "anchor-plus-two@test.dev", domain.RoleEmployee)
	sh := &domain.Shift{Code: "PANJANG", Name: "Shift Panjang", StartTime: "23:00", EndTime: "22:30",
		CrossesMidnight: true, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u.ID, StartDate: "2026-10-01", EndDate: "2026-10-01"}); err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}
	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)
	loc := time.FixedZone("WIB", 7*3600)

	if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 10, 1, 23, 5, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckIn: %v", err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 10, 3, 0, 15, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckOut anchor+2 (00:15, sebelum windowEnd 00:30): %v", err)
	}
	// Riwayat tanggal anchor: check-in + check-out, masing-masing tepat satu.
	anchorRows, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 10, 1, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate anchor: %v", err)
	}
	var ins, outs int
	for _, a := range anchorRows {
		if a.Type == domain.AttendanceCheckIn {
			ins++
		} else {
			outs++
		}
	}
	if ins != 1 || outs != 1 {
		t.Fatalf("riwayat anchor harus memuat 1 check-in & 1 check-out, dapat in=%d out=%d (%+v)", ins, outs, anchorRows)
	}
	// Dan TIDAK berduplikat pada tanggal anchor+2.
	plusTwo, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 10, 3, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate anchor+2: %v", err)
	}
	for _, a := range plusTwo {
		if a.Type == domain.AttendanceCheckOut {
			t.Fatalf("check-out sesi panjang tidak boleh tampil di anchor+2 (harus di tanggal anchor): %+v", a)
		}
	}
}

// TestShiftConsecutiveNightsCalendarPairDoesNotCloseSecondSession — review S4 #64 putaran 5 (blocker).
// Dua shift malam berturut-turut: pasangan kalender 07:00/07:10 (dari sesi pertama) berada SEBELUM
// windowStart sesi kedua sehingga TIDAK boleh dianggap check-out penutup sesi kedua.
func TestShiftConsecutiveNightsCalendarPairDoesNotCloseSecondSession(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "two-nights-claim.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer pool.Close()
	userRepo, attRepo, shiftRepo := repo.NewUserRepository(pool), repo.NewAttendanceRepository(pool), repo.NewShiftRepository(pool)
	u := addUser(t, userRepo, "two-nights-claim@test.dev", domain.RoleEmployee)
	sh := &domain.Shift{Code: "MALAM-TN", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u.ID, StartDate: "2026-11-01", EndDate: "2026-11-02"}); err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}
	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)
	loc := time.FixedZone("WIB", 7*3600)
	mk := func(typ domain.AttendanceType, y int, mo time.Month, d, h, mi int) {
		t.Helper()
		if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: u.ID, Type: typ,
			Now: time.Date(y, mo, d, h, mi, 0, 0, loc), Location: loc}); err != nil {
			if typ == domain.AttendanceCheckIn {
				t.Fatalf("CheckIn %02d:%02d: %v", h, mi, err)
			}
			if _, cerr := svc.CheckOut(ctx, AttendanceInput{UserID: u.ID, Type: typ,
				Now: time.Date(y, mo, d, h, mi, 0, 0, loc), Location: loc}); cerr != nil {
				t.Fatalf("CheckOut %02d:%02d: %v", h, mi, cerr)
			}
		}
	}
	// Sesi malam 1: 1 Nov 22:05 -> 2 Nov 06:10
	mk(domain.AttendanceCheckIn, 2026, 11, 1, 22, 5)
	mk(domain.AttendanceCheckOut, 2026, 11, 2, 6, 10)
	// Pasangan kalender 2 Nov: 07:00 -> 07:10 (milik hari kalender, bukan sesi malam)
	mk(domain.AttendanceCheckIn, 2026, 11, 2, 7, 0)
	mk(domain.AttendanceCheckOut, 2026, 11, 2, 7, 10)
	// Sesi malam 2 mulai 2 Nov 22:05 -> HARUS tetap terbuka (bukan ditutup 07:10)
	mk(domain.AttendanceCheckIn, 2026, 11, 2, 22, 5)
	st, err := svc.Today(ctx, u.ID, time.Date(2026, 11, 2, 22, 30, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today 22:30: %v", err)
	}
	if !st.CheckedIn || st.CheckedOut {
		t.Fatalf("sesi malam kedua harus TERBUKA (in=true out=false), dapat in=%v out=%v", st.CheckedIn, st.CheckedOut)
	}
	// Check-out sesi kedua 3 Nov 06:05 harus diterima (pasangan check-in 22:05).
	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 11, 3, 6, 5, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckOut sesi malam kedua harus diterima: %v", err)
	}
}

// TestShiftHistoryAnchorDayKeepsCalendarRowsAndTodayStateFollowsLastRow —
// review S4 #64 putaran 5 (2 major): riwayat tanggal anchor tetap memuat baris kalender hari itu,
// dan state Today mengikuti baris TERAKHIR (check-in kalender 07:00 -> belum check-out).
func TestShiftHistoryAnchorDayKeepsCalendarRowsAndTodayStateFollowsLastRow(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "anchor-history.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer pool.Close()
	userRepo, attRepo, shiftRepo := repo.NewUserRepository(pool), repo.NewAttendanceRepository(pool), repo.NewShiftRepository(pool)
	u := addUser(t, userRepo, "anchor-history@test.dev", domain.RoleEmployee)
	sh := &domain.Shift{Code: "MALAM-AH", Name: "Shift Malam", StartTime: "22:00", EndTime: "06:00",
		CrossesMidnight: true, Active: true}
	if err := shiftRepo.CreateShift(ctx, sh); err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	if err := shiftRepo.CreateAssignment(ctx, &domain.ShiftAssignment{
		ShiftID: sh.ID, UserID: u.ID, StartDate: "2026-12-01", EndDate: "2026-12-02"}); err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}
	svc := NewAttendanceService(attRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)
	loc := time.FixedZone("WIB", 7*3600)

	if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 12, 1, 22, 5, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckIn malam: %v", err)
	}
	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 12, 2, 6, 10, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckOut pagi: %v", err)
	}
	if _, err := svc.CheckIn(ctx, AttendanceInput{UserID: u.ID, Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 12, 2, 7, 0, 0, 0, loc), Location: loc}); err != nil {
		t.Fatalf("CheckIn 07:00: %v", err)
	}
	st, err := svc.Today(ctx, u.ID, time.Date(2026, 12, 2, 7, 5, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today 07:05: %v", err)
	}
	if !st.CheckedIn || st.CheckedOut {
		t.Fatalf("Today 07:05 harus in=true out=false (baris terakhir = check-in kalender), dapat in=%v out=%v",
			st.CheckedIn, st.CheckedOut)
	}
	// Riwayat 2 Des = baris sesi malam 1 Des (check-out 06:10) + baris kalender 07:00.
	rows, err := svc.ListByDate(ctx, u.ID, time.Date(2026, 12, 2, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 2 Des: %v", err)
	}
	var sawMorningIn bool
	for _, a := range rows {
		if a.Type == domain.AttendanceCheckIn && a.OccurredAt.In(loc).Hour() == 7 {
			sawMorningIn = true
		}
	}
	if !sawMorningIn {
		t.Fatalf("riwayat 2 Des harus memuat check-in kalender 07:00, dapat: %+v", rows)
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

func TestStaleOvernightSessionDoesNotAbsorbNextDayShiftCheckout(t *testing.T) {
	ctx := context.Background()
	loc := time.FixedZone("WIB", 7*3600)
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "stale-overnight.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	user := addUser(t, repo.NewUserRepository(pool), "stale-overnight@test.dev", domain.RoleEmployee)
	attendanceRepo := repo.NewAttendanceRepository(pool)
	shiftRepo := repo.NewShiftRepository(pool)
	night := &domain.Shift{Code: "NIGHT-STALE", Name: "Malam", StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true, Active: true}
	day := &domain.Shift{Code: "DAY-AFTER", Name: "Siang", StartTime: "09:00", EndTime: "17:00", Active: true}
	for _, shift := range []*domain.Shift{night, day} {
		if err := shiftRepo.CreateShift(ctx, shift); err != nil {
			t.Fatalf("CreateShift %s: %v", shift.Code, err)
		}
	}
	for _, assignment := range []*domain.ShiftAssignment{
		{ShiftID: night.ID, UserID: user.ID, StartDate: "2026-08-14", EndDate: "2026-08-14"},
		{ShiftID: day.ID, UserID: user.ID, StartDate: "2026-08-15", EndDate: "2026-08-15"},
	} {
		if err := shiftRepo.CreateAssignment(ctx, assignment); err != nil {
			t.Fatalf("CreateAssignment: %v", err)
		}
	}

	svc := NewAttendanceService(attendanceRepo, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(shiftRepo)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 8, day, hour, minute, 0, 0, loc) }
	for _, input := range []AttendanceInput{
		{UserID: user.ID, Type: domain.AttendanceCheckIn, Now: at(14, 22, 5), Location: loc},
		{UserID: user.ID, Type: domain.AttendanceCheckIn, Now: at(15, 9, 0), Location: loc},
		{UserID: user.ID, Type: domain.AttendanceCheckOut, Now: at(15, 17, 0), Location: loc},
	} {
		var callErr error
		if input.Type == domain.AttendanceCheckIn {
			_, callErr = svc.CheckIn(ctx, input)
		} else {
			_, callErr = svc.CheckOut(ctx, input)
		}
		if callErr != nil {
			t.Fatalf("%s at %s: %v", input.Type, input.Now, callErr)
		}
	}

	nextDay, err := svc.ListByDate(ctx, user.ID, at(15, 12, 0), loc)
	if err != nil || len(nextDay) != 2 || nextDay[0].Type != domain.AttendanceCheckIn || nextDay[1].Type != domain.AttendanceCheckOut {
		t.Fatalf("ListByDate D+1=%+v err=%v, want normal check-in/check-out pair", nextDay, err)
	}
	anchor, err := svc.ListByDate(ctx, user.ID, at(14, 12, 0), loc)
	if err != nil || len(anchor) != 1 || anchor[0].Type != domain.AttendanceCheckIn {
		t.Fatalf("ListByDate D=%+v err=%v, want only stale overnight check-in", anchor, err)
	}

	if _, err := svc.CheckOut(ctx, AttendanceInput{UserID: user.ID, Type: domain.AttendanceCheckOut, Now: at(15, 17, 30), Location: loc}); !errors.Is(err, ErrAlreadyCheckedOut) {
		t.Fatalf("second CheckOut=%v, want ErrAlreadyCheckedOut", err)
	}
	var count int
	if err := pool.QueryRowContext(ctx, `SELECT COUNT(1) FROM attendances WHERE user_id = ?`, user.ID).Scan(&count); err != nil {
		t.Fatalf("count attendances: %v", err)
	}
	if count != 3 {
		t.Fatalf("attendance rows=%d, want 3 after rejected duplicate checkout", count)
	}

	state, err := svc.ShiftToday(ctx, user.ID, at(15, 17, 30), loc)
	if err != nil || !state.NeedsAction || state.NeedsActionReason != needsActionOpenShiftExpired {
		t.Fatalf("ShiftToday=%+v err=%v, want stale overnight needs_action", state, err)
	}
}
