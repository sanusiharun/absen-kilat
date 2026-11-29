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
