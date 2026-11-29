package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

type shiftTodayFunc func(context.Context, string, time.Time, *time.Location) (*domain.Shift, string, error)

func (f shiftTodayFunc) ShiftToday(ctx context.Context, userID string, now time.Time, loc *time.Location) (*domain.Shift, string, error) {
	return f(ctx, userID, now, loc)
}

// /my/shift/today is self-service: any authenticated employee reads their own
// shift. It must NOT require an admin menu permission (that would 403 every
// ordinary employee, who never holds one).
func TestShiftTodayRoute(t *testing.T) {
	for _, tc := range []struct {
		name  string
		shift *domain.Shift
	}{
		{"with shift", &domain.Shift{Name: "Pagi", StartTime: "08:00", EndTime: "17:00"}},
		{"no assignment", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			svc := shiftTodayFunc(func(_ context.Context, userID string, _ time.Time, _ *time.Location) (*domain.Shift, string, error) {
				called = true
				if userID != "u1" {
					t.Fatalf("looked up user %q", userID)
				}
				if tc.shift == nil {
					return nil, "", nil
				}
				return tc.shift, "2026-08-14", nil
			})
			r := chi.NewRouter()
			r.Route("/api/v1", func(r chi.Router) {
				r.Use(func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
						next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, "u1")))
					})
				})
				r.Get("/my/shift/today", ShiftTodayHandler(svc))
			})

			res := do(r, "/api/v1/my/shift/today")
			if res.Code != http.StatusOK || !called {
				t.Fatalf("status=%d called=%v body=%s", res.Code, called, res.Body)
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

// A repo/service failure must surface as an error response, never a 200
// with an empty schedule (the caller can't tell "no shift" from "DB down").
func TestShiftTodayHandler_ServiceErrorDoesNotReturn200(t *testing.T) {
	svc := shiftTodayFunc(func(context.Context, string, time.Time, *time.Location) (*domain.Shift, string, error) {
		return nil, "", errors.New("db: connection reset")
	})
	handler := ShiftTodayHandler(svc)
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, "u1")))
		})
	})
	r.Get("/my/shift/today", handler)

	res := do(r, "/my/shift/today")
	if res.Code == http.StatusOK {
		t.Fatalf("status = 200 with body %q, want an error status on service failure", res.Body.String())
	}
}

func TestShiftTodayWithoutIdentity(t *testing.T) {
	handler := ShiftTodayHandler(shiftTodayFunc(func(context.Context, string, time.Time, *time.Location) (*domain.Shift, string, error) {
		t.Error("shift service called without identity")
		return nil, "", nil
	}))
	r := chi.NewRouter()
	r.With(RequireAuth(nil)).Get("/api/v1/my/shift/today", handler)

	for _, tc := range []struct {
		name    string
		handler http.Handler
	}{
		{"route", r},
		{"handler", handler},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if res := do(tc.handler, "/api/v1/my/shift/today"); res.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d body=%s", res.Code, res.Body)
			}
		})
	}
}
