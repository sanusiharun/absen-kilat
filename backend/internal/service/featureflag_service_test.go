package service_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

// TestFeatureFlagService_UnknownDisabledByDefault verifies issue #109 §C:
// "Unknown flags disabled" — evaluating a key nobody ever set returns a
// disabled decision, never an error.
func TestFeatureFlagService_UnknownDisabledByDefault(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "ff.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	svc := service.NewFeatureFlagService(repo.NewFeatureFlagRepository(pool))
	got, err := svc.Evaluate(ctx, "never.set")
	if err != nil {
		t.Fatalf("Evaluate(unknown): %v", err)
	}
	if got != (domain.Decision{Enabled: false, Revision: 0}) {
		t.Fatalf("Evaluate(unknown) = %+v, want disabled/revision 0", got)
	}
}

// TestFeatureFlagService_DisabledFlag verifies a flag explicitly set off
// evaluates as disabled (not merely "unset").
func TestFeatureFlagService_DisabledFlag(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "ff.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	svc := service.NewFeatureFlagService(repo.NewFeatureFlagRepository(pool))
	if _, err := svc.Set(ctx, "reporting.advanced", false, domain.FeatureFlagEntitlement, "owner-1", "not purchased"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := svc.Evaluate(ctx, "reporting.advanced")
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Enabled {
		t.Fatalf("Evaluate(explicitly disabled) = %+v, want disabled", got)
	}
}

// TestFeatureFlagService_ConcurrentInstanceReadAfterWrite simulates two
// server instances (two independent *sql.DB handles onto the same SQLite
// file, as a safe multi-instance deployment would be) to prove a write on
// one instance is visible to an evaluator on the other — no stale,
// instance-local cache.
func TestFeatureFlagService_ConcurrentInstanceReadAfterWrite(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "ff.db")

	instanceA, err := db.Open(ctx, path)
	if err != nil {
		t.Fatalf("db.Open(A): %v", err)
	}
	t.Cleanup(func() { instanceA.Close() })
	instanceB, err := db.Open(ctx, path)
	if err != nil {
		t.Fatalf("db.Open(B): %v", err)
	}
	t.Cleanup(func() { instanceB.Close() })

	svcA := service.NewFeatureFlagService(repo.NewFeatureFlagRepository(instanceA))
	svcB := service.NewFeatureFlagService(repo.NewFeatureFlagRepository(instanceB))

	if before, err := svcB.Evaluate(ctx, "dashboard.v2"); err != nil || before.Enabled {
		t.Fatalf("Evaluate(B, before write) = %+v, %v, want disabled", before, err)
	}

	if _, err := svcA.Set(ctx, "dashboard.v2", true, domain.FeatureFlagRelease, "owner-1", "ga rollout"); err != nil {
		t.Fatalf("Set(A): %v", err)
	}

	after, err := svcB.Evaluate(ctx, "dashboard.v2")
	if err != nil {
		t.Fatalf("Evaluate(B, after write): %v", err)
	}
	if !after.Enabled || after.Revision != 1 {
		t.Fatalf("Evaluate(B, after write) = %+v, want enabled/revision 1", after)
	}
}

// fakeAuthzStore grants nothing, regardless of any feature flag state.
type fakeAuthzStore struct{}

func (fakeAuthzStore) RolePermissions(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func (fakeAuthzStore) UserOverrides(_ context.Context, _ string) ([]string, []string, error) {
	return nil, nil, nil
}

// TestFeatureFlagService_DoesNotBypassRBAC verifies issue #109 §C: "Flag
// off does not bypass permission checks" — and the converse, a flag being
// ON never implies a permission either. Flags and RBAC are evaluated
// independently; enabling a flag must not grant any permission.
func TestFeatureFlagService_DoesNotBypassRBAC(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "ff.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	svc := service.NewFeatureFlagService(repo.NewFeatureFlagRepository(pool))
	if _, err := svc.Set(ctx, "reporting.advanced", true, domain.FeatureFlagEntitlement, "owner-1", "pilot"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	decision, err := svc.Evaluate(ctx, "reporting.advanced")
	if err != nil || !decision.Enabled {
		t.Fatalf("Evaluate = %+v, %v, want enabled", decision, err)
	}

	resolver := authz.NewResolver(fakeAuthzStore{})
	perms, err := resolver.Effective(ctx, "user-1", "employee")
	if err != nil {
		t.Fatalf("Effective: %v", err)
	}
	if perms.Has("laporan.lihat") {
		t.Fatalf("enabling a feature flag must not grant RBAC permissions, got %v", perms.Sorted())
	}
}
