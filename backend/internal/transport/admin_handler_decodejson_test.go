package transport

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// AH1: trailing JSON setelah body valid harus ditolak 400, bukan diterima.
func TestAdminHandler_CreateUserRejectsTrailingJSON(t *testing.T) {
	h := &AdminHandler{svc: struct{ adminService }{}}
	req := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(`{"name":"a","email":"a@x.com","password":"secret12","role":"employee"}{"extra":"junk"}`))
	rec := httptest.NewRecorder()
	h.createUser(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}
