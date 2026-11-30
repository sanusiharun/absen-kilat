package transport

import (
	"context"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

// reminderTimePattern enforces zero-padded 24h "HH:mm" (00:00-23:59). A plain
// time.Parse("15:04", s) check is too lenient — Go accepts single-digit hours
// like "7:15" under that layout, which the contract (strict HH:mm) rejects.
var reminderTimePattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// notificationService is the subset of service.NotificationService used here.
type notificationService interface {
	List(ctx context.Context, userID string) ([]domain.Notification, error)
	UnreadCount(ctx context.Context, userID string) (int, error)
	MarkRead(ctx context.Context, userID, id string) error
	ReminderPreference(ctx context.Context, userID string) (*domain.NotificationPreference, error)
	UpdateReminderPreference(ctx context.Context, userID string, enabled *bool, reminderTime, reminderTimezone *string) (*domain.NotificationPreference, error)
}

// NotificationHandler wires notification endpoints onto an authenticated router.
type NotificationHandler struct {
	svc notificationService
}

// NewNotificationHandler creates a NotificationHandler.
func NewNotificationHandler(svc notificationService) *NotificationHandler {
	return &NotificationHandler{svc: svc}
}

// RegisterRoutes mounts notification routes under an authenticated router.
func (h *NotificationHandler) RegisterRoutes(r chi.Router) {
	r.Get("/notifications", h.list)
	r.Get("/notifications/unread-count", h.unreadCount)
	r.Post("/notifications/{id}/read", h.markRead)
	r.Post("/notifications/read-all", h.markReadAll)
	r.Get("/me/reminder", h.getReminder)
	r.Patch("/me/reminder", h.setReminder)
}

func (h *NotificationHandler) list(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	list, err := h.svc.List(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, notificationListResponse(list))
}

func (h *NotificationHandler) unreadCount(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	count, err := h.svc.UnreadCount(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]int{"unread": count})
}

func (h *NotificationHandler) markRead(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if err := h.svc.MarkRead(r.Context(), userID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]bool{"ok": true})
}

func (h *NotificationHandler) markReadAll(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	if err := h.svc.MarkRead(r.Context(), userID, ""); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]bool{"ok": true})
}

func (h *NotificationHandler) getReminder(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	pref, err := h.svc.ReminderPreference(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, reminderResponse(pref))
}

type setReminderRequest struct {
	ReminderEnabled  *bool   `json:"reminder_enabled"`
	ReminderTime     *string `json:"reminder_time"`
	ReminderTimezone *string `json:"reminder_timezone"`
}

func (h *NotificationHandler) setReminder(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	var req setReminderRequest
	if err := decodeJSON(r, &req); err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if req.ReminderEnabled == nil && req.ReminderTime == nil && req.ReminderTimezone == nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if req.ReminderTime != nil && !validReminderTime(*req.ReminderTime) {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if req.ReminderTimezone != nil && !validReminderTimezone(*req.ReminderTimezone) {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	pref, err := h.svc.UpdateReminderPreference(r.Context(), userID, req.ReminderEnabled, req.ReminderTime, req.ReminderTimezone)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, reminderResponse(pref))
}

// validReminderTime reports whether s is a valid zero-padded "HH:mm" (00:00-23:59) time.
func validReminderTime(s string) bool {
	return reminderTimePattern.MatchString(s)
}

// validReminderTimezone reports whether s is a loadable IANA zone name.
// "" and "Local" are rejected even though time.LoadLocation accepts them,
// since neither identifies a real zone for the client.
func validReminderTimezone(s string) bool {
	if s == "" || s == "Local" {
		return false
	}
	_, err := time.LoadLocation(s)
	return err == nil
}

func reminderResponse(p *domain.NotificationPreference) map[string]any {
	return map[string]any{
		"reminder_enabled":  p.ReminderEnabled,
		"reminder_time":     p.ReminderTime,
		"reminder_timezone": p.ReminderTimezone,
	}
}

// notificationResponse is the wire representation of a notification.
type notificationResponse struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	IsRead    bool   `json:"is_read"`
	CreatedAt string `json:"created_at"`
}

func notificationListResponse(list []domain.Notification) map[string]any {
	out := make([]notificationResponse, 0, len(list))
	for _, n := range list {
		out = append(out, notificationResponse{
			ID:        n.ID,
			Title:     n.Title,
			Body:      n.Body,
			IsRead:    n.IsRead,
			CreatedAt: n.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		})
	}
	return map[string]any{"notifications": out}
}
