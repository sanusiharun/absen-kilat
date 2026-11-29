package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

type shiftTodayFunc func(context.Context, string, time.Time, *time.Location) (*domain.Shift, string)

func (f shiftTodayFunc) ShiftToday(ctx context.Context, userID string, now time.Time, loc *time.Location) (*domain.Shift, string) {
	return f(ctx, userID, now, loc)
}

func TestShiftTodayRoute(t *testing.T) {
	for _, tc := range []struct {
		name       string
		granted    bool
		shift      *domain.Shift
		wantStatus int
	}{
		{"granted", true, &domain.Shift{Name: "Pagi", StartTime: "08:00", EndTime: "17:00"}, http.StatusOK},
		{"no assignment", true, nil, http.StatusOK},
		{"missing permission", false, nil, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			svc := shiftTodayFunc(func(_ context.Context, userID string, _ time.Time, _ *time.Location) (*domain.Shift, string) {
				called = true
				if userID != "u1" {
					t.Fatalf("looked up user %q", userID)
				}
				if tc.shift == nil {
					return nil, ""
				}
				return tc.shift, "2026-08-14"
			})
			r := chi.NewRouter()
			r.Route("/api/v1", func(r chi.Router) {
				r.Use(func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
						next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, "u1")))
					})
				})
				users := stubUserFetcher{user: &domain.User{Role: domain.RoleEmployee, IsActive: true}}
				perms := stubResolver{set: authz.Set{authz.ViewPermission("absensi"): tc.granted}}
				r.With(Authorize(users, perms)).Get("/my/shift/today", ShiftTodayHandler(svc))
			})

			res := do(r, "/api/v1/my/shift/today?user_id=other")
			if res.Code != tc.wantStatus || called != tc.granted {
				t.Fatalf("status=%d called=%v body=%s", res.Code, called, res.Body)
			}
			if !tc.granted {
				return
			}

			var body struct {
				Data struct {
					Date  string          `json:"date"`
					Shift json.RawMessage `json:"shift"`
				} `json:"data"`
			}
			if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.shift == nil {
				if string(body.Data.Shift) != "null" || body.Data.Date != "" {
					t.Fatalf("unexpected response: %s", res.Body)
				}
				return
			}
			var shift shiftTodayResponse
			if err := json.Unmarshal(body.Data.Shift, &shift); err != nil || shift.Name != tc.shift.Name ||
				shift.StartTime != tc.shift.StartTime || shift.EndTime != tc.shift.EndTime || body.Data.Date != "2026-08-14" {
				t.Fatalf("unexpected response: %s", res.Body)
			}
		})
	}
}

func TestShiftTodayWithoutIdentity(t *testing.T) {
	handler := ShiftTodayHandler(shiftTodayFunc(func(context.Context, string, time.Time, *time.Location) (*domain.Shift, string) {
		t.Error("shift service called without identity")
		return nil, ""
	}))
	r := chi.NewRouter()
	users := stubUserFetcher{user: &domain.User{Role: domain.RoleEmployee, IsActive: true}}
	perms := stubResolver{set: authz.Set{authz.ViewPermission("absensi"): true}}
	r.With(RequireAuth(nil), Authorize(users, perms)).Get("/api/v1/my/shift/today", handler)

	for _, tc := range []struct {
		name    string
		handler http.Handler
	}{
		{"route", r},
		{"handler", handler},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if res := do(tc.handler, "/api/v1/my/shift/today?user_id=other"); res.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d body=%s", res.Code, res.Body)
			}
		})
	}
}
