package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

// reportScope adalah satu-satunya jembatan antara identitas request dan scope
// query laporan. Kalau pemetaan ini salah, supervisor kembali melihat data
// seluruh perusahaan — jadi pemetaannya diuji langsung.
func TestReportScope_DariIdentitasRequest(t *testing.T) {
	cases := []struct {
		name    string
		role    domain.UserRole
		userID  string
		wantMgr string // "" = tanpa filter (seluruh perusahaan)
	}{
		{"supervisor dibatasi ke timnya", domain.RoleSupervisor, "sup-1", "sup-1"},
		{"super_admin melihat semua", domain.RoleSuperAdmin, "admin-1", ""},
		{"hr melihat semua", domain.RoleHR, "hr-1", ""},
		{"tanpa role: cakupan default perusahaan (gate RequireRole yang menolak)", "", "u-1", ""},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports", nil)
		ctx := context.WithValue(req.Context(), ctxKeyUserID, c.userID)
		ctx = context.WithValue(ctx, ctxKeyUserRole, string(c.role))
		scope := reportScope(req.WithContext(ctx))

		got := ""
		if scope.ManagerID != nil {
			got = *scope.ManagerID
		}
		if got != c.wantMgr {
			t.Fatalf("%s: manager filter = %q, want %q", c.name, got, c.wantMgr)
		}
	}
}

// Supervisor tanpa id (request rusak) tidak boleh jatuh ke cakupan perusahaan.
func TestReportScope_SupervisorTanpaIDTidakMelebar(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports", nil)
	ctx := context.WithValue(req.Context(), ctxKeyUserRole, string(domain.RoleSupervisor))
	scope := reportScope(req.WithContext(ctx))
	if scope.ManagerID != nil {
		t.Fatalf("supervisor tanpa id harus mendapat cakupan kosong, dapat filter %q", *scope.ManagerID)
	}
}
