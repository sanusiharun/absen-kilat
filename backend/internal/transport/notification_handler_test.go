package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"context"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// ---- fake service ----------------------------------------------------------

// fakeReminderService stores one domain.NotificationPreference per user,
// mirroring the real repo's "default when missing" behavior.
type fakeReminderService struct {
	prefs map[string]*domain.NotificationPreference
}

func newFakeReminderService() *fakeReminderService {
	return &fakeReminderService{prefs: map[string]*domain.NotificationPreference{}}
}

func (f *fakeReminderService) List(context.Context, string) ([]domain.Notification, error) {
	return nil, nil
}
func (f *fakeReminderService) UnreadCount(context.Context, string) (int, error) { return 0, nil }
func (f *fakeReminderService) MarkRead(context.Context, string, string) error   { return nil }

func (f *fakeReminderService) RemindNotCheckedIn(context.Context, time.Time) (int, error) {
	return 3, nil
}

func (f *fakeReminderService) ReminderPreference(_ context.Context, userID string) (*domain.NotificationPreference, error) {
	if p, ok := f.prefs[userID]; ok {
		cp := *p
		return &cp, nil
	}
	return &domain.NotificationPreference{
		UserID: userID, ReminderEnabled: false,
		ReminderTime: domain.DefaultReminderTime, ReminderTimezone: domain.DefaultReminderTimezone,
	}, nil
}

func (f *fakeReminderService) UpdateReminderPreference(_ context.Context, userID string, enabled *bool, reminderTime, reminderTimezone *string) (*domain.NotificationPreference, error) {
	cur, err := f.ReminderPreference(context.Background(), userID)
	if err != nil {
		return nil, err
	}
	if enabled != nil {
		cur.ReminderEnabled = *enabled
	}
	if reminderTime != nil {
		cur.ReminderTime = *reminderTime
	}
	if reminderTimezone != nil {
		cur.ReminderTimezone = *reminderTimezone
	}
	f.prefs[userID] = cur
	cp := *cur
	return &cp, nil
}

// ---- fake token parser (so RequireAuth is exercised for real) -------------

// fakeTokenParser maps bearer token values directly to user ids: "user-a" token → "user-a".
type fakeTokenParser struct{}

func (fakeTokenParser) ParseAccessToken(token string) (string, error) {
	if token == "" || strings.Contains(token, "invalid") {
		return "", pkgerrors.Unauthorized("invalid token")
	}
	return token, nil
}

// ---- helpers ---------------------------------------------------------------

func reminderRouter(svc notificationService) http.Handler {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(RequireAuth(fakeTokenParser{}))
		NewNotificationHandler(svc).RegisterRoutes(r)
	})
	return r
}

func doReminder(h http.Handler, method, target, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type reminderBody struct {
	Data struct {
		ReminderEnabled  bool   `json:"reminder_enabled"`
		ReminderTime     string `json:"reminder_time"`
		ReminderTimezone string `json:"reminder_timezone"`
	} `json:"data"`
}

// ---- tests -------------------------------------------------------------

// NH1: GET /me/reminder tanpa Authorization → 401, handler tidak terpanggil.
func TestReminderHandler_GetWithoutAuthReturns401(t *testing.T) {
	rec := doReminder(reminderRouter(newFakeReminderService()), http.MethodGet, "/me/reminder", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (%s)", rec.Code, rec.Body.String())
	}
}

// NH2: PATCH /me/reminder tanpa Authorization → 401.
func TestReminderHandler_PatchWithoutAuthReturns401(t *testing.T) {
	rec := doReminder(reminderRouter(newFakeReminderService()), http.MethodPatch, "/me/reminder", "", `{"reminder_enabled":true}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (%s)", rec.Code, rec.Body.String())
	}
}

// NH3: GET mengembalikan default nonaktif + 08:45 + Asia/Jakarta saat belum pernah di-set.
func TestReminderHandler_GetDefaultWhenUnset(t *testing.T) {
	rec := doReminder(reminderRouter(newFakeReminderService()), http.MethodGet, "/me/reminder", "user-a", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var out reminderBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Data.ReminderEnabled || out.Data.ReminderTime != domain.DefaultReminderTime || out.Data.ReminderTimezone != domain.DefaultReminderTimezone {
		t.Fatalf("default tidak sesuai: %+v", out.Data)
	}
}

// NH4: PATCH milik sendiri lalu GET mengembalikan nilai yang sama (own data round-trip).
func TestReminderHandler_PatchThenGetOwnData(t *testing.T) {
	h := reminderRouter(newFakeReminderService())
	rec := doReminder(h, http.MethodPatch, "/me/reminder", "user-a",
		`{"reminder_enabled":true,"reminder_time":"07:15","reminder_timezone":"Asia/Makassar"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var patched reminderBody
	if err := json.Unmarshal(rec.Body.Bytes(), &patched); err != nil {
		t.Fatalf("decode patch: %v", err)
	}
	if !patched.Data.ReminderEnabled || patched.Data.ReminderTime != "07:15" || patched.Data.ReminderTimezone != "Asia/Makassar" {
		t.Fatalf("hasil PATCH tidak sesuai: %+v", patched.Data)
	}

	rec = doReminder(h, http.MethodGet, "/me/reminder", "user-a", "")
	var got reminderBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if got.Data != patched.Data {
		t.Fatalf("GET setelah PATCH tidak konsisten: %+v vs %+v", got.Data, patched.Data)
	}
}

// NH5: field yang tidak dikirim tidak menghapus nilai lama (patch semantics).
func TestReminderHandler_PatchPreservesUnsentFields(t *testing.T) {
	h := reminderRouter(newFakeReminderService())
	doReminder(h, http.MethodPatch, "/me/reminder", "user-a",
		`{"reminder_enabled":true,"reminder_time":"07:15","reminder_timezone":"Asia/Makassar"}`)

	rec := doReminder(h, http.MethodPatch, "/me/reminder", "user-a", `{"reminder_enabled":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var out reminderBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Data.ReminderEnabled {
		t.Fatal("reminder_enabled seharusnya nonaktif setelah PATCH")
	}
	if out.Data.ReminderTime != "07:15" || out.Data.ReminderTimezone != "Asia/Makassar" {
		t.Fatalf("time/timezone seharusnya tidak berubah: %+v", out.Data)
	}
}

// NH6: dua pengguna berbeda terisolasi — PATCH user-a tidak memengaruhi user-b.
func TestReminderHandler_UsersAreIsolated(t *testing.T) {
	h := reminderRouter(newFakeReminderService())
	doReminder(h, http.MethodPatch, "/me/reminder", "user-a",
		`{"reminder_enabled":true,"reminder_time":"06:00","reminder_timezone":"Asia/Makassar"}`)

	rec := doReminder(h, http.MethodGet, "/me/reminder", "user-b", "")
	var out reminderBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Data.ReminderEnabled || out.Data.ReminderTime != domain.DefaultReminderTime || out.Data.ReminderTimezone != domain.DefaultReminderTimezone {
		t.Fatalf("user-b harus tetap default, dapat: %+v", out.Data)
	}
}

// NH7/NH8: jam/zona tidak valid → 400, tidak diterima diam-diam.
func TestReminderHandler_RejectsInvalidTimeAndTimezone(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"jam format salah", `{"reminder_time":"25:99"}`},
		{"jam bukan HH:mm", `{"reminder_time":"7:15"}`},
		{"zona tidak dikenal", `{"reminder_timezone":"Mars/Olympus"}`},
		{"zona kosong", `{"reminder_timezone":""}`},
		{"body kosong", `{}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := reminderRouter(newFakeReminderService())
			rec := doReminder(h, http.MethodPatch, "/me/reminder", "user-a", c.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
			}
		})
	}
}

// NH9: field yang DIKIRIM sebagai null harus ditolak 400 — null bukan nilai sah untuk
// HH:mm/IANA dan tidak boleh diperlakukan sama dengan "field tidak dikirim".
// Regresi review PR #102 putaran 3: sebelumnya null menghasilkan 200.
func TestReminderHandler_RejectsExplicitNullFields(t *testing.T) {
	cases := []struct{ name, body string }{
		{"enabled null", `{"reminder_enabled":null}`},
		{"jam null", `{"reminder_time":null}`},
		{"zona null", `{"reminder_timezone":null}`},
		{"jam null bersama field valid", `{"reminder_enabled":true,"reminder_time":null}`},
		{"zona null bersama field valid", `{"reminder_enabled":true,"reminder_time":"07:15","reminder_timezone":null}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := reminderRouter(newFakeReminderService())
			rec := doReminder(h, http.MethodPatch, "/me/reminder", "user-a", c.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
			}
		})
	}
}

// NH10: field yang TIDAK dikirim tetap 200 dan tidak menghapus nilai lama (patch semantics),
// supaya perbaikan null tidak merusak perilaku partial update.
func TestReminderHandler_AbsentFieldsKeepPatchSemantics(t *testing.T) {
	h := reminderRouter(newFakeReminderService())
	rec := doReminder(h, http.MethodPatch, "/me/reminder", "user-a", `{"reminder_time":"07:15"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
}

// NH11: nama field duplikat ditolak 400. Tanpa ini, {"reminder_time":null,"reminder_time":"07:15"}
// hanya menyisakan nilai terakhir sehingga null eksplisit lolos validasi (review putaran 4).
func TestReminderHandler_RejectsDuplicateFieldNames(t *testing.T) {
	cases := []struct{ name, body string }{
		{"jam null lalu valid", `{"reminder_time":null,"reminder_time":"07:15"}`},
		{"enabled null lalu valid", `{"reminder_enabled":null,"reminder_enabled":true}`},
		{"zona duplikat", `{"reminder_timezone":"Asia/Jakarta","reminder_timezone":"Asia/Makassar"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := reminderRouter(newFakeReminderService())
			rec := doReminder(h, http.MethodPatch, "/me/reminder", "user-a", c.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
			}
		})
	}
}

// NH12: body melebihi batas ditolak (bukan dipotong diam-diam), duplikat case-insensitive
// ditolak, dan trailing garbage ditolak (review PR #102 putaran 5).
func TestReminderHandler_RejectsOversizeDupeCaseVariantsAndTrailingGarbage(t *testing.T) {
	big := `{"reminder_time":"07:15","pad":"` + strings.Repeat("x", 5000) + `"}`
	cases := []struct{ name, body string }{
		{"body kebesaran", big},
		{"duplikat beda huruf", `{"reminder_time":null,"Reminder_Time":"07:15"}`},
		{"trailing garbage", `{"reminder_time":"07:15"}garbage`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := reminderRouter(newFakeReminderService())
			rec := doReminder(h, http.MethodPatch, "/me/reminder", "user-a", c.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
			}
		})
	}
}
