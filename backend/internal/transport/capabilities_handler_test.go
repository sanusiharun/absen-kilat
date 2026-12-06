package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

type stubFlagLister struct {
	flags []domain.FeatureFlag
	err   error
}

func (s stubFlagLister) List(context.Context) ([]domain.FeatureFlag, error) {
	return s.flags, s.err
}

// capabilitiesRouter mounts the handler behind the same RequireAuth stand-in
// used by the other transport tests (injects ctxKeyUserID).
func capabilitiesRouter(h *CapabilitiesHandler) http.Handler {
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					ctx := context.WithValue(req.Context(), ctxKeyUserID, "u1")
					next.ServeHTTP(w, req.WithContext(ctx))
				})
			})
			h.RegisterRoutes(r)
		})
	})
	return r
}

// TestCapabilities_Contract pins the JSON shape returned to authenticated
// clients (AF-03 acceptance: contract test).
func TestCapabilities_Contract(t *testing.T) {
	h := NewCapabilitiesHandler(
		stubResolver{set: authz.Set{
			"menu.dashboard.view":   true,
			"menu.absensi.view":     true,
			"menu.absensi.override": true,
			"menu.laporan.view":     true,
			"menu.laporan.export":   true,
		}},
		stubUserFetcher{user: &domain.User{ID: "u1", Role: domain.RoleHR, IsActive: true}},
		stubFlagLister{flags: []domain.FeatureFlag{
			{Key: "maintenance", Enabled: true},
			{Key: "beta_dashboard", Enabled: false},
		}},
	)

	rec := httptest.NewRecorder()
	capabilitiesRouter(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/capabilities", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Data struct {
			Portals     []string           `json:"portals"`
			Modules     []capabilityModule `json:"modules"`
			Permissions []string           `json:"permissions"`
			Features    map[string]bool    `json:"features"`
			Maintenance bool               `json:"maintenance"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(body.Data.Portals) != 1 || body.Data.Portals[0] != "admin" {
		t.Errorf("portals = %v, want [admin]", body.Data.Portals)
	}
	if !body.Data.Maintenance {
		t.Errorf("maintenance = false, want true (flag enabled)")
	}
	if !body.Data.Features["maintenance"] || body.Data.Features["beta_dashboard"] {
		t.Errorf("features = %v, want maintenance=true, beta_dashboard=false", body.Data.Features)
	}
	perms := map[string]bool{}
	for _, p := range body.Data.Permissions {
		perms[p] = true
	}
	if !perms["menu.dashboard.view"] || !perms["menu.absensi.override"] {
		t.Errorf("permissions missing expected keys: %v", body.Data.Permissions)
	}
	if len(body.Data.Modules) == 0 {
		t.Errorf("modules empty, want at least dashboard + absensi")
	}
}

// TestCapabilities_OldClientIgnoresAddedFields proves clients decoding only
// the existing envelope and fields can continue to read the additive payload.
func TestCapabilities_OldClientIgnoresAddedFields(t *testing.T) {
	h := NewCapabilitiesHandler(
		stubResolver{set: authz.Set{"menu.dashboard.view": true}},
		stubUserFetcher{user: &domain.User{ID: "u1", Role: domain.RoleEmployee, IsActive: true}},
		stubFlagLister{flags: []domain.FeatureFlag{{Key: "beta", Enabled: true}}},
	)
	rec := httptest.NewRecorder()
	capabilitiesRouter(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/capabilities", nil))

	var oldClient struct {
		Data struct {
			Portals []string `json:"portals"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &oldClient); err != nil {
		t.Fatalf("old client decode failed: %v", err)
	}
	if rec.Code != http.StatusOK || len(oldClient.Data.Portals) != 1 || oldClient.Data.Portals[0] != "employee" {
		t.Fatalf("old client response = status %d, data %+v, want 200 with employee portal", rec.Code, oldClient.Data)
	}
}

// TestCapabilities_EmployeePortal checks role-derived portal mapping.
func TestCapabilities_EmployeePortal(t *testing.T) {
	h := NewCapabilitiesHandler(
		stubResolver{set: authz.Set{"menu.dashboard.view": true}},
		stubUserFetcher{user: &domain.User{ID: "u1", Role: domain.RoleEmployee, IsActive: true}},
		stubFlagLister{},
	)

	rec := httptest.NewRecorder()
	capabilitiesRouter(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/capabilities", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Data struct {
			Portals []string `json:"portals"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Data.Portals) != 1 || body.Data.Portals[0] != "employee" {
		t.Errorf("portals = %v, want [employee]", body.Data.Portals)
	}
}

// TestCapabilities_InactiveUser is a guard: inactive users are denied, matching
// the existing /me/permissions behavior.
func TestCapabilities_InactiveUser(t *testing.T) {
	h := NewCapabilitiesHandler(
		stubResolver{set: authz.Set{"menu.dashboard.view": true}},
		stubUserFetcher{user: &domain.User{ID: "u1", Role: domain.RoleEmployee, IsActive: false}},
		stubFlagLister{},
	)

	rec := httptest.NewRecorder()
	capabilitiesRouter(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/capabilities", nil))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}
