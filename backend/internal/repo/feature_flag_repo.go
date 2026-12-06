package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

// FeatureFlagRepository is the SQLite store for feature_flags and its
// append-only feature_flag_audit_logs trail.
type FeatureFlagRepository struct {
	db *sql.DB
}

// NewFeatureFlagRepository builds the repository.
func NewFeatureFlagRepository(db *sql.DB) *FeatureFlagRepository {
	return &FeatureFlagRepository{db: db}
}

// Get returns the flag, or nil, nil if the key has never been set. An
// absent row is not an error: callers (FeatureEvaluator) treat it as
// disabled by default.
func (r *FeatureFlagRepository) Get(ctx context.Context, key string) (*domain.FeatureFlag, error) {
	f, err := scanFeatureFlag(r.db.QueryRowContext(ctx, `
		SELECT key, enabled, kind, description, owner, expires_at, revision, updated_at, updated_by
		FROM feature_flags WHERE key = ?`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("repo.FeatureFlagRepository.Get(%s): %w", key, err)
	}
	return &f, nil
}

// Set upserts the flag's enabled state and appends one audit row in the
// same transaction, bumping revision. kind only takes effect when the row
// is first created.
func (r *FeatureFlagRepository) Set(ctx context.Context, key string, enabled bool, kind domain.FeatureFlagKind, actorID, reason string) (*domain.FeatureFlag, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("repo.FeatureFlagRepository.Set(%s): begin: %w", key, err)
	}
	defer tx.Rollback()

	var oldEnabled sql.NullBool
	err = tx.QueryRowContext(ctx, `SELECT enabled FROM feature_flags WHERE key = ?`, key).Scan(&oldEnabled)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("repo.FeatureFlagRepository.Set(%s): read: %w", key, err)
	}

	now := formatTime(time.Now())
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO feature_flags (key, enabled, kind, description, owner, revision, updated_at, updated_by)
			VALUES (?, ?, ?, '', '', 1, ?, ?)`,
			key, boolToInt(enabled), string(kind), now, actorID); err != nil {
			return nil, fmt.Errorf("repo.FeatureFlagRepository.Set(%s): insert: %w", key, err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE feature_flags SET enabled = ?, revision = revision + 1, updated_at = ?, updated_by = ?
			WHERE key = ?`,
			boolToInt(enabled), now, actorID, key); err != nil {
			return nil, fmt.Errorf("repo.FeatureFlagRepository.Set(%s): update: %w", key, err)
		}
	}

	f, err := scanFeatureFlag(tx.QueryRowContext(ctx, `
		SELECT key, enabled, kind, description, owner, expires_at, revision, updated_at, updated_by
		FROM feature_flags WHERE key = ?`, key))
	if err != nil {
		return nil, fmt.Errorf("repo.FeatureFlagRepository.Set(%s): reread: %w", key, err)
	}

	var oldValue sql.NullBool
	if oldEnabled.Valid {
		oldValue = oldEnabled
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO feature_flag_audit_logs (id, key, old_value, new_value, actor_id, reason, revision, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), key, nullBoolInt(oldValue), boolToInt(enabled), actorID, reason, f.Revision, now); err != nil {
		return nil, fmt.Errorf("repo.FeatureFlagRepository.Set(%s): audit: %w", key, err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("repo.FeatureFlagRepository.Set(%s): commit: %w", key, err)
	}
	return &f, nil
}

// List returns all feature flags ordered by key (AF-03 capabilities endpoint).
// Absent rows simply do not appear; the endpoint treats them as default-off.
func (r *FeatureFlagRepository) List(ctx context.Context) ([]domain.FeatureFlag, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT key, enabled, kind, description, owner, expires_at, revision, updated_at, updated_by
		FROM feature_flags ORDER BY key`)
	if err != nil {
		return nil, fmt.Errorf("repo.FeatureFlagRepository.List: %w", err)
	}
	defer rows.Close()
	out := make([]domain.FeatureFlag, 0)
	for rows.Next() {
		f, err := scanFeatureFlag(rows)
		if err != nil {
			return nil, fmt.Errorf("repo.FeatureFlagRepository.List: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repo.FeatureFlagRepository.List: %w", err)
	}
	return out, nil
}

func nullBoolInt(b sql.NullBool) sql.NullInt64 {
	if !b.Valid {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(boolToInt(b.Bool)), Valid: true}
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanFeatureFlag(row rowScanner) (domain.FeatureFlag, error) {
	var f domain.FeatureFlag
	var enabled int
	var kind, updatedAtStr string
	var expiresAt sql.NullString
	if err := row.Scan(&f.Key, &enabled, &kind, &f.Description, &f.Owner, &expiresAt, &f.Revision, &updatedAtStr, &f.UpdatedBy); err != nil {
		return domain.FeatureFlag{}, err
	}
	f.Enabled = enabled != 0
	f.Kind = domain.FeatureFlagKind(kind)
	f.UpdatedAt = parseTime(updatedAtStr)
	if expiresAt.Valid {
		t := parseTime(expiresAt.String)
		f.ExpiresAt = &t
	}
	return f, nil
}

var _ domain.FeatureFlagRepository = (*FeatureFlagRepository)(nil)
