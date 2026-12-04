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
