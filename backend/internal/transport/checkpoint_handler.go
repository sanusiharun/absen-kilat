package transport

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/service"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

// CheckpointHandler exposes the employee checkpoint ("lupa absen") endpoints.
type CheckpointHandler struct {
	svc *service.CheckpointService
}

// NewCheckpointHandler constructs the handler.
func NewCheckpointHandler(svc *service.CheckpointService) *CheckpointHandler {
	return &CheckpointHandler{svc: svc}
}

// RegisterRoutes mounts the endpoints (inside the authed group). Both act only
// on the caller's own requests.
func (h *CheckpointHandler) RegisterRoutes(r chi.Router) {
	r.Post("/me/checkpoints", h.submit)
	r.Get("/me/checkpoints", h.mine)
}

// RegisterAdminRoutes mounts the approver endpoints. The router must already
// enforce RequireRole for supervisors/hr/super_admin and Authorize.
func (h *CheckpointHandler) RegisterAdminRoutes(r chi.Router) {
	r.Get("/admin/checkpoints", h.queue)
	r.Post("/admin/checkpoints/{id}", h.decide)
}

func (h *CheckpointHandler) queue(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListForApproval(r.Context(), domain.UserRole(UserRoleFromContext(r.Context())),
		UserIDFromContext(r.Context()), r.URL.Query().Get("status"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writeCheckpoints(w, r, list)
}

type decideCheckpointRequest struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (h *CheckpointHandler) decide(w http.ResponseWriter, r *http.Request) {
	var req decideCheckpointRequest
	if err := decodeJSON(r, &req); err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	role := domain.UserRole(UserRoleFromContext(r.Context()))
	actorID := UserIDFromContext(r.Context())
	id := chi.URLParam(r, "id")

	var c *domain.CheckpointRequest
	var err error
	switch req.Action {
	case "approve":
		c, err = h.svc.Approve(r.Context(), role, actorID, id)
	case "reject":
		c, err = h.svc.Reject(r.Context(), role, actorID, id, req.Reason)
	default:
		httpx.WriteHTTPError(w, httpx.NewHTTPError(http.StatusUnprocessableEntity, "VALIDATION_ERROR",
			"action harus approve atau reject"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"checkpoint": checkpointToResponse(c)})
}

type submitCheckpointRequest struct {
	Date       string `json:"date"`
	CheckInAt  string `json:"check_in_at"`
	CheckOutAt string `json:"check_out_at"`
	Reason     string `json:"reason"`
}

func (h *CheckpointHandler) submit(w http.ResponseWriter, r *http.Request) {
	var req submitCheckpointRequest
	if err := decodeJSON(r, &req); err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	// A missing or malformed time parses to zero, which the service rejects (422).
	checkIn, _ := time.Parse(time.RFC3339, req.CheckInAt)
	checkOut, _ := time.Parse(time.RFC3339, req.CheckOutAt)
	c, err := h.svc.Request(r.Context(), UserIDFromContext(r.Context()), req.Date, checkIn, checkOut, req.Reason)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteCreated(w, map[string]any{"checkpoint": checkpointToResponse(c)})
}

func (h *CheckpointHandler) mine(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListMine(r.Context(), UserIDFromContext(r.Context()))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writeCheckpoints(w, r, list)
}

func writeCheckpoints(w http.ResponseWriter, r *http.Request, list []domain.CheckpointRequest) {
	out := make([]checkpointResponse, 0, len(list))
	for i := range list {
		out = append(out, checkpointToResponse(&list[i]))
	}
	httpx.WriteOK(w, listBody(r, "checkpoints", out))
}

type checkpointResponse struct {
	ID              string     `json:"id"`
	UserID          string     `json:"user_id"`
	UserName        string     `json:"user_name,omitempty"`
	Date            string     `json:"date"`
	CheckInAt       *time.Time `json:"check_in_at,omitempty"`
	CheckOutAt      *time.Time `json:"check_out_at,omitempty"`
	Reason          string     `json:"reason"`
	Status          string     `json:"status"`
	DecidedBy       string     `json:"decided_by,omitempty"`
	DecidedAt       *time.Time `json:"decided_at,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
	AttendanceID    string     `json:"attendance_id,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

func checkpointToResponse(c *domain.CheckpointRequest) checkpointResponse {
	return checkpointResponse{
		ID: c.ID, UserID: c.UserID, UserName: c.UserName, Date: c.Date, CheckInAt: c.CheckInAt, CheckOutAt: c.CheckOutAt,
		Reason: c.Reason, Status: string(c.Status), DecidedBy: c.DecidedBy, DecidedAt: c.DecidedAt,
		RejectionReason: c.RejectionReason, AttendanceID: c.AttendanceID, CreatedAt: c.CreatedAt,
	}
}
