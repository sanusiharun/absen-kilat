package transport

import (
	"context"
	"encoding/csv"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

type exportPageRecorder struct {
	*httptest.ResponseRecorder
	flushedAt  []int
	afterFlush func()
}

func (w *exportPageRecorder) Flush() {
	w.flushedAt = append(w.flushedAt, w.Body.Len())
	w.ResponseRecorder.Flush()
	if w.afterFlush != nil {
		w.afterFlush()
	}
}

func TestReportsExportFlushesEachPage(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "export.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	users := repo.NewUserRepository(pool)
	attendance := repo.NewAttendanceRepository(pool)
	user := &domain.User{Email: "export@test.dev", Name: "Export", PasswordHash: "test", Role: domain.RoleEmployee}
	if err := users.Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 5, 4, 8, 0, 0, 0, time.Local)
	for i := range 501 {
		if err := attendance.Create(ctx, &domain.Attendance{
			UserID: user.ID, Type: domain.AttendanceCheckIn, Status: domain.StatusOnTime,
			OccurredAt: day.Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatal(err)
		}
	}

	handler := NewAdminHandler(service.NewAdminService(users, attendance, nil, nil, ""))
	req := httptest.NewRequest(http.MethodGet, "/admin/reports/export?from=2026-05-04&to=2026-05-04", nil)
	rec := &exportPageRecorder{ResponseRecorder: httptest.NewRecorder()}
	serve := RequestLogger(slog.Default())(http.HandlerFunc(handler.reportsExport))
	serve.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want 200", rec.Code)
	}
	if len(rec.flushedAt) != 2 || rec.flushedAt[1] != rec.Body.Len() {
		t.Fatalf("flush offsets = %v, want two flushes ending at %d", rec.flushedAt, rec.Body.Len())
	}

	for i, want := range []int{501, 1} {
		start := 0
		if i > 0 {
			start = rec.flushedAt[i-1]
		}
		page := rec.Body.String()[start:rec.flushedAt[i]]
		rows, err := csv.NewReader(strings.NewReader(page)).ReadAll()
		if err != nil || len(rows) != want {
			t.Fatalf("page %d: rows = %d, err = %v, want %d rows", i+1, len(rows), err, want)
		}
		if i == 0 && rows[0][0] != "tanggal" {
			t.Fatalf("expected CSV header on first page, got %q", rows[0][0])
		}
		if i == 1 && rows[0][3] != user.Email {
			t.Fatalf("expected attendance record on final page, got %q", rows[0][3])
		}
	}

	t.Run("cancellation after first flush aborts the download", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		rec := &exportPageRecorder{ResponseRecorder: httptest.NewRecorder(), afterFlush: cancel}
		defer func() {
			if got := recover(); got != http.ErrAbortHandler {
				t.Errorf("panic = %v, want http.ErrAbortHandler", got)
			}
			if len(rec.flushedAt) != 1 || rec.Body.Len() != rec.flushedAt[0] {
				t.Errorf("flush offsets = %v, body size = %d, want one complete page", rec.flushedAt, rec.Body.Len())
			}
		}()
		serve.ServeHTTP(rec, req.WithContext(ctx))
	})
}
