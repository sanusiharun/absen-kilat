package repo_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

func TestFeatureFlagRepository(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "feature_flags.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	// Migration must survive a second run without the schema_migrations guard.
	body, err := os.ReadFile("../db/migrations/027_feature_flags.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.ExecContext(ctx, string(body)); err != nil {
		t.Fatalf("migration is not idempotent: %v", err)
	}

	r := repo.NewFeatureFlagRepository(pool)

	// Unknown flag: absent, not an error.
	got, err := r.Get(ctx, "dashboard.v2")
	if err != nil {
		t.Fatalf("Get(unknown): %v", err)
	}
	if got != nil {
		t.Fatalf("Get(unknown) = %+v, want nil", got)
	}

	var auditCount int
	countAudit := func() int {
		var n int
		if err := pool.QueryRowContext(ctx, `SELECT COUNT(1) FROM feature_flag_audit_logs WHERE key = ?`, "dashboard.v2").Scan(&n); err != nil {
			t.Fatalf("count audit: %v", err)
		}
		return n
	}
	auditCount = countAudit()
	if auditCount != 0 {
		t.Fatalf("audit rows before any write = %d, want 0", auditCount)
	}

	f, err := r.Set(ctx, "dashboard.v2", true, domain.FeatureFlagRelease, "owner-1", "rollout")
	if err != nil {
		t.Fatalf("Set(create): %v", err)
	}
	if !f.Enabled || f.Revision != 1 || f.Kind != domain.FeatureFlagRelease {
		t.Fatalf("Set(create) = %+v, want enabled revision=1 kind=release", f)
	}
	if n := countAudit(); n != 1 {
		t.Fatalf("audit rows after create = %d, want 1", n)
	}

	got, err = r.Get(ctx, "dashboard.v2")
	if err != nil {
		t.Fatalf("Get(after create): %v", err)
	}
	if got == nil || !got.Enabled || got.Revision != 1 {
		t.Fatalf("Get(after create) = %+v, want enabled revision=1", got)
	}

	f2, err := r.Set(ctx, "dashboard.v2", false, domain.FeatureFlagRelease, "owner-1", "pause")
	if err != nil {
		t.Fatalf("Set(update): %v", err)
	}
	if f2.Enabled || f2.Revision != 2 {
		t.Fatalf("Set(update) = %+v, want disabled revision=2", f2)
	}
	if n := countAudit(); n != 2 {
		t.Fatalf("audit rows after update = %d, want 2", n)
	}

	var oldVal, newVal int
	if err := pool.QueryRowContext(ctx,
		`SELECT old_value, new_value FROM feature_flag_audit_logs WHERE key = ? ORDER BY created_at DESC LIMIT 1`,
		"dashboard.v2").Scan(&oldVal, &newVal); err != nil {
		t.Fatalf("read last audit row: %v", err)
	}
	if oldVal != 1 || newVal != 0 {
		t.Fatalf("last audit row old=%d new=%d, want old=1 new=0", oldVal, newVal)
	}
}
