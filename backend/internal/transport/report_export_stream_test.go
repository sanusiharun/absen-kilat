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

	t.Run("supervisor scope leaks no rows outside team across multiple pages", func(t *testing.T) {
		ctx := t.Context()
		pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "export-scope.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		users := repo.NewUserRepository(pool)
		attendance := repo.NewAttendanceRepository(pool)

		sup := &domain.User{Email: "sup@test.dev", Name: "Sup", PasswordHash: "test", Role: domain.RoleSupervisor}
		if err := users.Create(ctx, sup); err != nil {
			t.Fatal(err)
		}
		member := &domain.User{Email: "member@test.dev", Name: "Member", PasswordHash: "test", Role: domain.RoleEmployee}
		if err := users.Create(ctx, member); err != nil {
			t.Fatal(err)
		}
		member.ManagerID = sup.ID
		if err := users.Update(ctx, member); err != nil {
			t.Fatal(err)
		}
		outsider := &domain.User{Email: "outsider@test.dev", Name: "Outsider", PasswordHash: "test", Role: domain.RoleEmployee}
		if err := users.Create(ctx, outsider); err != nil {
			t.Fatal(err)
		}

		day := time.Date(2026, 5, 4, 8, 0, 0, 0, time.Local)
		// 510 baris milik tim (lintas dua halaman), plus satu baris di luar tim
		// pada rentang dan hari yang sama untuk membuktikan scope ditegakkan di
		// jalur HTTP, bukan hanya di service.
		for i := range 510 {
			if err := attendance.Create(ctx, &domain.Attendance{
				UserID: member.ID, Type: domain.AttendanceCheckIn, Status: domain.StatusOnTime,
				OccurredAt: day.Add(time.Duration(i) * time.Second),
			}); err != nil {
				t.Fatal(err)
			}
		}
		if err := attendance.Create(ctx, &domain.Attendance{
			UserID: outsider.ID, Type: domain.AttendanceCheckIn, Status: domain.StatusOnTime,
			OccurredAt: day,
		}); err != nil {
			t.Fatal(err)
		}

		handler := NewAdminHandler(service.NewAdminService(users, attendance, nil, nil, ""))
		req := httptest.NewRequest(http.MethodGet, "/admin/reports/export?from=2026-05-04&to=2026-05-04", nil)
		ctxReq := context.WithValue(req.Context(), ctxKeyUserID, sup.ID)
		ctxReq = context.WithValue(ctxReq, ctxKeyUserRole, string(domain.RoleSupervisor))
		req = req.WithContext(ctxReq)
		rec := &exportPageRecorder{ResponseRecorder: httptest.NewRecorder()}
		serve := RequestLogger(slog.Default())(http.HandlerFunc(handler.reportsExport))
		serve.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HTTP status = %d, want 200", rec.Code)
		}
		if len(rec.flushedAt) != 2 {
			t.Fatalf("flush count = %d, want 2 (team data must span two pages)", len(rec.flushedAt))
		}
		recs, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
		if err != nil {
			t.Fatalf("CSV tidak valid: %v", err)
		}
		if len(recs) != 1+510 {
			t.Fatalf("baris CSV = %d, want %d (header + tim saja)", len(recs), 1+510)
		}
		for _, row := range recs[1:] {
			if row[3] != member.Email {
				t.Fatalf("baris di luar tim ikut terekspor lewat HTTP: %q", row[3])
			}
		}
	})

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

// Permintaan di atas plafon baris harus ditolak dengan respons validasi
// sebelum header atau isi CSV dikirim — bukan 200 dengan body yang kemudian
// terputus (ForEachAttendanceExportPage menolak sebelum consume pertama
// dipanggil, jadi handler belum pernah menulis header saat error diterima).
func TestReportsExportRejectsAboveRowCeiling(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "export-ceiling.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	users := repo.NewUserRepository(pool)
	attendance := repo.NewAttendanceRepository(pool)
	user := &domain.User{Email: "ceiling@test.dev", Name: "Ceiling", PasswordHash: "test", Role: domain.RoleEmployee}
	if err := users.Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 5, 4, 8, 0, 0, 0, time.Local)
	for i := range 12 {
		if err := attendance.Create(ctx, &domain.Attendance{
			UserID: user.ID, Type: domain.AttendanceCheckIn, Status: domain.StatusOnTime,
			OccurredAt: day.Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatal(err)
		}
	}

	prev := service.MaxExportRows
	service.MaxExportRows = 10
	t.Cleanup(func() { service.MaxExportRows = prev })

	handler := NewAdminHandler(service.NewAdminService(users, attendance, nil, nil, ""))
	req := httptest.NewRequest(http.MethodGet, "/admin/reports/export?from=2026-05-04&to=2026-05-04", nil)
	rec := httptest.NewRecorder()
	serve := RequestLogger(slog.Default())(http.HandlerFunc(handler.reportsExport))
	serve.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("HTTP status = %d, want %d (validation, bukan 200 CSV parsial)", rec.Code, http.StatusUnprocessableEntity)
	}
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "text/csv") {
		t.Fatalf("Content-Type = %q, header CSV tidak boleh terkirim sebelum validasi lolos", ct)
	}
	if !strings.HasPrefix(rec.Body.String(), "{") {
		t.Fatalf("body harus berupa envelope error JSON, bukan CSV: %q", rec.Body.String())
	}
}
