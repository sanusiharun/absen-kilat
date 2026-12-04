package transport

import (
	"net/http"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

// teamAttendance melayani GET /admin/team/attendance?date=&status=.
// Supervisor hanya timnya; super_admin dan hr seluruh perusahaan.
func (h *AdminHandler) teamAttendance(w http.ResponseWriter, r *http.Request) {
	if UserIDFromContext(r.Context()) == "" {
		httpx.WriteHTTPError(w, httpx.ErrUnauthorized)
		return
	}
	q := r.URL.Query()
	rows, err := h.svc.TeamAttendance(r.Context(), reportScope(r), time.Local, q.Get("date"), q.Get("status"))
	if err != nil {
		h.ttpxErr(w, err)
		return
	}
	resp := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{
			"user":            toAdminUserResponse(&row.User),
			"status":          row.Status,
			"scheduled_start": rfc3339OrNil(row.ScheduledStart),
			"delta_minutes":   row.DeltaMinutes,
			"check_in":        teamRecord(row.CheckIn),
			"check_out":       teamRecord(row.CheckOut),
		}
		resp = append(resp, item)
	}
	httpx.WriteOK(w, map[string]any{"attendance": resp})
}

// teamRecord merender satu record absensi (waktu, lokasi, foto); nil → null.
func teamRecord(a *domain.Attendance) map[string]any {
	if a == nil {
		return nil
	}
	return map[string]any{
		"id":              a.ID,
		"occurred_at":     a.OccurredAt.In(time.Local).Format(time.RFC3339),
		"photo_url":       a.PhotoPath,
		"address":         a.Address,
		"latitude":        a.Latitude,
		"longitude":       a.Longitude,
		"location_id":     a.LocationID,
		"approval_status": string(a.ApprovalStatus),
	}
}

func rfc3339OrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(time.RFC3339)
}
