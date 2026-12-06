package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// CheckpointRepository is the SQLite store of checkpoint requests.
type CheckpointRepository struct {
	db *sql.DB
}

// NewCheckpointRepository builds the repository.
func NewCheckpointRepository(db *sql.DB) *CheckpointRepository {
	return &CheckpointRepository{db: db}
}

// Create inserts a request, generating the id, status and timestamps when empty.
func (r *CheckpointRepository) Create(ctx context.Context, c *domain.CheckpointRequest) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	if c.Status == "" {
		c.Status = domain.CheckpointPending
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO checkpoint_requests (id, user_id, date, check_in_at, check_out_at, reason,
			status, decided_by, decided_at, rejection_reason, attendance_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.UserID, c.Date, nullTime(c.CheckInAt), nullTime(c.CheckOutAt), c.Reason,
		string(c.Status), nullString(c.DecidedBy), nullTime(c.DecidedAt), c.RejectionReason,
		nullString(c.AttendanceID), formatTime(c.CreatedAt), formatTime(c.UpdatedAt))
	if err != nil {
		// Matched exactly: isUniqueViolation also catches FK and CHECK failures.
		if strings.Contains(err.Error(), "UNIQUE constraint failed: checkpoint_requests.user_id") {
			return pkgerrors.ConflictMessage("checkpoint", "date", c.Date,
				"pengajuan checkpoint untuk tanggal ini sudah ada")
		}
		return fmt.Errorf("repo.CheckpointRepository.Create: %w", err)
	}
	return nil
}

const checkpointColumns = `id, user_id, date, check_in_at, check_out_at, reason, status,
	decided_by, decided_at, rejection_reason, attendance_id, created_at, updated_at`

// FindByID returns one request or a not-found error.
func (r *CheckpointRepository) FindByID(ctx context.Context, id string) (*domain.CheckpointRequest, error) {
	c, err := scanCheckpoint(r.db.QueryRowContext(ctx,
		`SELECT `+checkpointColumns+` FROM checkpoint_requests WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, pkgerrors.NotFound("checkpoint", id)
	}
	if err != nil {
		return nil, fmt.Errorf("repo.CheckpointRepository.FindByID: %w", err)
	}
	return &c, nil
}

// ListByUser returns one user's requests, newest date first.
func (r *CheckpointRepository) ListByUser(ctx context.Context, userID string) ([]domain.CheckpointRequest, error) {
	return r.list(ctx, "ListByUser",
		`SELECT `+checkpointColumns+` FROM checkpoint_requests WHERE user_id = ? ORDER BY date DESC`, userID)
}

func (r *CheckpointRepository) list(ctx context.Context, op, query string, args ...any) ([]domain.CheckpointRequest, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("repo.CheckpointRepository.%s: %w", op, err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]domain.CheckpointRequest, 0)
	for rows.Next() {
		c, err := scanCheckpoint(rows)
		if err != nil {
			return nil, fmt.Errorf("repo.CheckpointRepository.%s: %w", op, err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repo.CheckpointRepository.%s: %w", op, err)
	}
	return out, nil
}

// ListForApproval returns requests newest date first; status "" means all. A
// non-nil supervisorID limits rows to what that supervisor may decide: their
// direct reports plus users without a manager, never their own requests.
func (r *CheckpointRepository) ListForApproval(ctx context.Context, status string, supervisorID *string) ([]domain.CheckpointRequest, error) {
	query := `SELECT ` + checkpointColumns + ` FROM checkpoint_requests WHERE (? = '' OR status = ?)`
	args := []any{status, status}
	if supervisorID != nil {
		query += ` AND user_id != ? AND user_id IN
			(SELECT id FROM users WHERE manager_id = ? OR COALESCE(manager_id, '') = '')`
		args = append(args, *supervisorID, *supervisorID)
	}
	return r.list(ctx, "ListForApproval", query+` ORDER BY date DESC, created_at DESC`, args...)
}

// Reject marks a request rejected only while it is still pending, so two
// concurrent decisions cannot both win.
func (r *CheckpointRepository) Reject(ctx context.Context, id, actorID, reason string, at time.Time) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE checkpoint_requests
		SET status = ?, decided_by = ?, decided_at = ?, rejection_reason = ?, updated_at = ?
		WHERE id = ? AND status = ?`,
		string(domain.CheckpointRejected), actorID, formatTime(at), reason, formatTime(at),
		id, string(domain.CheckpointPending))
	if err != nil {
		return fmt.Errorf("repo.CheckpointRepository.Reject: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("repo.CheckpointRepository.Reject: %w", err)
	}
	if n == 0 {
		return pkgerrors.ConflictMessage("checkpoint", "status", "decided", "pengajuan sudah diputuskan")
	}
	return nil
}

// Approve marks a request approved only while it is still pending, linking
// the created attendance (check-in row). Mirrors Reject's guard against two
// concurrent decisions.
func (r *CheckpointRepository) Approve(ctx context.Context, id, actorID, attendanceID string, at time.Time) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE checkpoint_requests
		SET status = ?, decided_by = ?, decided_at = ?, attendance_id = ?, updated_at = ?
		WHERE id = ? AND status = ?`,
		string(domain.CheckpointApproved), actorID, formatTime(at), attendanceID, formatTime(at),
		id, string(domain.CheckpointPending))
	if err != nil {
		return fmt.Errorf("repo.CheckpointRepository.Approve: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("repo.CheckpointRepository.Approve: %w", err)
	}
	if n == 0 {
		return pkgerrors.ConflictMessage("checkpoint", "status", "decided", "pengajuan sudah diputuskan")
	}
	return nil
}

func scanCheckpoint(row interface{ Scan(...any) error }) (domain.CheckpointRequest, error) {
	var c domain.CheckpointRequest
	var status, createdAt, updatedAt string
	var checkIn, checkOut, decidedBy, decidedAt, attendanceID sql.NullString
	if err := row.Scan(&c.ID, &c.UserID, &c.Date, &checkIn, &checkOut, &c.Reason, &status, &decidedBy,
		&decidedAt, &c.RejectionReason, &attendanceID, &createdAt, &updatedAt); err != nil {
		return c, err
	}
	optionalTime := func(s sql.NullString) *time.Time {
		if !s.Valid {
			return nil
		}
		t := parseTime(s.String)
		return &t
	}
	c.CheckInAt, c.CheckOutAt, c.DecidedAt = optionalTime(checkIn), optionalTime(checkOut), optionalTime(decidedAt)
	c.Status = domain.CheckpointStatus(status)
	c.DecidedBy, c.AttendanceID = decidedBy.String, attendanceID.String
	c.CreatedAt, c.UpdatedAt = parseTime(createdAt), parseTime(updatedAt)
	return c, nil
}
