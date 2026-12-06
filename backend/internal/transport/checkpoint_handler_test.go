package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

func TestCheckpointEndpoints(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "checkpoint.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	users := repo.NewUserRepository(pool)
	var ids []string
	for _, email := range []string{"a@example.test", "b@example.test"} {
		u := &domain.User{Name: "Test", Email: email, PasswordHash: "x", Role: domain.RoleEmployee, IsActive: true}
		if err := users.Create(ctx, u); err != nil {
			t.Fatalf("create user: %v", err)
		}
		ids = append(ids, u.ID)
	}
	attendanceRepo := repo.NewAttendanceRepository(pool)
	attendanceSvc := service.NewAttendanceService(attendanceRepo, nil, nil, 17, service.OfficeConfig{})
	h := NewCheckpointHandler(service.NewCheckpointService(repo.NewCheckpointRepository(pool), users,
		attendanceRepo, attendanceSvc, time.UTC, 0))

	call := func(userID, method, path, body string) *httptest.ResponseRecorder {
		r := chi.NewRouter()
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, userID)))
			})
		})
		h.RegisterRoutes(r)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}
	date := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	body := func(reason string) string {
		return fmt.Sprintf(`{"date":%q,"check_in_at":"%sT08:00:00Z","check_out_at":"%sT17:00:00Z","reason":%q}`,
			date, date, date, reason)
	}
	const reason = "lupa menekan tombol absen"

	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"short reason", body("lupa"), http.StatusUnprocessableEntity},
		{"missing times", fmt.Sprintf(`{"date":%q,"reason":%q}`, date, reason), http.StatusUnprocessableEntity},
		{"bad json", `{`, http.StatusBadRequest},
		{"created", body(reason), http.StatusCreated},
		{"duplicate", body(reason), http.StatusConflict},
	} {
		res := call(ids[0], http.MethodPost, "/me/checkpoints", tc.body)
		if res.Code != tc.want {
			t.Fatalf("%s: status=%d body=%s", tc.name, res.Code, res.Body)
		}
		if tc.want == http.StatusCreated && !strings.Contains(res.Body.String(), `"status":"pending"`) {
			t.Fatalf("not pending: %s", res.Body)
		}
	}

	list := func(userID, path string) []checkpointResponse {
		res := call(userID, http.MethodGet, path, "")
		var out struct {
			Data struct {
				Checkpoints []checkpointResponse `json:"checkpoints"`
			} `json:"data"`
		}
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &out) != nil || out.Data.Checkpoints == nil {
			t.Fatalf("list: status=%d body=%s", res.Code, res.Body)
		}
		return out.Data.Checkpoints
	}
	mine := list(ids[0], "/me/checkpoints")
	if len(mine) != 1 || mine[0].UserID != ids[0] {
		t.Fatalf("own list=%+v", mine)
	}
	// Another user sees nothing, even when asking for the owner explicitly.
	if other := list(ids[1], "/me/checkpoints?user_id="+ids[0]); len(other) != 0 {
		t.Fatalf("leaked to other user: %+v", other)
	}
	if res := call(ids[1], http.MethodGet, "/me/checkpoints/"+mine[0].ID, ""); res.Code != http.StatusNotFound {
		t.Fatalf("by id: status=%d", res.Code)
	}
}
