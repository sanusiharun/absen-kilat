package service

import (
	"context"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

// BrandingService provides the public branding read operation.
type BrandingService struct {
	repo *repo.BrandingRepository
}

// NewBrandingService creates a BrandingService.
func NewBrandingService(r *repo.BrandingRepository) *BrandingService {
	return &BrandingService{repo: r}
}

// GetActive returns the active branding configuration.
func (s *BrandingService) GetActive(ctx context.Context) (*domain.Branding, error) {
	return s.repo.GetActive(ctx)
}
