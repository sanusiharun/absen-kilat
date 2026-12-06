package service

import (
	"context"
	"strings"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// Approver resolution (issue #30): users.manager_id, falling back to any
// supervisor when the requester has no manager; hr/super_admin decide anything.
// Any other role is treated like a supervisor, the narrower scope.
func seesAllCheckpoints(role domain.UserRole) bool {
	return role == domain.RoleHR || role == domain.RoleSuperAdmin
}

// ListForApproval returns the requests the actor may decide; status "" = all.
func (s *CheckpointService) ListForApproval(ctx context.Context, role domain.UserRole, actorID, status string) ([]domain.CheckpointRequest, error) {
	switch domain.CheckpointStatus(status) {
	case "", domain.CheckpointPending, domain.CheckpointApproved, domain.CheckpointRejected:
	default:
		return nil, pkgerrors.Validation("status", "status tidak dikenal")
	}
	var supervisorID *string
	if !seesAllCheckpoints(role) {
		supervisorID = &actorID
	}
	list, err := s.repo.ListForApproval(ctx, status, supervisorID)
	if err != nil {
		return nil, err
	}
	// ponytail: one lookup per row; join users in the repo if the queue grows large.
	for i := range list {
		u, err := s.users.FindByID(ctx, list[i].UserID)
		if err != nil {
			return nil, err
		}
		list[i].UserName = u.Name
	}
	return list, nil
}

// Reject rejects a pending request; a reason is mandatory.
func (s *CheckpointService) Reject(ctx context.Context, role domain.UserRole, actorID, id, reason string) (*domain.CheckpointRequest, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, pkgerrors.Validation("reason", "alasan wajib diisi saat menolak")
	}
	c, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !seesAllCheckpoints(role) {
		owner, err := s.users.FindByID(ctx, c.UserID)
		if err != nil {
			return nil, err
		}
		if c.UserID == actorID || (owner.ManagerID != "" && owner.ManagerID != actorID) {
			return nil, pkgerrors.Forbidden("checkpoint ini bukan milik tim anda")
		}
	}
	if c.Status != domain.CheckpointPending {
		return nil, pkgerrors.ConflictMessage("checkpoint", "status", string(c.Status), "pengajuan sudah diputuskan")
	}
	if err := s.repo.Reject(ctx, id, actorID, reason, s.now().UTC()); err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, id)
}

// Approve accepts a pending request and creates two attendances rows
// (check_in and check_out, source="checkpoint") — the owner-approved shape
// for issue #30. Status (on_time/late) on the check-in row is computed from
// the user's shift/work hours, same as a live check-in; the check-out row is
// always on_time, matching AttendanceService.CheckOut. Any pre-existing
// attendance rows for that date are kept and only marked superseded in
// notes, never deleted or rewritten.
func (s *CheckpointService) Approve(ctx context.Context, role domain.UserRole, actorID, id string) (*domain.CheckpointRequest, error) {
	c, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !seesAllCheckpoints(role) {
		owner, err := s.users.FindByID(ctx, c.UserID)
		if err != nil {
			return nil, err
		}
		if c.UserID == actorID || (owner.ManagerID != "" && owner.ManagerID != actorID) {
			return nil, pkgerrors.Forbidden("checkpoint ini bukan milik tim anda")
		}
	}
	if c.Status != domain.CheckpointPending {
		return nil, pkgerrors.ConflictMessage("checkpoint", "status", string(c.Status), "pengajuan sudah diputuskan")
	}

	at := s.now().UTC()
	existing, err := s.attendances.ListByUserDate(ctx, c.UserID, c.CheckInAt.In(s.loc), s.loc)
	if err != nil {
		return nil, err
	}
	for _, e := range existing {
		if e.Source == domain.SourceCheckpoint {
			continue
		}
		if err := s.attendances.MarkSuperseded(ctx, e.ID, c.ID); err != nil {
			return nil, err
		}
	}

	checkIn := &domain.Attendance{
		UserID:         c.UserID,
		Type:           domain.AttendanceCheckIn,
		Status:         s.status.CheckInStatusAt(ctx, c.UserID, *c.CheckInAt, s.loc),
		Notes:          "checkpoint:" + c.ID,
		Source:         domain.SourceCheckpoint,
		ApprovalStatus: domain.ApprovalApproved,
		ApprovedBy:     actorID,
		ApprovedAt:     &at,
		OccurredAt:     *c.CheckInAt,
	}
	if err := s.attendances.Create(ctx, checkIn); err != nil {
		return nil, err
	}

	checkOut := &domain.Attendance{
		UserID:         c.UserID,
		Type:           domain.AttendanceCheckOut,
		Status:         domain.StatusOnTime, // CHECK migrasi 001: hanya on_time/late
		Notes:          "checkpoint:" + c.ID,
		Source:         domain.SourceCheckpoint,
		ApprovalStatus: domain.ApprovalApproved,
		ApprovedBy:     actorID,
		ApprovedAt:     &at,
		OccurredAt:     *c.CheckOutAt,
	}
	if err := s.attendances.Create(ctx, checkOut); err != nil {
		return nil, err
	}

	if err := s.repo.Approve(ctx, id, actorID, checkIn.ID, at); err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, id)
}
