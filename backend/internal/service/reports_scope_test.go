package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

// Tes di file ini membuktikan penegakan ScopeTeam pada menu laporan
// (authz/registry.go:53) di boundary query, memakai DB sungguhan:
//   - supervisor hanya menerima baris milik bawahan langsungnya
//     (users.manager_id = id supervisor, preseden antrean approval);
//   - super_admin dan hr tetap menerima seluruh perusahaan;
//   - ekspor CSV supervisor tidak memuat baris di luar tim.

type scopeFixture struct {
	svc   *AdminService
	ar    *repo.AttendanceRepository
	sup   *domain.User // supervisor dengan dua bawahan
	sup2  *domain.User // supervisor tanpa bawahan
	m1    *domain.User
	m2    *domain.User
	other *domain.User // karyawan tanpa manager (di luar tim siapa pun)
}

func newScopeFixture(t *testing.T) *scopeFixture {
	t.Helper()
	svc, ur, ar := newAdminTestEnv(t)
	everyDayWorks(t, svc)
	sup := addUser(t, ur, "sup@test.dev", domain.RoleSupervisor)
	sup2 := addUser(t, ur, "sup2@test.dev", domain.RoleSupervisor)
	m1 := addTeamMember(t, ur, sup, "m1@test.dev")
	m2 := addTeamMember(t, ur, sup, "m2@test.dev")
	other := addUser(t, ur, "other@test.dev", domain.RoleEmployee)
	return &scopeFixture{svc: svc, ar: ar, sup: sup, sup2: sup2, m1: m1, m2: m2, other: other}
}

// addTeamMember membuat akun karyawan aktif dengan manager_id = atasan.
func addTeamMember(t *testing.T, r *repo.UserRepository, manager *domain.User, email string) *domain.User {
	t.Helper()
	u := addUser(t, r, email, domain.RoleEmployee)
	u.ManagerID = manager.ID
	if err := r.Update(context.Background(), u); err != nil {
		t.Fatalf("set manager_id %s: %v", email, err)
	}
	return u
}

func addAttendance(t *testing.T, ar *repo.AttendanceRepository, userID string, typ domain.AttendanceType, status domain.AttendanceStatus, at time.Time) {
	t.Helper()
	a := &domain.Attendance{UserID: userID, Type: typ, Status: status, OccurredAt: at}
	if err := ar.Create(context.Background(), a); err != nil {
		t.Fatalf("create attendance %s: %v", userID, err)
	}
}

// seedDayRows menaruh satu baris check_in untuk setiap akun pada satu hari tetap.
func (f *scopeFixture) seedDayRows(t *testing.T) (string, time.Time) {
	t.Helper()
	day := time.Date(2026, 5, 11, 8, 0, 0, 0, time.UTC)
	for _, u := range []*domain.User{f.sup, f.sup2, f.m1, f.m2, f.other} {
		addAttendance(t, f.ar, u.ID, domain.AttendanceCheckIn, domain.StatusOnTime, day)
	}
	return day.Format("2006-01-02"), day
}

// (a) Supervisor hanya menerima baris timnya pada /admin/reports/export.
func TestExportAttendance_ScopeTeamHanyaBarisTim(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	day, _ := f.seedDayRows(t)

	teamRows, err := f.svc.ExportAttendance(ctx, ScopeForActor(domain.RoleSupervisor, f.sup.ID), time.UTC, day, day)
	if err != nil {
		t.Fatalf("ExportAttendance supervisor: %v", err)
	}
	if len(teamRows) != 2 {
		t.Fatalf("supervisor harus menerima 2 baris (m1+m2), dapat %d", len(teamRows))
	}
	for _, r := range teamRows {
		if r.Email != f.m1.Email && r.Email != f.m2.Email {
			t.Fatalf("baris di luar tim ikut terekspor: %q", r.Email)
		}
	}

	// (b) super_admin dan hr melihat seluruh perusahaan.
	for _, role := range []domain.UserRole{domain.RoleSuperAdmin, domain.RoleHR} {
		all, err := f.svc.ExportAttendance(ctx, ScopeForActor(role, "actor-"+string(role)), time.UTC, day, day)
		if err != nil {
			t.Fatalf("ExportAttendance %s: %v", role, err)
		}
		if len(all) != 5 {
			t.Fatalf("%s harus menerima 5 baris, dapat %d", role, len(all))
		}
	}
}

// (c) CSV ekspor supervisor tidak memuat baris di luar tim — diperiksa dari
// CSV sungguhan yang ditulis WriteAttendanceCSV, bukan dari slice di memori.
func TestExportCSV_ScopeTeamTidakMemuatBarisLuarTim(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	day, _ := f.seedDayRows(t)

	rows, err := f.svc.ExportAttendance(ctx, ScopeForActor(domain.RoleSupervisor, f.sup.ID), time.UTC, day, day)
	if err != nil {
		t.Fatalf("ExportAttendance supervisor: %v", err)
	}
	var buf bytes.Buffer
	if err := WriteAttendanceCSV(&buf, rows); err != nil {
		t.Fatalf("WriteAttendanceCSV: %v", err)
	}
	recs, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatalf("CSV tidak valid: %v", err)
	}
	if len(recs) != 3 {
		t.Fatalf("CSV supervisor harus header + 2 baris, dapat %d baris", len(recs))
	}
	seen := map[string]bool{}
	for _, rec := range recs[1:] {
		seen[rec[3]] = true // kolom email
	}
	if seen[f.other.Email] || seen[f.sup2.Email] || seen[f.sup.Email] {
		t.Fatalf("CSV memuat akun di luar tim: %v", seen)
	}
	if !seen[f.m1.Email] || !seen[f.m2.Email] {
		t.Fatalf("CSV harus memuat kedua bawahan, dapat %v", seen)
	}
}

// supervisor tanpa bawahan: cakupan kosong, bukan seluruh perusahaan.
func TestExportAttendance_SupervisorTanpaBawahanKosong(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	day, _ := f.seedDayRows(t)

	rows, err := f.svc.ExportAttendance(ctx, ScopeForActor(domain.RoleSupervisor, f.sup2.ID), time.UTC, day, day)
	if err != nil {
		t.Fatalf("ExportAttendance: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("supervisor tanpa bawahan harus menerima 0 baris, dapat %d", len(rows))
	}
}

// Ringkasan (/admin/reports/summary) mewarisi scope; agregat dihitung dari
// baris tim saja.
func TestSummaryReports_ScopeTeamHanyaMenghitungTim(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	day, _ := f.seedDayRows(t)

	team, err := f.svc.SummaryReports(ctx, ScopeForActor(domain.RoleSupervisor, f.sup.ID), time.UTC, day, day)
	if err != nil {
		t.Fatalf("SummaryReports supervisor: %v", err)
	}
	if team.Totals.Hadir != 2 || team.Totals.Telat != 0 || team.Totals.Lainnya != 0 {
		t.Fatalf("ringkasan tim salah: %+v", team.Totals)
	}

	company, err := f.svc.SummaryReports(ctx, ScopeForActor(domain.RoleHR, "hr-id"), time.UTC, day, day)
	if err != nil {
		t.Fatalf("SummaryReports hr: %v", err)
	}
	if company.Totals.Hadir != 5 {
		t.Fatalf("ringkasan perusahaan harus 5 hadir, dapat %+v", company.Totals)
	}
}

// /admin/attendance memakai query yang sama (ListAdmin); supervisor hanya
// melihat baris timnya, total ikut ter-scope.
func TestListAttendances_ScopeTeamHanyaBarisTim(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	f.seedDayRows(t)

	list, total, err := f.svc.ListAttendances(ctx, ScopeForActor(domain.RoleSupervisor, f.sup.ID),
		AttendanceFilter{Limit: 100})
	if err != nil {
		t.Fatalf("ListAttendances supervisor: %v", err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("supervisor: total=%d rows=%d, want 2/2", total, len(list))
	}
	for _, a := range list {
		if a.UserID != f.m1.ID && a.UserID != f.m2.ID {
			t.Fatalf("baris di luar tim terlihat: %s", a.UserEmail)
		}
	}

	_, totalAll, err := f.svc.ListAttendances(ctx, ScopeForActor(domain.RoleSuperAdmin, "admin-id"),
		AttendanceFilter{Limit: 100})
	if err != nil {
		t.Fatalf("ListAttendances super_admin: %v", err)
	}
	if totalAll != 5 {
		t.Fatalf("super_admin harus melihat 5 baris, total=%d", totalAll)
	}
}

// /admin/reports (agregat harian) memakai populasi tim, bukan seluruh
// perusahaan: total = bawahan aktif, hadir/telat = absensi tim.
func TestReports_ScopeTeamMemakaiPopulasiTim(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	now := time.Now().UTC()
	addAttendance(t, f.ar, f.m1.ID, domain.AttendanceCheckIn, domain.StatusOnTime, now)
	addAttendance(t, f.ar, f.m2.ID, domain.AttendanceCheckIn, domain.StatusLate, now)
	addAttendance(t, f.ar, f.other.ID, domain.AttendanceCheckIn, domain.StatusLate, now)
	// Bukti pembanding independen: tim sup hanya m1+m2.
	if n, err := f.ar.ListByUserDate(ctx, f.sup.ID, now, time.UTC); err != nil || len(n) != 0 {
		t.Fatalf("prasyarat: supervisor tidak punya absensi hari ini (err=%v, n=%d)", err, len(n))
	}

	team, err := f.svc.Reports(ctx, ScopeForActor(domain.RoleSupervisor, f.sup.ID), time.UTC, ReportPeriod{Days: 1})
	if err != nil {
		t.Fatalf("Reports supervisor: %v", err)
	}
	if len(team) != 1 {
		t.Fatalf("harus 1 hari, dapat %d", len(team))
	}
	// Semantik lama dipertahankan: Present = check-in on_time, Absent =
	// total aktif - Present (m2 telat karena itu dihitung "absent" juga).
	if team[0].Total != 2 || team[0].Present != 1 || team[0].Late != 1 || team[0].Absent != 1 {
		t.Fatalf("laporan tim salah: %+v", team[0])
	}

	company, err := f.svc.Reports(ctx, ScopeForActor(domain.RoleSuperAdmin, "admin-id"), time.UTC, ReportPeriod{Days: 1})
	if err != nil {
		t.Fatalf("Reports super_admin: %v", err)
	}
	if company[0].Total != 5 || company[0].Present != 1 || company[0].Late != 2 {
		t.Fatalf("laporan perusahaan salah: %+v", company[0])
	}
}

// /admin/reports/users: supervisor hanya melihat baris anggota timnya.
func TestUserReports_ScopeTeamHanyaAnggotaTim(t *testing.T) {
	ctx := context.Background()
	f := newScopeFixture(t)
	now := time.Now().UTC()
	addAttendance(t, f.ar, f.m1.ID, domain.AttendanceCheckIn, domain.StatusOnTime, now)
	addAttendance(t, f.ar, f.other.ID, domain.AttendanceCheckIn, domain.StatusOnTime, now)

	team, err := f.svc.UserReports(ctx, ScopeForActor(domain.RoleSupervisor, f.sup.ID), time.UTC, ReportPeriod{Days: 14})
	if err != nil {
		t.Fatalf("UserReports supervisor: %v", err)
	}
	if len(team) != 2 {
		t.Fatalf("supervisor harus melihat 2 anggota tim, dapat %d", len(team))
	}
	for _, r := range team {
		if r.Email != f.m1.Email && r.Email != f.m2.Email {
			t.Fatalf("anggota di luar tim terlihat: %s", r.Email)
		}
	}

	company, err := f.svc.UserReports(ctx, ScopeForActor(domain.RoleHR, "hr-id"), time.UTC, ReportPeriod{Days: 14})
	if err != nil {
		t.Fatalf("UserReports hr: %v", err)
	}
	if len(company) != 5 {
		t.Fatalf("hr harus melihat 5 pengguna, dapat %d", len(company))
	}
}
