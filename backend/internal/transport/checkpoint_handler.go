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
	out := make([]checkpointResponse, 0, len(list))
	for i := range list {
		out = append(out, checkpointToResponse(&list[i]))
	}
	httpx.WriteOK(w, map[string]any{"checkpoints": out})
}

type checkpointResponse struct {
	ID              string     `json:"id"`
	UserID          string     `json:"user_id"`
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
		ID: c.ID, UserID: c.UserID, Date: c.Date, CheckInAt: c.CheckInAt, CheckOutAt: c.CheckOutAt,
		Reason: c.Reason, Status: string(c.Status), DecidedBy: c.DecidedBy, DecidedAt: c.DecidedAt,
		RejectionReason: c.RejectionReason, AttendanceID: c.AttendanceID, CreatedAt: c.CreatedAt,
	}
}
