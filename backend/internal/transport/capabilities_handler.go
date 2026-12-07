package transport

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

// capabilitiesResolver is the read contract for the caller's effective
// permissions (satisfied by *authz.Resolver).
type capabilitiesResolver interface {
	Effective(ctx context.Context, userID, role string) (authz.Set, error)
}

// flagLister is the feature-flag read contract the capabilities endpoint
// needs (satisfied by *service.FeatureFlagService).
type flagLister interface {
	List(ctx context.Context) ([]domain.FeatureFlag, error)
}

// CapabilitiesHandler exposes the authenticated caller's capabilities —
// portals, viewable modules, effective permissions, and feature-flag state
// (AF-03, issue #173). Read-only; RBAC is still enforced server-side on every
// action, so the UI never becomes the security boundary.
type CapabilitiesHandler struct {
	resolver capabilitiesResolver
	users    userFetcher
	flags    flagLister
}

// NewCapabilitiesHandler wires the handler.
func NewCapabilitiesHandler(resolver capabilitiesResolver, users userFetcher, flags flagLister) *CapabilitiesHandler {
	return &CapabilitiesHandler{resolver: resolver, users: users, flags: flags}
}

// RegisterRoutes mounts the capabilities endpoint for authenticated users.
func (h *CapabilitiesHandler) RegisterRoutes(r chi.Router) {
	r.Get("/system/capabilities", h.capabilities)
}

// capabilityModule is one navigation module the caller may view.
type capabilityModule struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Href    string   `json:"href"`
	Actions []string `json:"actions"`
}

func (h *CapabilitiesHandler) capabilities(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	if userID == "" {
		httpx.WriteHTTPError(w, httpx.ErrUnauthorized)
		return
	}
	u, err := h.users.Get(r.Context(), userID)
	if err != nil || u == nil || !u.IsActive {
		httpx.WriteHTTPError(w, httpx.ErrForbidden)
		return
	}
	set, err := h.resolver.Effective(r.Context(), userID, string(u.Role))
	if err != nil {
		httpx.WriteHTTPError(w, httpx.NewHTTPError(http.StatusInternalServerError, "INTERNAL", "internal error"))
		return
	}

	// Modules the caller may view, in navigation order.
	modules := make([]capabilityModule, 0, len(authz.Menus()))
	for _, m := range authz.Menus() {
		if m.Key == "roster" && !roleIn(u.Role, rosterRoles) {
			continue
		}
		if !set.Has(authz.Permission(m.Key, authz.ActionView)) {
			continue
		}
		actions := make([]string, 0, len(m.Actions))
		for _, a := range m.Actions {
			if set.Has(authz.Permission(m.Key, a)) {
				actions = append(actions, string(a))
			}
		}
		modules = append(modules, capabilityModule{Key: m.Key, Label: m.Label, Href: m.Href, Actions: actions})
	}

	// Feature flags: unknown/never-set flags are absent and default off.
	flags, err := h.flags.List(r.Context())
	if err != nil {
		httpx.WriteHTTPError(w, httpx.NewHTTPError(http.StatusInternalServerError, "INTERNAL", "internal error"))
		return
	}
	features := make(map[string]bool, len(flags))
	maintenance := false
	for _, f := range flags {
		features[f.Key] = f.Enabled
		if f.Key == "maintenance" && f.Enabled {
			maintenance = true
		}
	}

	httpx.WriteOK(w, map[string]any{
		"portals":     portalsFor(u.Role),
		"modules":     modules,
		"permissions": set.Sorted(),
		"features":    features,
		"maintenance": maintenance,
	})
}

// portalsFor maps a role to the portals it may enter. Admin roles get the
// admin web portal; everyone else gets the employee portal.
func portalsFor(role domain.UserRole) []string {
	switch role {
	case domain.RoleSuperAdmin, domain.RoleHR:
		return []string{"admin"}
	default:
		return []string{"employee"}
	}
}
