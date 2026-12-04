package service

import (
	"context"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

// teamDay adalah Jumat; seed migrasi: work_start 09:00, grace 10, Senin-Jumat.
const teamDay = "2026-08-14"

type teamFixture struct {
	*scopeFixture
	att    *AttendanceService
	leaves *repo.LeaveRepository
}

func newTeamFixture(t *testing.T) teamFixture {
	t.Helper()
	svc, ur, ar, pool := newAdminTestEnvFull(t)
	f := &scopeFixture{svc: svc, ar: ar}
	f.sup = addUser(t, ur, "sup@test.dev", domain.RoleSupervisor)
	f.m1 = addTeamMember(t, ur, f.sup, "m1@test.dev")
	f.m2 = addTeamMember(t, ur, f.sup, "m2@test.dev")
	f.other = addUser(t, ur, "other@test.dev", domain.RoleEmployee)
	// Create selalu mengaktifkan akun yang dibuat addUser lewat Update.
	for _, u := range []*domain.User{f.sup, f.m1, f.m2, f.other} {
		u.IsActive = true
		if err := ur.Update(context.Background(), u); err != nil {
			t.Fatalf("activate: %v", err)
		}
	}
	att := NewAttendanceService(ar, nil, svc.settings, 9, OfficeConfig{})
	leaves := repo.NewLeaveRepository(pool)
	svc.SetTeamSources(att, leaves)
	return teamFixture{f, att, leaves}
}

func (f teamFixture) rows(t *testing.T, scope ReportScope, status string) map[string]TeamAttendanceRow {
	t.Helper()
	list, err := f.svc.TeamAttendance(context.Background(), scope, wib, teamDay, status)
	if err != nil {
		t.Fatalf("TeamAttendance: %v", err)
	}
	out := map[string]TeamAttendanceRow{}
	for _, r := range list {
		out[r.User.ID] = r
	}
	return out
}

func (f teamFixture) checkIn(t *testing.T, userID string, h, m, s int) {
	t.Helper()
	at := time.Date(2026, 8, 14, h, m, s, 0, wib)
	addAttendance(t, f.ar, userID, domain.AttendanceCheckIn, f.att.checkInStatus(context.Background(), userID, at, wib), at.UTC())
}

func TestTeamAttendanceOnlyOwnTeam(t *testing.T) {
	f := newTeamFixture(t)
	team := f.rows(t, ScopeForActor(domain.RoleSupervisor, f.sup.ID), "")
	if len(team) != 2 || team[f.m1.ID].Status == "" || team[f.m2.ID].Status == "" {
		t.Fatalf("supervisor rows = %v, want only m1 and m2", team)
	}
	for _, role := range []domain.UserRole{domain.RoleHR, domain.RoleSuperAdmin} {
		if all := f.rows(t, ScopeForActor(role, "x"), ""); len(all) != 4 {
			t.Fatalf("%s rows = %d, want 4", role, len(all))
		}
	}
}

func TestTeamAttendanceDeltaMinutes(t *testing.T) {
	f := newTeamFixture(t)
	f.checkIn(t, f.m1.ID, 9, 10, 1) // lewat grace
	f.checkIn(t, f.m2.ID, 8, 45, 0)
	f.checkIn(t, f.other.ID, 9, 10, 0) // tepat di batas grace
	addAttendance(t, f.ar, f.other.ID, domain.AttendanceCheckOut, domain.StatusOnTime, time.Date(2026, 8, 14, 17, 0, 0, 0, wib).UTC())

	got := f.rows(t, CompanyScope(), "")
	for id, want := range map[string]struct {
		status string
		delta  int
	}{f.m1.ID: {TeamLate, 11}, f.m2.ID: {TeamIn, -15}, f.other.ID: {TeamOut, 10}} {
		r := got[id]
		if r.Status != want.status || r.DeltaMinutes == nil || *r.DeltaMinutes != want.delta {
			t.Fatalf("row %s = %s %v, want %s %d", r.User.Email, r.Status, r.DeltaMinutes, want.status, want.delta)
		}
	}
	if late := f.rows(t, CompanyScope(), TeamLate); len(late) != 1 || late[f.m1.ID].Status != TeamLate {
		t.Fatalf("filter late = %v", late)
	}
}

func TestTeamAttendanceCountsLeave(t *testing.T) {
	f := newTeamFixture(t)
	for id, status := range map[string]domain.LeaveStatus{f.m1.ID: domain.LeaveApproved, f.m2.ID: domain.LeavePending} {
		l := &domain.Leave{UserID: id, LeaveType: "annual", StartDate: teamDay, EndDate: teamDay, TotalDays: 1, Status: status}
		if err := f.leaves.Create(context.Background(), l); err != nil {
			t.Fatalf("create leave: %v", err)
		}
	}
	got := f.rows(t, CompanyScope(), "")
	if got[f.m1.ID].Status != TeamLeave || got[f.m2.ID].Status != TeamAbsent {
		t.Fatalf("status = %s/%s, want leave/absent", got[f.m1.ID].Status, got[f.m2.ID].Status)
	}
}

func TestTeamAttendanceIncludesAbsent(t *testing.T) {
	f := newTeamFixture(t)
	r, ok := f.rows(t, TeamScope(f.sup.ID), "")[f.m1.ID]
	if !ok || r.Status != TeamAbsent || r.DeltaMinutes != nil || r.ScheduledStart == nil || r.ScheduledStart.Hour() != 9 {
		t.Fatalf("row = %+v (found %v), want absent with 09:00 schedule", r, ok)
	}
}

func TestTeamAttendanceRejectsBadInput(t *testing.T) {
	f := newTeamFixture(t)
	for _, in := range [][2]string{{"14-08-2026", ""}, {teamDay, "on_time"}} {
		if _, err := f.svc.TeamAttendance(context.Background(), CompanyScope(), wib, in[0], in[1]); err == nil {
			t.Fatalf("date=%q status=%q diterima", in[0], in[1])
		}
	}
}
