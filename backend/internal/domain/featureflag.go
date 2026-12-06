package domain

import (
	"context"
	"time"
)

// FeatureFlagKind distinguishes a temporary release flag from a permanent
// operational kill switch or a commercial entitlement (issue #109 §C).
// Permissions (RBAC) are a separate concept and are never stored here.
type FeatureFlagKind string

const (
	FeatureFlagRelease     FeatureFlagKind = "release"
	FeatureFlagOperational FeatureFlagKind = "operational"
	FeatureFlagEntitlement FeatureFlagKind = "entitlement"
)

// FeatureFlag is one row of the typed flag/entitlement model. It is
// distinct from the generic key/value Settings store and from RBAC
// permissions: flags gate behavior, they never grant authorization.
type FeatureFlag struct {
	Key         string
	Enabled     bool
	Kind        FeatureFlagKind
	Description string
	Owner       string
	ExpiresAt   *time.Time
	Revision    int64
	UpdatedAt   time.Time
	UpdatedBy   string
}

// FeatureFlagAuditLog is one append-only change record. Writes to
// feature_flags must always insert a matching audit row in the same
// transaction.
type FeatureFlagAuditLog struct {
	ID        string
	Key       string
	OldValue  *bool // nil on the row's first write
	NewValue  bool
	ActorID   string
	Reason    string
	Revision  int64
	CreatedAt time.Time
}

// Decision is the outcome of evaluating one flag key, per issue #109's
// illustrative FeatureEvaluator contract.
type Decision struct {
	Enabled  bool
	Revision int64
}

// FeatureEvaluator is the read contract consumed by other modules.
// Evaluate never errors on an unknown key: unknown/new flags are disabled
// by default (issue #109 §C, "Unknown flags disabled").
type FeatureEvaluator interface {
	Evaluate(ctx context.Context, key string) (Decision, error)
}

// FeatureFlagRepository persists feature flags and their audit trail.
type FeatureFlagRepository interface {
	// Get returns the flag, or nil, nil if the key has never been set.
	Get(ctx context.Context, key string) (*FeatureFlag, error)
	// Set upserts a flag's enabled state and appends one audit row in the
	// same transaction. kind/description/owner only apply when the row is
	// first created; later calls only change enabled/updated_at/updated_by
	// and bump revision.
	Set(ctx context.Context, key string, enabled bool, kind FeatureFlagKind, actorID, reason string) (*FeatureFlag, error)
}
