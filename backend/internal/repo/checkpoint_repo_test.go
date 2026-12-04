package repo_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

func TestCheckpointRepository(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "checkpoint.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	// Migration must survive a second run without the schema_migrations guard.
	body, err := os.ReadFile("../db/migrations/025_checkpoint.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.ExecContext(ctx, string(body)); err != nil {
		t.Fatalf("migration is not idempotent: %v", err)
	}

	users := repo.NewUserRepository(pool)
	var ids []string
	for _, email := range []string{"a@example.test", "b@example.test"} {
		u := &domain.User{Name: "Test", Email: email, PasswordHash: "x", Role: domain.RoleEmployee, IsActive: true}
		if err := users.Create(ctx, u); err != nil {
			t.Fatalf("create user: %v", err)
		}
		ids = append(ids, u.ID)
	}
	if _, err := pool.ExecContext(ctx, `INSERT INTO attendances (id, user_id, type, status, occurred_at, created_at)
		VALUES ('att-1', ?, 'check_in', 'on_time', '2026-12-01T01:00:00Z', '2026-12-01T01:00:00Z')`, ids[0]); err != nil {
		t.Fatalf("insert attendance: %v", err)
	}

	cr := repo.NewCheckpointRepository(pool)
	in := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	out, decided := in.Add(8*time.Hour), in.Add(24*time.Hour)
	full := &domain.CheckpointRequest{
		UserID: ids[0], Date: "2026-12-01", CheckInAt: &in, CheckOutAt: &out, Reason: "lupa absen",
		Status: domain.CheckpointRejected, DecidedBy: ids[1], DecidedAt: &decided,
		RejectionReason: "jam tidak sesuai", AttendanceID: "att-1",
	}
	minimal := &domain.CheckpointRequest{UserID: ids[0], Date: "2026-12-02"}
	for _, want := range []*domain.CheckpointRequest{full, minimal} {
		if err := cr.Create(ctx, want); err != nil {
			t.Fatalf("Create: %v", err)
		}
		got, err := cr.FindByID(ctx, want.ID)
		if err != nil {
			t.Fatalf("FindByID: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("round trip:\n got %+v\nwant %+v", got, want)
		}
	}
	if minimal.Status != domain.CheckpointPending {
		t.Errorf("default status = %q", minimal.Status)
	}

	if err := cr.Create(ctx, &domain.CheckpointRequest{UserID: ids[0], Date: "2026-12-01"}); err == nil {
		t.Error("duplicate (user_id, date) accepted")
	}
	if err := cr.Create(ctx, &domain.CheckpointRequest{UserID: ids[1], Date: "2026-12-01"}); err != nil {
		t.Errorf("same date, other user: %v", err)
	}
	if err := cr.Create(ctx, &domain.CheckpointRequest{UserID: ids[1], Date: "2026-12-03", Status: "cancelled"}); err == nil {
		t.Error("unknown status accepted")
	}
}
