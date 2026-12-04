package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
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
	RemindNotCheckedIn(ctx context.Context, now time.Time) (int, error)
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

// RegisterAdminRoutes mounts the admin reminder trigger. The caller is expected
// to guard it with RequireAuth + RequireRole + Authorize.
func (h *NotificationHandler) RegisterAdminRoutes(r chi.Router) {
	r.Post("/admin/attendance/remind", h.remindNotCheckedIn)
}

func (h *NotificationHandler) remindNotCheckedIn(w http.ResponseWriter, r *http.Request) {
	sent, err := h.svc.RemindNotCheckedIn(r.Context(), time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]int{"sent": sent})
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

// setReminderRequest memakai json.RawMessage supaya bisa membedakan:
//   - field TIDAK dikirim (len == 0)      -> jangan ubah nilai lama (patch semantics)
//   - field dikirim sebagai null          -> TIDAK SAH (bukan HH:mm / IANA) -> 400
//   - field dikirim dengan nilai          -> validasi lalu terapkan
//
// Sebelumnya semua field memakai *bool/*string sehingga null dan absen tidak bisa dibedakan
// dan null diterima dengan 200 (temuan review PR #102 putaran 3).
type setReminderRequest struct {
	ReminderEnabled  json.RawMessage `json:"reminder_enabled"`
	ReminderTime     json.RawMessage `json:"reminder_time"`
	ReminderTimezone json.RawMessage `json:"reminder_timezone"`
}

func (h *NotificationHandler) setReminder(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	// Baca limit+1 byte: kalau melebihi batas berarti payload terlalu besar, TOLAK.
	// Versi sebelumnya memotong diam-diam di 4096 byte sehingga sisa body hilang tanpa tanda
	// (review PR #102 putaran 5).
	body, err := io.ReadAll(io.LimitReader(r.Body, maxReminderBodyBytes+1))
	if err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if len(body) > maxReminderBodyBytes {
		// Payload preferensi reminder hanya 3 field; body sebesar ini bukan permintaan sah.
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	// Nama field duplikat membuat validasi bisa dilewati: {"reminder_time":null,"reminder_time":"07:15"}
	// hanya menyisakan nilai terakhir, sehingga null yang eksplisit hilang. Tolak sebagai 400
	// (review PR #102 putaran 4).
	if hasDuplicateJSONKeys(body) {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	var req setReminderRequest
	if err := decodeJSONBytes(body, &req); err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if isExplicitNull(req.ReminderEnabled) || isExplicitNull(req.ReminderTime) || isExplicitNull(req.ReminderTimezone) {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	enabled, err := optionalBool(req.ReminderEnabled)
	if err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	reminderTime, err := optionalString(req.ReminderTime)
	if err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	reminderTimezone, err := optionalString(req.ReminderTimezone)
	if err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if enabled == nil && reminderTime == nil && reminderTimezone == nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if reminderTime != nil && !validReminderTime(*reminderTime) {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if reminderTimezone != nil && !validReminderTimezone(*reminderTimezone) {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	pref, err := h.svc.UpdateReminderPreference(r.Context(), userID, enabled, reminderTime, reminderTimezone)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, reminderResponse(pref))
}

// validReminderTime reports whether s is a valid zero-padded "HH:mm" (00:00-23:59) time.
// maxReminderBodyBytes membatasi body preferensi reminder (payload kecil, 3 field).
const maxReminderBodyBytes = 4 << 10

// decodeJSONBytes menerapkan aturan yang sama dengan decodeJSON (hanya satu nilai JSON,
// tidak ada trailing) tetapi bekerja pada byte yang sudah dibaca, supaya handler bisa
// memeriksa body mentah (mis. nama field duplikat) sebelum unmarshal.
func decodeJSONBytes(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(v); err != nil {
		return err
	}
	// Setelah nilai pertama, HANYA io.EOF yang sah. Memakai Token() menangkap dua-duanya:
	// nilai JSON kedua DAN trailing bytes yang rusak secara sintaks (review putaran 5).
	if _, err := dec.Token(); err != io.EOF {
		return errUnexpectedTrailingJSON
	}
	return nil
}

// hasDuplicateJSONKeys melaporkan apakah object JSON pada body punya nama field duplikat
// di level atas. Duplikat membuat "null eksplisit" tidak terlihat (nilai terakhir menang).
func hasDuplicateJSONKeys(body []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(body))
	tok, err := dec.Token()
	if err != nil {
		return false // biarkan decodeJSONBytes yang melaporkan galat sintaks
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return false
	}
	seen := make(map[string]struct{}, 4)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return false
		}
		key, ok := keyTok.(string)
		if !ok {
			return false
		}
		// encoding/json mencocokkan nama field struct TANPA membedakan huruf besar/kecil,
		// jadi deteksi duplikat juga harus case-insensitive: {"reminder_time":null,"Reminder_Time":"07:15"}
		// tetap mengenai field yang sama (review putaran 5).
		norm := strings.ToLower(key)
		if _, dup := seen[norm]; dup {
			return true
		}
		seen[norm] = struct{}{}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return false
		}
	}
	return false
}

// isExplicitNull melaporkan apakah field DIKIRIM dengan nilai JSON null.
func isExplicitNull(raw json.RawMessage) bool {
	return len(raw) > 0 && string(bytes.TrimSpace(raw)) == "null"
}

// optionalBool mengubah RawMessage menjadi *bool; nil bila field tidak dikirim.
func optionalBool(raw json.RawMessage) (*bool, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// optionalString mengubah RawMessage menjadi *string; nil bila field tidak dikirim.
func optionalString(raw json.RawMessage) (*string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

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
