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
