package repo_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

func TestBrandingRepositoryGetActiveAndFallback(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "branding.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	r := repo.NewBrandingRepository(pool)
	got, err := r.GetActive(ctx)
	if err != nil {
		t.Fatalf("GetActive(default seed): %v", err)
	}
	if got.Name != "default" || got.AppName != "AbsenKilat" || got.ThemeColor != "" || got.LogoURL != "" {
		t.Fatalf("GetActive(default seed) = %+v", got)
	}

	if _, err := pool.ExecContext(ctx, `DELETE FROM system_branding`); err != nil {
		t.Fatal(err)
	}
	got, err = r.GetActive(ctx)
	if err != nil {
		t.Fatalf("GetActive(empty): %v", err)
	}
	if got.Name != "default" || got.AppName != "AbsenKilat" || got.ThemeColor != "" || got.LogoURL != "" {
		t.Fatalf("GetActive(empty) = %+v, want built-in default", got)
	}

	if _, err := pool.ExecContext(ctx, `
		INSERT INTO system_branding (name, app_name, theme_color, logo_url, active)
		VALUES ('inactive', 'Inactive Brand', '#111111', '/inactive.svg', 0)`); err != nil {
		t.Fatal(err)
	}
	got, err = r.GetActive(ctx)
	if err != nil {
		t.Fatalf("GetActive(no active rows): %v", err)
	}
	if got.Name != "default" || got.AppName != "AbsenKilat" {
		t.Fatalf("GetActive(no active rows) = %+v, want built-in default", got)
	}
}
