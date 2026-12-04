package transport

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Rentang tidak valid ditolak di ketiga endpoint sebelum service dipanggil
// (svc nil akan panic bila terpanggil).
func TestReportEndpointsRejectInvalidRange(t *testing.T) {
	h := &AdminHandler{}
	for name, handler := range map[string]http.HandlerFunc{
		"reports": h.reports, "trends": h.trends, "users": h.userReports,
	} {
		res := httptest.NewRecorder()
		handler(res, httptest.NewRequest(http.MethodGet, "/?from=2026-05-01&to=2026-06-01", nil))
		if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "maksimum 31 hari") {
			t.Fatalf("%s: status = %d, body = %s", name, res.Code, res.Body)
		}
	}
}

func TestReportPeriodKeepsDays(t *testing.T) {
	for target, want := range map[string]int{"/": 14, "/?days=30": 30, "/?days=90": 90} {
		p, err := reportPeriod(httptest.NewRequest(http.MethodGet, target, nil), 14)
		if err != nil || p.Days != want || !p.To.IsZero() {
			t.Fatalf("%s: period = %+v, err = %v", target, p, err)
		}
	}
}
