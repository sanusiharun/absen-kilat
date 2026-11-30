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
	UserID           string `gorm:"primaryKey;column:user_id"`
	ReminderEnabled  int    `gorm:"column:reminder_enabled"`
	ReminderTime     string `gorm:"column:reminder_time"`
	ReminderTimezone string `gorm:"column:reminder_timezone"`
	UpdatedAt        string `gorm:"column:updated_at"`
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
			return &domain.NotificationPreference{
				UserID:           userID,
				ReminderEnabled:  false,
				ReminderTime:     domain.DefaultReminderTime,
				ReminderTimezone: domain.DefaultReminderTimezone,
			}, nil
		}
		return nil, pkgerrors.Internal(err)
	}
	return &domain.NotificationPreference{
		UserID:           row.UserID,
		ReminderEnabled:  row.ReminderEnabled == 1,
		ReminderTime:     row.ReminderTime,
		ReminderTimezone: row.ReminderTimezone,
		UpdatedAt:        parseTime(row.UpdatedAt),
	}, nil
}

// Patch menerapkan partial update secara ATOMIK dalam satu statement.
// Kolom yang tidak dikirim (nil) dipertahankan: pada INSERT dipakai DEFAULT, pada
// ON CONFLICT dipakai COALESCE(?, kolom_lama). Dengan begitu dua PATCH paralel untuk
// field berbeda tidak saling menimpa (tidak ada read-modify-write).
func (r *NotificationPreferenceRepository) Patch(ctx context.Context, userID string, enabled *bool, reminderTime, reminderTimezone *string) (*domain.NotificationPreference, error) {
	var enabledArg, enabledUpd any
	if enabled != nil {
		enabledArg = boolToInt(*enabled)
		enabledUpd = boolToInt(*enabled)
	}
	var timeArg, tzArg any
	if reminderTime != nil {
		timeArg = *reminderTime
	}
	if reminderTimezone != nil {
		tzArg = *reminderTimezone
	}
	const stmt = `INSERT INTO notification_preferences
        (user_id, reminder_enabled, reminder_time, reminder_timezone, updated_at)
      VALUES (?, COALESCE(?, 0), COALESCE(?, ?), COALESCE(?, ?), ?)
      ON CONFLICT(user_id) DO UPDATE SET
        reminder_enabled  = COALESCE(?, notification_preferences.reminder_enabled),
        reminder_time     = COALESCE(?, notification_preferences.reminder_time),
        reminder_timezone = COALESCE(?, notification_preferences.reminder_timezone),
        updated_at        = excluded.updated_at`
	err := r.db.WithContext(ctx).Exec(stmt,
		userID,
		enabledArg, timeArg, domain.DefaultReminderTime, tzArg, domain.DefaultReminderTimezone,
		formatTime(time.Now().UTC()),
		enabledUpd, timeArg, tzArg).Error
	if err != nil {
		return nil, pkgerrors.Internal(err)
	}
	return r.Get(ctx, userID)
}

func (r *NotificationPreferenceRepository) Set(ctx context.Context, userID string, pref domain.NotificationPreference) error {
	row := notificationPreferenceRow{
		UserID:           userID,
		ReminderEnabled:  boolToInt(pref.ReminderEnabled),
		ReminderTime:     pref.ReminderTime,
		ReminderTimezone: pref.ReminderTimezone,
		UpdatedAt:        formatTime(time.Now().UTC()),
	}
	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"reminder_enabled", "reminder_time", "reminder_timezone", "updated_at"}),
	}).Create(&row).Error
	if err != nil {
		return pkgerrors.Internal(err)
	}
	return nil
}
