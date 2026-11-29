package transport

import (
	"context"
	"net/http"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

// shiftTodayService is the subset of service.AttendanceService used here.
type shiftTodayService interface {
	ShiftToday(ctx context.Context, userID string, now time.Time, loc *time.Location) (*domain.Shift, error)
}

type shiftTodaySummary struct {
	Name            string `json:"name"`
	StartTime       string `json:"start_time"`
	EndTime         string `json:"end_time"`
	CrossesMidnight bool   `json:"crosses_midnight"`
}

type shiftTodayResponse struct {
	Shift *shiftTodaySummary `json:"shift"`
}

// ShiftTodayHandler serves the authenticated caller's shift for today
// (GET /my/shift/today). A repo failure propagates as an error response
// instead of a 200 with an empty schedule.
func ShiftTodayHandler(svc shiftTodayService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := UserIDFromContext(r.Context())
		if userID == "" {
			httpx.WriteHTTPError(w, httpx.ErrUnauthorized)
			return
		}

		sh, err := svc.ShiftToday(r.Context(), userID, time.Now(), time.Local)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		out := shiftTodayResponse{}
		if sh != nil {
			out.Shift = &shiftTodaySummary{
				Name:            sh.Name,
				StartTime:       sh.StartTime,
				EndTime:         sh.EndTime,
				CrossesMidnight: sh.CrossesMidnight,
			}
		}
		httpx.WriteOK(w, out)
	}
}
