// Package service holds the application use cases (business logic).
package service

import (
	"context"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

// NotificationService handles the Notifications feature.
type NotificationService struct {
	repo  domain.NotificationRepository
	prefs domain.NotificationPreferenceRepository
}

// NewNotificationService creates a NotificationService.
func NewNotificationService(repo domain.NotificationRepository, prefs domain.NotificationPreferenceRepository) *NotificationService {
	return &NotificationService{repo: repo, prefs: prefs}
}

// List returns a user's notifications, newest first.
func (s *NotificationService) List(ctx context.Context, userID string) ([]domain.Notification, error) {
	return s.repo.ListByUser(ctx, userID)
}

// UnreadCount returns how many notifications a user has not read.
func (s *NotificationService) UnreadCount(ctx context.Context, userID string) (int, error) {
	return s.repo.UnreadCount(ctx, userID)
}

// MarkRead marks a single notification (id != "") or all of a user's
// notifications (id == "") as read.
func (s *NotificationService) MarkRead(ctx context.Context, userID, id string) error {
	return s.repo.MarkRead(ctx, userID, id)
}

// Create adds a notification for a user (e.g. on check-in). Returns the new
// notification with its generated id/timestamp.
func (s *NotificationService) Create(ctx context.Context, userID, title, body string) (*domain.Notification, error) {
	n := &domain.Notification{
		UserID: userID,
		Title:  title,
		Body:   body,
	}
	if err := s.repo.Create(ctx, n); err != nil {
		return nil, err
	}
	return n, nil
}

// ReminderPreference returns a user's attendance reminder preference
// (default disabled, DefaultReminderTime, DefaultReminderTimezone).
func (s *NotificationService) ReminderPreference(ctx context.Context, userID string) (*domain.NotificationPreference, error) {
	return s.prefs.Get(ctx, userID)
}

// UpdateReminderPreference applies a partial update (PATCH semantics): a nil
// field leaves the stored value unchanged. Callers (transport) are
// responsible for validating reminderTime/reminderTimezone before calling
// this, since invalid input must map to HTTP 400, not a generic service error.
func (s *NotificationService) UpdateReminderPreference(ctx context.Context, userID string, enabled *bool, reminderTime, reminderTimezone *string) (*domain.NotificationPreference, error) {
	current, err := s.prefs.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	next := *current
	if enabled != nil {
		next.ReminderEnabled = *enabled
	}
	if reminderTime != nil {
		next.ReminderTime = *reminderTime
	}
	if reminderTimezone != nil {
		next.ReminderTimezone = *reminderTimezone
	}
	if err := s.prefs.Set(ctx, userID, next); err != nil {
		return nil, err
	}
	return &next, nil
}
