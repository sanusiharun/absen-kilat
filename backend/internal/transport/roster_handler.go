package transport

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/service"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

// rosterService is the subset of service.RosterService used by the handler.
type rosterService interface {
	Options(ctx context.Context) (domain.RosterOptions, error)
	AssignRoster(ctx context.Context, in service.RosterInput) ([]domain.ShiftAssignment, error)
	ListRoster(ctx context.Context, shiftID, userID, from, to string) ([]domain.RosterEntry, error)
	DeleteRoster(ctx context.Context, id string) error
}

// RosterHandler exposes the admin roster (bulk shift assignment) endpoints.
type RosterHandler struct {
	svc rosterService
}

// NewRosterHandler creates a RosterHandler.
func NewRosterHandler(svc rosterService) *RosterHandler { return &RosterHandler{svc: svc} }

var rosterRoles = []domain.UserRole{domain.RoleSuperAdmin, domain.RoleHR}

// RegisterAdminRoutes requires the roster role gate and the permission for each method.
// Supervisor roster scope is pending owner confirmation.
func (h *RosterHandler) RegisterAdminRoutes(r chi.Router, users userFetcher, resolver permissionResolver) {
	r.Group(func(r chi.Router) {
		r.Use(RequireRole(users, rosterRoles...))
		r.Use(Authorize(users, resolver))
		h.registerRoutes(r)
	})
}

// registerRoutes mounts the roster routes inside the authorization group.
func (h *RosterHandler) registerRoutes(r chi.Router) {
	r.Get("/admin/roster", h.list)
	r.Get("/admin/roster/options", h.options)
	r.Post("/admin/roster", h.create)
	r.Delete("/admin/roster/{id}", h.delete)
}

type rosterEntryResponse struct {
	ID        string `json:"id"`
	ShiftID   string `json:"shift_id"`
	ShiftCode string `json:"shift_code"`
	ShiftName string `json:"shift_name"`
	UserID    string `json:"user_id"`
	UserName  string `json:"user_name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Source    string `json:"source"`
}

func toRosterEntryResponse(e *domain.RosterEntry) rosterEntryResponse {
	return rosterEntryResponse{
		ID:        e.ID,
		ShiftID:   e.ShiftID,
		ShiftCode: e.ShiftCode,
		ShiftName: e.ShiftName,
		UserID:    e.UserID,
		UserName:  e.UserName,
		StartDate: e.StartDate,
		EndDate:   e.EndDate,
		Source:    e.Source,
	}
}

type assignmentResponse struct {
	ID        string `json:"id"`
	ShiftID   string `json:"shift_id"`
	UserID    string `json:"user_id"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Source    string `json:"source"`
}

func toAssignmentResponse(a *domain.ShiftAssignment) assignmentResponse {
	return assignmentResponse{
		ID:        a.ID,
		ShiftID:   a.ShiftID,
		UserID:    a.UserID,
		StartDate: a.StartDate,
		EndDate:   a.EndDate,
		Source:    a.Source,
	}
}

func (h *RosterHandler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.ListRoster(r.Context(), q.Get("shift_id"), q.Get("user_id"), q.Get("from"), q.Get("to"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]rosterEntryResponse, 0, len(list))
	for i := range list {
		out = append(out, toRosterEntryResponse(&list[i]))
	}
	httpx.WriteOK(w, map[string]any{"roster": out})
}

func (h *RosterHandler) options(w http.ResponseWriter, r *http.Request) {
	options, err := h.svc.Options(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, options)
}

func (h *RosterHandler) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ShiftID   string   `json:"shift_id"`
		UserIDs   []string `json:"user_ids"`
		StartDate string   `json:"start_date"`
		EndDate   string   `json:"end_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	assignments, err := h.svc.AssignRoster(r.Context(), service.RosterInput{
		ShiftID:   body.ShiftID,
		UserIDs:   body.UserIDs,
		StartDate: body.StartDate,
		EndDate:   body.EndDate,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]assignmentResponse, 0, len(assignments))
	for i := range assignments {
		out = append(out, toAssignmentResponse(&assignments[i]))
	}
	httpx.WriteCreated(w, map[string]any{"assignments": out})
}

func (h *RosterHandler) delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteRoster(r.Context(), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"deleted": true})
}
