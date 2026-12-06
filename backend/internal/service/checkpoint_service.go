package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// DefaultCheckpointMaxBackDays is how many calendar days back a checkpoint may
// be requested when no other limit is configured.
const DefaultCheckpointMaxBackDays = 7

const minCheckpointReason = 10 // characters, after trimming

// CheckpointService implements checkpoint ("lupa absen") requests.
type CheckpointService struct {
	repo        *repo.CheckpointRepository
	users       *repo.UserRepository       // team scoping for approvers
	attendances *repo.AttendanceRepository // approve: tulis/baca baris attendances
	status      *AttendanceService         // approve: hitung on_time/late dari shift
	loc         *time.Location             // zone that defines "day"
	maxBackDays int
	now         func() time.Time
}

// NewCheckpointService constructs a CheckpointService. maxBackDays <= 0 means
// DefaultCheckpointMaxBackDays. attendances/status are used only by Approve
// (issue #30): writing the two attendances rows and reusing the existing
// shift-aware on_time/late calculation instead of re-deriving it.
func NewCheckpointService(r *repo.CheckpointRepository, users *repo.UserRepository,
	attendances *repo.AttendanceRepository, status *AttendanceService,
	loc *time.Location, maxBackDays int) *CheckpointService {
	if maxBackDays <= 0 {
		maxBackDays = DefaultCheckpointMaxBackDays
	}
	return &CheckpointService{repo: r, users: users, attendances: attendances, status: status,
		loc: loc, maxBackDays: maxBackDays, now: time.Now}
}

// ListMine returns the user's own requests, newest date first.
func (s *CheckpointService) ListMine(ctx context.Context, userID string) ([]domain.CheckpointRequest, error) {
	return s.repo.ListByUser(ctx, userID)
}

// Request files a pending checkpoint for one date (YYYY-MM-DD). A second request
// for the same user and date is a conflict, whatever the first one's status.
func (s *CheckpointService) Request(ctx context.Context, userID, date string, checkIn, checkOut time.Time, reason string) (*domain.CheckpointRequest, error) {
	invalid := func(field, message string) (*domain.CheckpointRequest, error) {
		return nil, pkgerrors.Validation(field, message)
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return invalid("date", "format tanggal salah (YYYY-MM-DD)")
	}
	// YYYY-MM-DD strings sort chronologically.
	today := s.now().In(s.loc)
	if date > today.Format(time.DateOnly) {
		return invalid("date", "tanggal tidak boleh di masa depan")
	}
	if date < today.AddDate(0, 0, -s.maxBackDays).Format(time.DateOnly) {
		return invalid("date", fmt.Sprintf("tanggal maksimal mundur %d hari", s.maxBackDays))
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < minCheckpointReason {
		return invalid("reason", fmt.Sprintf("alasan minimal %d karakter", minCheckpointReason))
	}
	if checkIn.IsZero() || checkIn.In(s.loc).Format(time.DateOnly) != date {
		return invalid("check_in", "jam masuk wajib diisi pada tanggal yang diajukan")
	}
	if checkOut.IsZero() || checkOut.In(s.loc).Format(time.DateOnly) != date {
		return invalid("check_out", "jam keluar wajib diisi pada tanggal yang diajukan")
	}
	if !checkIn.Before(checkOut) {
		return invalid("check_out", "jam keluar harus setelah jam masuk")
	}

	in, out := checkIn.UTC(), checkOut.UTC()
	c := &domain.CheckpointRequest{UserID: userID, Date: date, CheckInAt: &in, CheckOutAt: &out, Reason: reason}
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}
