package transport

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// LH1: trailing JSON setelah body valid harus ditolak 400, bukan diterima.
func TestLeaveHandler_ApplyRejectsTrailingJSON(t *testing.T) {
	h := &LeaveHandler{}
	req := httptest.NewRequest(http.MethodPost, "/leave", strings.NewReader(`{"leave_type":"cuti_tahunan"}{"extra":"junk"}`))
	rec := httptest.NewRecorder()
	h.apply(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}
