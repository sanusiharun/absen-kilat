package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

// BrandingRepository reads public branding configuration from SQLite.
type BrandingRepository struct {
	db *sql.DB
}

// NewBrandingRepository creates a BrandingRepository backed by the pool.
func NewBrandingRepository(db *sql.DB) *BrandingRepository {
	return &BrandingRepository{db: db}
}

// GetActive returns the first active branding row, or the built-in default
// when no active row exists.
func (r *BrandingRepository) GetActive(ctx context.Context) (*domain.Branding, error) {
	var branding domain.Branding
	var active int
	err := r.db.QueryRowContext(ctx, `
		SELECT id, name, app_name, theme_color, logo_url, active
		FROM system_branding
		WHERE active = 1
		ORDER BY id
		LIMIT 1`).Scan(
		&branding.ID, &branding.Name, &branding.AppName, &branding.ThemeColor, &branding.LogoURL, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return &domain.Branding{
			Name:    "default",
			AppName: "AbsenKilat",
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("repo.BrandingRepository.GetActive: %w", err)
	}
	branding.Active = active != 0
	return &branding, nil
}
