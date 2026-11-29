package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// rosterStore is the subset of the shift repository used by RosterService.
type rosterStore interface {
	RosterOptions(ctx context.Context) (domain.RosterOptions, error)
	FindShiftByID(ctx context.Context, id string) (*domain.Shift, error)
	CreateAssignments(ctx context.Context, assignments []domain.ShiftAssignment) error
	ListAssignments(ctx context.Context, shiftID, userID, from, to string) ([]domain.RosterEntry, error)
	DeleteAssignmentAt(ctx context.Context, id string, now time.Time) error
}

// RosterService assigns shifts to employees over a date range (EPIC #60 S5).
// Like ShiftService, it deliberately does not enforce an overlap/conflict
// rule: that business rule is still unapproved by the owner (see the comment
// on domain.ShiftRepository), so guessing it would be inventing a rule.
type RosterService struct {
	shifts rosterStore
	users  UserLookup
	now    func() time.Time
}

// NewRosterService creates a RosterService.
func NewRosterService(shifts rosterStore, users UserLookup) *RosterService {
	return &RosterService{shifts: shifts, users: users, now: time.Now}
}

// RosterInput carries one bulk roster assignment: one shift, one date range,
// many employees.
type RosterInput struct {
	ShiftID   string
	UserIDs   []string
	StartDate string
	EndDate   string
}

// AssignRoster validates the input then creates one ShiftAssignment per
// employee. Every user is checked to exist BEFORE any row is written, so a
// bad user_id in the batch never leaves a partial roster behind.
func (s *RosterService) AssignRoster(ctx context.Context, in RosterInput) ([]domain.ShiftAssignment, error) {
	shiftID := strings.TrimSpace(in.ShiftID)
	if shiftID == "" {
		return nil, pkgerrors.Validation("shift_id", "wajib dipilih")
	}
	if _, err := s.shifts.FindShiftByID(ctx, shiftID); err != nil {
		if errors.Is(err, domain.ErrShiftNotFound) {
			return nil, pkgerrors.NotFound("shift", shiftID)
		}
		return nil, err
	}

	start, end, err := validateDateRange(in.StartDate, in.EndDate)
	if err != nil {
		return nil, err
	}
	if start == "" {
		return nil, pkgerrors.Validation("start_date", "wajib diisi")
	}
	if end == "" {
		return nil, pkgerrors.Validation("end_date", "wajib diisi")
	}

	userIDs := dedupeNonEmpty(in.UserIDs)
	if len(userIDs) == 0 {
		return nil, pkgerrors.Validation("user_ids", "minimal satu pegawai")
	}
	for _, uid := range userIDs {
		if _, err := s.users.FindByID(ctx, uid); err != nil {
			return nil, pkgerrors.Validation("user_ids", fmt.Sprintf("user %s tidak ditemukan", uid))
		}
	}

	out := make([]domain.ShiftAssignment, 0, len(userIDs))
	for _, uid := range userIDs {
		out = append(out, domain.ShiftAssignment{ShiftID: shiftID, UserID: uid, StartDate: start, EndDate: end})
	}
	if err := s.shifts.CreateAssignments(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListRoster returns roster entries filtered by shift/user and overlapping
// [from, to] when given.
func (s *RosterService) ListRoster(ctx context.Context, shiftID, userID, from, to string) ([]domain.RosterEntry, error) {
	return s.shifts.ListAssignments(ctx, shiftID, userID, from, to)
}

// Options returns selectors for the roster assignment form.
func (s *RosterService) Options(ctx context.Context) (domain.RosterOptions, error) {
	return s.shifts.RosterOptions(ctx)
}

// DeleteRoster removes one roster assignment (unassign).
func (s *RosterService) DeleteRoster(ctx context.Context, id string) error {
	if err := s.shifts.DeleteAssignmentAt(ctx, id, s.now()); err != nil {
		if errors.Is(err, domain.ErrAssignmentNotFound) {
			return pkgerrors.NotFound("roster", id)
		}
		if errors.Is(err, domain.ErrAssignmentSessionOpen) {
			return pkgerrors.ConflictMessage("roster", "id", id, err.Error())
		}
		return err
	}
	return nil
}

// dedupeNonEmpty trims and deduplicates ids, preserving first-seen order.
func dedupeNonEmpty(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
