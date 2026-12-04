package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

type teamAttendanceStub struct {
	adminService
	scope service.ReportScope
}

func (s *teamAttendanceStub) TeamAttendance(_ context.Context, scope service.ReportScope, _ *time.Location, _, _ string) ([]service.TeamAttendanceRow, error) {
	s.scope = scope
	return []service.TeamAttendanceRow{{User: domain.User{ID: "u1", PasswordHash: "rahasia"}, Status: service.TeamAbsent}}, nil
}

func TestTeamAttendanceHandlerScopeAndShape(t *testing.T) {
	svc := &teamAttendanceStub{}
	req := httptest.NewRequest(http.MethodGet, "/admin/team/attendance", nil)
	ctx := context.WithValue(req.Context(), ctxKeyUserID, "supervisor-id")
	ctx = context.WithValue(ctx, ctxKeyUserRole, string(domain.RoleSupervisor))
	res := httptest.NewRecorder()
	(&AdminHandler{svc: svc}).teamAttendance(res, req.WithContext(ctx))

	if res.Code != http.StatusOK || svc.scope.ManagerID == nil || *svc.scope.ManagerID != "supervisor-id" {
		t.Fatalf("status = %d, scope = %v", res.Code, svc.scope.ManagerID)
	}
	body := res.Body.String()
	if !strings.Contains(body, `"check_in":null`) || !strings.Contains(body, `"delta_minutes":null`) || strings.Contains(body, "rahasia") {
		t.Fatalf("body = %s", body)
	}
}
