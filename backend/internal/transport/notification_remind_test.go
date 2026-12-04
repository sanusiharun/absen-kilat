package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

func TestRemindRouteRequiresAbsensiOverride(t *testing.T) {
	for permission, want := range map[string]int{
		"menu.absensi.view":     http.StatusForbidden,
		"menu.absensi.override": http.StatusOK,
	} {
		r := chi.NewRouter()
		r.Route("/api/v1", func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(func(next http.Handler) http.Handler { // stand-in for RequireAuth
					return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
						next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, "u1")))
					})
				})
				r.Use(Authorize(
					stubUserFetcher{user: &domain.User{ID: "u1", Role: domain.RoleHR, IsActive: true}},
					stubResolver{set: authz.Set{permission: true}}))
				NewNotificationHandler(newFakeReminderService()).RegisterAdminRoutes(r)
			})
		})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/attendance/remind", nil))
		if rec.Code != want {
			t.Fatalf("%s: code = %d, want %d (%s)", permission, rec.Code, want, rec.Body)
		}
		if want == http.StatusOK && !strings.Contains(rec.Body.String(), `"sent":3`) {
			t.Fatalf("body = %s", rec.Body)
		}
	}
}
