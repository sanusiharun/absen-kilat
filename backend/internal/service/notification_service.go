// Package service holds the application use cases (business logic).
package service

import (
	"context"
	"time"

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

// RemindNotCheckedIn sends an in-app reminder to everyone who has not checked
// in on now's calendar day (in now's location). Safe to repeat: a user gets at
// most one reminder per day. Returns the number of reminders sent.
func (s *NotificationService) RemindNotCheckedIn(ctx context.Context, now time.Time) (int, error) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return s.repo.RemindNotCheckedIn(ctx, domain.Notification{
		Title: "Pengingat absen",
		Body:  "Anda belum absen masuk hari ini.",
	}, start.UTC(), start.AddDate(0, 0, 1).UTC())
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
	// Delegasi ke repository Patch: satu statement atomik, tanpa baca-tulis ulang.
	// Versi lama melakukan Get lalu Set seluruh kolom sehingga dua PATCH paralel pada
	// field berbeda bisa saling menimpa (temuan review PR #102 putaran 3).
	return s.prefs.Patch(ctx, userID, enabled, reminderTime, reminderTimezone)
}
