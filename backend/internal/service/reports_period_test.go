package service

import (
	"context"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

func TestParseReportPeriod(t *testing.T) {
	now := time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, from, to string
		days           int // 0 = harus ditolak
	}{
		{"satu hari", "2026-05-01", "2026-05-01", 1},
		{"bulan penuh 31 hari", "2026-05-01", "2026-05-31", 31},
		{"berakhir hari ini", "2026-06-01", "2026-06-15", 15},
		{"32 hari", "2026-05-01", "2026-06-01", 0},
		{"di atas batas ekspor", "2026-01-01", "2026-05-31", 0},
		{"akhir sebelum mulai", "2026-05-02", "2026-05-01", 0},
		{"akhir setelah hari ini", "2026-06-10", "2026-06-16", 0},
		{"hanya from", "2026-05-01", "", 0},
		{"hanya to", "", "2026-05-01", 0},
		{"format salah", "01-05-2026", "2026-05-31", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := ParseReportPeriod(tc.from, tc.to, time.UTC, now)
			if (err == nil) != (tc.days > 0) || p.Days != tc.days {
				t.Fatalf("days = %d, err = %v; want days %d", p.Days, err, tc.days)
			}
		})
	}
}

// Rentang lampau: hanya baris di dalam from..to (inklusif) yang dihitung.
func TestReports_RentangTanggalInklusif(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	for _, day := range []string{"2026-04-30", "2026-05-01", "2026-05-31", "2026-06-01"} {
		at, err := time.Parse("2006-01-02", day)
		if err != nil {
			t.Fatal(err)
		}
		addAttendance(t, f.ar, f.m1.ID, domain.AttendanceCheckIn, domain.StatusOnTime, at.Add(8*time.Hour))
	}
	period, err := ParseReportPeriod("2026-05-01", "2026-05-31", time.UTC, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	scope := ScopeForActor(domain.RoleSupervisor, f.sup.ID)

	daily, err := f.svc.Reports(ctx, scope, time.UTC, period)
	if err != nil {
		t.Fatal(err)
	}
	if len(daily) != 31 || daily[0].Date != "2026-05-01" || daily[30].Date != "2026-05-31" ||
		daily[0].Present != 1 || daily[30].Present != 1 {
		t.Fatalf("laporan harian salah: %+v", daily)
	}
	users, err := f.svc.UserReports(ctx, scope, time.UTC, period)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if u.Email == f.m1.Email && (u.PresentDays != 2 || u.AbsentDays != 29) {
			t.Fatalf("rekap pengguna salah: %+v", u)
		}
	}
}
