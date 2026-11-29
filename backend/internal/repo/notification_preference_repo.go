package repo

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// notificationPreferenceRow is the GORM model for notification_preferences.
type notificationPreferenceRow struct {
	UserID          string `gorm:"primaryKey;column:user_id"`
	ReminderEnabled int    `gorm:"column:reminder_enabled"`
	UpdatedAt       string `gorm:"column:updated_at"`
}

func (notificationPreferenceRow) TableName() string { return "notification_preferences" }

// NotificationPreferenceRepository is the GORM-backed implementation of
// domain.NotificationPreferenceRepository.
type NotificationPreferenceRepository struct {
	db *gorm.DB
}

// NewNotificationPreferenceRepository creates a GORM-backed
// NotificationPreferenceRepository.
func NewNotificationPreferenceRepository(db *gorm.DB) *NotificationPreferenceRepository {
	return &NotificationPreferenceRepository{db: db}
}

func (r *NotificationPreferenceRepository) Get(ctx context.Context, userID string) (*domain.NotificationPreference, error) {
	var row notificationPreferenceRow
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&row).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return &domain.NotificationPreference{UserID: userID, ReminderEnabled: false}, nil
		}
		return nil, pkgerrors.Internal(err)
	}
	return &domain.NotificationPreference{
		UserID:          row.UserID,
		ReminderEnabled: row.ReminderEnabled == 1,
		UpdatedAt:       parseTime(row.UpdatedAt),
	}, nil
}

func (r *NotificationPreferenceRepository) SetReminderEnabled(ctx context.Context, userID string, enabled bool) error {
	row := notificationPreferenceRow{
		UserID:          userID,
		ReminderEnabled: boolToInt(enabled),
		UpdatedAt:       formatTime(time.Now().UTC()),
	}
	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"reminder_enabled", "updated_at"}),
	}).Create(&row).Error
	if err != nil {
		return pkgerrors.Internal(err)
	}
	return nil
}
