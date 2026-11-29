package transport

import (
	"context"
	"net/http"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

type shiftTodayReader interface {
	ShiftToday(ctx context.Context, userID string, now time.Time, loc *time.Location) (*domain.Shift, string, error)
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

		shift, date, err := svc.ShiftToday(r.Context(), userID, time.Now(), time.Local)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out := struct {
			Date  string              `json:"date,omitempty"`
			Shift *shiftTodayResponse `json:"shift"`
		}{Date: date}
		if shift != nil {
			out.Shift = &shiftTodayResponse{
				Name:            shift.Name,
				StartTime:       shift.StartTime,
				EndTime:         shift.EndTime,
				CrossesMidnight: shift.CrossesMidnight,
			}
		}
		httpx.WriteOK(w, out)
	}
}
