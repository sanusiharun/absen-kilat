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
