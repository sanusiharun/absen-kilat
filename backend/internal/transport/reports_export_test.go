package transport

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

type reportExportStub struct {
	adminService
	calls int
	scope service.ReportScope
}

func (s *reportExportStub) ExportAttendance(_ context.Context, scope service.ReportScope, loc *time.Location, from, to string) ([]service.ExportRow, error) {
	s.calls++
	s.scope = scope
	_, _, err := service.ParseExportRange(from, to, loc)
	return nil, err
}

func TestReportsExportFormats(t *testing.T) {
	for _, tc := range []struct {
		name, format, from, extension, mime string
		status, calls                       int
	}{
		{"default", "", "2026-05-11", "csv", "text/csv; charset=utf-8", 200, 1},
		{"csv", "csv", "2026-05-11", "csv", "text/csv; charset=utf-8", 200, 1},
		{"xlsx", "xlsx", "2026-05-11", "xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", 200, 1},
		{"unknown format", "pdf", "2026-05-11", "", "", 400, 0},
		{"invalid range", "xlsx", "invalid", "", "", http.StatusUnprocessableEntity, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &reportExportStub{}
			handler := &AdminHandler{svc: svc}
			req := httptest.NewRequest(http.MethodGet, "/admin/reports/export?from="+tc.from+"&to=2026-05-11&format="+tc.format, nil)
			ctx := context.WithValue(req.Context(), ctxKeyUserID, "supervisor-id")
			ctx = context.WithValue(ctx, ctxKeyUserRole, string(domain.RoleSupervisor))
			res := httptest.NewRecorder()
			handler.reportsExport(res, req.WithContext(ctx))
			if res.Code != tc.status || svc.calls != tc.calls {
				t.Fatalf("status = %d, service calls = %d; want %d, %d", res.Code, svc.calls, tc.status, tc.calls)
			}
			disposition := res.Header().Get("Content-Disposition")
			if tc.status != http.StatusOK {
				if disposition != "" {
					t.Fatalf("unexpected attachment on error: %s", disposition)
				}
				return
			}
			if svc.scope.ManagerID == nil || *svc.scope.ManagerID != "supervisor-id" {
				t.Fatalf("unexpected export scope: %+v", svc.scope)
			}
			if mime := res.Header().Get("Content-Type"); mime != tc.mime {
				t.Fatalf("Content-Type = %q, want %q", mime, tc.mime)
			}
			if want := `attachment; filename="absen-2026-05-11_2026-05-11.` + tc.extension + `"`; disposition != want {
				t.Fatalf("Content-Disposition = %q, want %q", disposition, want)
			}
			if tc.format == "xlsx" {
				_, err := zip.NewReader(bytes.NewReader(res.Body.Bytes()), int64(res.Body.Len()))
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
