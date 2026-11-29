package db

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

func TestRosterPermissionsFreshAndUpgrade(t *testing.T) {
	ctx := context.Background()
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			pool, err := Open(ctx, filepath.Join(t.TempDir(), "access.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			access := repo.NewAccessRepository(pool)
			if path == "upgrade" {
				if seeded, err := access.SeedDefaults(ctx); err != nil || !seeded {
					t.Fatalf("SeedDefaults before upgrade = %v, %v", seeded, err)
				}
				// Reconstruct the pre-roster permission state with the seed marker and other grants intact.
				if _, err := pool.ExecContext(ctx, `DELETE FROM role_permissions WHERE permission_key LIKE 'menu.roster.%';
					DELETE FROM schema_migrations WHERE version = '020_seed_roster_permissions.sql';`); err != nil {
					t.Fatal(err)
				}
				if err := migrate(ctx, pool); err != nil {
					t.Fatal(err)
				}
				body, err := migrationsFS.ReadFile("migrations/020_seed_roster_permissions.sql")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := pool.ExecContext(ctx, string(body)); err != nil {
					t.Fatalf("migration is not idempotent: %v", err)
				}
			}
			if seeded, err := access.SeedDefaults(ctx); err != nil || seeded != (path == "fresh") {
				t.Fatalf("SeedDefaults = %v, %v", seeded, err)
			}
			for _, role := range []string{"super_admin", "hr", "supervisor", "employee"} {
				set, err := authz.NewResolver(access).Effective(ctx, "", role)
				if err != nil {
					t.Fatal(err)
				}
				for _, action := range []authz.Action{authz.ActionView, authz.ActionCreate, authz.ActionDelete} {
					if got, want := set.Has(authz.Permission("roster", action)), role == "super_admin" || role == "hr"; got != want {
						t.Errorf("%s %s = %v, want %v", role, action, got, want)
					}
				}
			}
			var count int
			if err := pool.QueryRowContext(ctx, `SELECT COUNT(*) FROM role_permissions WHERE permission_key LIKE 'menu.roster.%'`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 6 {
				t.Errorf("roster grants = %d, want 6", count)
			}
		})
	}
}
