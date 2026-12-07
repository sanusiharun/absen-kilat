package service

import (
	"context"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

// FeatureFlagService evaluates and manages typed feature flags
// (release/operational/entitlement, issue #109 §C). It is distinct from
// SettingsService and never grants authorization: RBAC permission checks
// happen independently, before and after any flag evaluation.
type FeatureFlagService struct {
	repo *repo.FeatureFlagRepository
}

// NewFeatureFlagService creates a FeatureFlagService.
func NewFeatureFlagService(repo *repo.FeatureFlagRepository) *FeatureFlagService {
	return &FeatureFlagService{repo: repo}
}

// Evaluate implements domain.FeatureEvaluator. A key that was never set is
// not an error: it is simply disabled (default-off for unknown/new flags).
func (s *FeatureFlagService) Evaluate(ctx context.Context, key string) (domain.Decision, error) {
	f, err := s.repo.Get(ctx, key)
	if err != nil {
		return domain.Decision{}, err
	}
	if f == nil {
		return domain.Decision{Enabled: false, Revision: 0}, nil
	}
	return domain.Decision{Enabled: f.Enabled, Revision: f.Revision}, nil
}

// Set creates or updates one flag's enabled state, recording the actor and
// reason in the audit trail. actorID/reason are operator-supplied; there is
// no customer self-service write path (owner decision 6a, architecture
// foundation digest).
func (s *FeatureFlagService) Set(ctx context.Context, key string, enabled bool, kind domain.FeatureFlagKind, actorID, reason string) (*domain.FeatureFlag, error) {
	return s.repo.Set(ctx, key, enabled, kind, actorID, reason)
}

// List returns all feature flags (AF-03 capabilities endpoint).
func (s *FeatureFlagService) List(ctx context.Context) ([]domain.FeatureFlag, error) {
	return s.repo.List(ctx)
}

var _ domain.FeatureEvaluator = (*FeatureFlagService)(nil)
