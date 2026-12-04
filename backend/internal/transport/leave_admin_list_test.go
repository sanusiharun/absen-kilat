package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

// Daftar cuti untuk approver harus memuat nama dan email pengaju.
func TestLeaveHandler_AdminListsIncludeApplicant(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	users := repo.NewUserRepository(conn)
	leaves := repo.NewLeaveRepository(conn)
	u := &domain.User{Email: "pemohon@example.test", Name: "Pemohon Uji", PasswordHash: "x"}
	if err := users.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := leaves.Create(ctx, &domain.Leave{UserID: u.ID, LeaveType: "annual", StartDate: "2026-01-05", EndDate: "2026-01-06", TotalDays: 2}); err != nil {
		t.Fatal(err)
	}
	svc := service.NewLeaveService(leaves, repo.NewLeaveTypeRepository(conn), users, nil)
	h := NewLeaveHandler(svc, nil, users, nil)

	for name, fn := range map[string]http.HandlerFunc{"all": h.listAll, "pending": h.listPending} {
		rec := httptest.NewRecorder()
		fn(rec, httptest.NewRequest(http.MethodGet, "/admin/leave", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d (%s)", name, rec.Code, rec.Body.String())
		}
		var body struct {
			Data struct {
				Leaves []map[string]any `json:"leaves"`
			} `json:"data"`
			Leaves []map[string]any `json:"leaves"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		got := append(body.Leaves, body.Data.Leaves...)
		if len(got) != 1 || got[0]["user_name"] != u.Name || got[0]["user_email"] != u.Email || got[0]["user_id"] != u.ID {
			t.Fatalf("%s: leaves = %v", name, got)
		}
	}
}

// Daftar admin menerima limit/offset dan melaporkan total sebelum dipotong.
func TestLeaveHandler_AdminListPagination(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	users := repo.NewUserRepository(conn)
	leaves := repo.NewLeaveRepository(conn)
	u := &domain.User{Email: "pemohon@example.test", Name: "Pemohon Uji", PasswordHash: "x"}
	if err := users.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2026-01-05", "2026-02-05", "2026-03-05"} {
		if err := leaves.Create(ctx, &domain.Leave{UserID: u.ID, LeaveType: "annual", StartDate: day, EndDate: day, TotalDays: 1}); err != nil {
			t.Fatal(err)
		}
	}
	h := NewLeaveHandler(service.NewLeaveService(leaves, repo.NewLeaveTypeRepository(conn), users, nil), nil, users, nil)

	for query, want := range map[string]int{"": 3, "?limit=2": 2, "?limit=2&offset=2": 1, "?limit=2&offset=9": 0} {
		rec := httptest.NewRecorder()
		h.listAll(rec, httptest.NewRequest(http.MethodGet, "/admin/leave"+query, nil))
		var body struct {
			Data struct {
				Leaves []map[string]any `json:"leaves"`
				Total  int              `json:"total"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || len(body.Data.Leaves) != want || body.Data.Total != 3 {
			t.Fatalf("%q: status %d, %d baris, total %d (%s)", query, rec.Code, len(body.Data.Leaves), body.Data.Total, rec.Body.String())
		}
	}
}
