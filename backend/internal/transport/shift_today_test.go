package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

type shiftTodayFunc func(context.Context, string, time.Time, *time.Location) (*service.ShiftTodayState, error)

func (f shiftTodayFunc) ShiftToday(ctx context.Context, userID string, now time.Time, loc *time.Location) (*service.ShiftTodayState, error) {
	return f(ctx, userID, now, loc)
}

func TestShiftTodayRouteRBACAndJSON(t *testing.T) {
	for _, tc := range []struct {
		name    string
		granted bool
		want    int
	}{
		{"granted", true, http.StatusOK}, {"permission denied", false, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			svc := shiftTodayFunc(func(_ context.Context, userID string, _ time.Time, _ *time.Location) (*service.ShiftTodayState, error) {
				called = true
				if userID != "u1" {
					t.Fatalf("user=%q", userID)
				}
				return &service.ShiftTodayState{Shift: &domain.Shift{Name: "Malam", StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true}, Date: "2026-08-14", NeedsAction: true, NeedsActionReason: "open_shift_window_expired"}, nil
			})
			r := chi.NewRouter()
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, "u1")))
				})
			})
			users := stubUserFetcher{user: &domain.User{Role: domain.RoleEmployee, IsActive: true}}
			perms := stubResolver{set: authz.Set{authz.ViewPermission("absensi"): tc.granted}}
			r.With(Authorize(users, perms)).Get("/api/v1/my/shift/today", ShiftTodayHandler(svc))
			res := do(r, "/api/v1/my/shift/today")
			if res.Code != tc.want || called != tc.granted {
				t.Fatalf("status=%d called=%v body=%s", res.Code, called, res.Body)
			}
			if !tc.granted {
				return
			}
			var body struct {
				Data struct {
					NeedsAction bool   `json:"needs_action"`
					Reason      string `json:"needs_action_reason"`
				} `json:"data"`
			}
			if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if !body.Data.NeedsAction || body.Data.Reason != "open_shift_window_expired" {
				t.Fatalf("body=%s", res.Body)
			}
		})
	}
}

func TestShiftTodayRouteUnauthenticated(t *testing.T) {
	called := false
	h := ShiftTodayHandler(shiftTodayFunc(func(context.Context, string, time.Time, *time.Location) (*service.ShiftTodayState, error) {
		called = true
		return nil, nil
	}))
	res := do(h, "/api/v1/my/shift/today")
	if res.Code != http.StatusUnauthorized || called {
		t.Fatalf("status=%d called=%v body=%s", res.Code, called, res.Body)
	}
}

func TestShiftTodayRouteRepoErrorIs500(t *testing.T) {
	h := ShiftTodayHandler(shiftTodayFunc(func(context.Context, string, time.Time, *time.Location) (*service.ShiftTodayState, error) {
		return nil, errors.New("db unavailable")
	}))
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, "u1")))
		})
	})
	r.Get("/my/shift/today", h)
	res := do(r, "/my/shift/today")
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if res.Code != http.StatusInternalServerError || body.Error.Code != "INTERNAL_SERVER_ERROR" {
		t.Fatalf("status=%d body=%s", res.Code, res.Body)
	}
}
