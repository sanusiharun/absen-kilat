package transport

import (
	"context"
	"net/http"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/service"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

type shiftTodayReader interface {
	ShiftToday(ctx context.Context, userID string, now time.Time, loc *time.Location) (*service.ShiftTodayState, error)
}

type shiftTodayResponse struct {
	Name            string `json:"name"`
	StartTime       string `json:"start_time"`
	EndTime         string `json:"end_time"`
	CrossesMidnight bool   `json:"crosses_midnight"`
}

// ShiftTodayHandler serves the authenticated caller's shift.
func ShiftTodayHandler(svc shiftTodayReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := UserIDFromContext(r.Context())
		if userID == "" {
			httpx.WriteHTTPError(w, httpx.ErrUnauthorized)
			return
		}

		state, err := svc.ShiftToday(r.Context(), userID, time.Now(), time.Local)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out := struct {
			Date              string              `json:"date,omitempty"`
			Shift             *shiftTodayResponse `json:"shift"`
			NeedsAction       bool                `json:"needs_action"`
			NeedsActionReason string              `json:"needs_action_reason,omitempty"`
		}{Date: state.Date, NeedsAction: state.NeedsAction, NeedsActionReason: state.NeedsActionReason}
		if state.Shift != nil {
			out.Shift = &shiftTodayResponse{
				Name:            state.Shift.Name,
				StartTime:       state.Shift.StartTime,
				EndTime:         state.Shift.EndTime,
				CrossesMidnight: state.Shift.CrossesMidnight,
			}
		}
		httpx.WriteOK(w, out)
	}
}
