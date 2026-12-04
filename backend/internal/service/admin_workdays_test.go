package service

import (
	"context"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

// Hari non-kerja tidak pernah dihitung "tidak hadir", dan absen di hari
// non-kerja tidak menutup ketidakhadiran di hari kerja.
func TestReports_AbsentMengikutiHariKerja(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	setWorkdays(t, f.svc.settings, "mon", "tue", "wed", "thu", "fri")
	wib := time.FixedZone("WIB", 7*60*60)

	// Senin 4 Mei 06:30 WIB (masih Minggu di UTC) dan Sabtu 9 Mei.
	for _, at := range []time.Time{
		time.Date(2026, 5, 4, 6, 30, 0, 0, wib),
		time.Date(2026, 5, 9, 8, 0, 0, 0, wib),
	} {
		addAttendance(t, f.ar, f.m1.ID, domain.AttendanceCheckIn, domain.StatusOnTime, at)
	}
	period, err := ParseReportPeriod("2026-05-04", "2026-05-10", wib, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	scope := ScopeForActor(domain.RoleSupervisor, f.sup.ID)

	daily, err := f.svc.Reports(ctx, scope, wib, period)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{1, 2, 2, 2, 2, 0, 0} { // Sen..Min, tim 2 orang
		if daily[i].Absent != want {
			t.Errorf("%s absent = %d, want %d", daily[i].Date, daily[i].Absent, want)
		}
	}

	users, err := f.svc.UserReports(ctx, scope, wib, period)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{f.m1.ID: 4, f.m2.ID: 5}
	for _, u := range users {
		if u.AbsentDays != want[u.UserID] {
			t.Errorf("%s absent_days = %d, want %d", u.Email, u.AbsentDays, want[u.UserID])
		}
	}
}

func TestAbsentOn_HariNonKerja(t *testing.T) {
	days := Weekdays([]string{"mon", "tue", "wed", "thu", "fri"})
	fri := time.Date(2026, 5, 8, 0, 0, 0, 0, time.UTC)
	if got := absentOn(fri, days, 3, 1); got != 2 {
		t.Errorf("jumat = %d, want 2", got)
	}
	if got := absentOn(fri.AddDate(0, 0, 1), days, 3, 1); got != 0 {
		t.Errorf("sabtu = %d, want 0", got)
	}
}
