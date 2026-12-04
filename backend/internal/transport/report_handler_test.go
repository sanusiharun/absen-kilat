package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

// Cakupan laporan cuti, lembur, dan ringkasan pegawai diuji lewat HTTP dengan DB
// sungguhan: supervisor hanya timnya, HR seluruh perusahaan.
func TestReportHandler_CakupanDanRentang(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	users := repo.NewUserRepository(pool)
	attendances := repo.NewAttendanceRepository(pool)

	add := func(name string, role domain.UserRole, manager string) *domain.User {
		u := &domain.User{Email: name + "@test.dev", Name: name, PasswordHash: "x", Role: role}
		if err := users.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
		u.ManagerID = manager
		if err := users.Update(ctx, u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	sup := add("atasan", domain.RoleSupervisor, "")
	member := add("anggota", domain.RoleEmployee, sup.ID)
	other := add("luartim", domain.RoleEmployee, "")
	for _, u := range []*domain.User{member, other} {
		if err := repo.NewLeaveRepository(pool).Create(ctx, &domain.Leave{
			UserID: u.ID, LeaveType: "annual", StartDate: "2026-05-10", EndDate: "2026-05-12", TotalDays: 3, Reason: "=1+1",
		}); err != nil {
			t.Fatal(err)
		}
		start := time.Date(2026, 5, 11, 11, 0, 0, 0, time.UTC)
		if err := repo.NewOvertimeRepository(pool).Create(ctx, &domain.Overtime{
			UserID: u.ID, WorkDate: "2026-05-11", StartAt: start, EndAt: start.Add(time.Hour), Minutes: 60,
		}); err != nil {
			t.Fatal(err)
		}
		if err := attendances.Create(ctx, &domain.Attendance{
			UserID: u.ID, Type: domain.AttendanceCheckIn, Status: domain.StatusLate, OccurredAt: start,
		}); err != nil {
			t.Fatal(err)
		}
	}

	router := chi.NewRouter()
	NewReportHandler(service.NewEmployeeReportService(repo.NewReportRepository(pool), users, attendances,
		repo.NewShiftRepository(pool))).RegisterRoutes(router)
	get := func(actor *domain.User, role domain.UserRole, url string) *httptest.ResponseRecorder {
		c := context.WithValue(ctx, ctxKeyUserID, actor.ID)
		c = context.WithValue(c, ctxKeyUserRole, string(role))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil).WithContext(c))
		return w
	}

	const q = "?from=2026-05-11&to=2026-05-31"
	for _, path := range []string{
		"/admin/reports/leave", "/admin/reports/leave/export",
		"/admin/reports/overtime", "/admin/reports/overtime/export",
	} {
		team := get(sup, domain.RoleSupervisor, path+q)
		if team.Code != 200 || !strings.Contains(team.Body.String(), member.Email) || strings.Contains(team.Body.String(), other.Email) {
			t.Fatalf("supervisor %s: %d %s", path, team.Code, team.Body)
		}
		all := get(sup, domain.RoleHR, path+q)
		if all.Code != 200 || !strings.Contains(all.Body.String(), other.Email) {
			t.Fatalf("hr %s: %d %s", path, all.Code, all.Body)
		}
	}

	for _, suffix := range []string{q, "/export" + q, "/export" + q + "&format=xlsx"} {
		if w := get(sup, domain.RoleSupervisor, "/admin/reports/users/"+member.ID+suffix); w.Code != 200 {
			t.Fatalf("anggota tim %q: %d %s", suffix, w.Code, w.Body)
		}
		if w := get(sup, domain.RoleSupervisor, "/admin/reports/users/"+other.ID+suffix); w.Code != 404 || strings.Contains(w.Body.String(), other.Email) {
			t.Fatalf("di luar tim %q: %d %s", suffix, w.Code, w.Body)
		}
	}
	csv := get(sup, domain.RoleHR, "/admin/reports/users/"+other.ID+"/export"+q).Body.String()
	for _, want := range []string{"Profil", "keterlambatan,1", "pengajuan_cuti,1", "pengajuan_lembur,1", "2026-05-11 18:00", "'=1+1"} {
		if !strings.Contains(csv, want) {
			t.Fatalf("ekspor ringkasan tanpa %q:\n%s", want, csv)
		}
	}
	if strings.Contains(csv, member.Email) {
		t.Fatalf("ringkasan memuat pegawai lain:\n%s", csv)
	}

	// Batas rentang: 31 hari di layar, 92 hari untuk ekspor.
	for url, want := range map[string]int{
		"/admin/reports/leave?from=2026-05-01&to=2026-05-31":                   200,
		"/admin/reports/leave?from=2026-05-01&to=2026-06-01":                   400,
		"/admin/reports/leave/export?from=2026-05-01&to=2026-07-31":            200,
		"/admin/reports/leave/export?from=2026-05-01&to=2026-08-01":            400,
		"/admin/reports/overtime":                                              400,
		"/admin/reports/overtime/export" + q + "&format=pdf":                   400,
		"/admin/reports/users/" + member.ID + "?from=2026-05-01&to=2026-06-01": 400,
	} {
		if w := get(sup, domain.RoleHR, url); w.Code != want && !(want == 400 && w.Code == 422) {
			t.Fatalf("%s: %d, mau %d %s", url, w.Code, want, w.Body)
		}
	}
}
