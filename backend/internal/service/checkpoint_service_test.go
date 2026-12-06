package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

var checkpointLoc = time.FixedZone("WIB", 7*3600)

// newCheckpointEnv returns a service whose clock is 2026-12-10 00:30 local
// (still 2026-12-09 in UTC) and one user id.
func newCheckpointEnv(t *testing.T, maxBackDays int) (*CheckpointService, string) {
	t.Helper()
	pool, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "checkpoint.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	u := addUser(t, repo.NewUserRepository(pool), "cp@example.test", domain.RoleEmployee)
	attendanceRepo := repo.NewAttendanceRepository(pool)
	attendanceSvc := NewAttendanceService(attendanceRepo, nil, nil, 17, OfficeConfig{})
	svc := NewCheckpointService(repo.NewCheckpointRepository(pool), repo.NewUserRepository(pool),
		attendanceRepo, attendanceSvc, checkpointLoc, maxBackDays)
	svc.now = func() time.Time { return time.Date(2026, 12, 10, 0, 30, 0, 0, checkpointLoc) }
	return svc, u.ID
}

func checkpointAt(day, hour int) time.Time {
	return time.Date(2026, 12, day, hour, 0, 0, 0, checkpointLoc)
}

func requestDay(svc *CheckpointService, userID, date string, day int, reason string) (*domain.CheckpointRequest, error) {
	return svc.Request(context.Background(), userID, date, checkpointAt(day, 9), checkpointAt(day, 17), reason)
}

const goodReason = "lupa absen di lokasi"

func wantValidation(t *testing.T, err error, field string) {
	t.Helper()
	var v *pkgerrors.ErrValidation
	if !errors.As(err, &v) || v.Field != field {
		t.Errorf("err = %v, want validation on %q", err, field)
	}
}

func TestCheckpointRequestAccepted(t *testing.T) {
	svc, uid := newCheckpointEnv(t, 0)
	// 07:00 local is the previous day in UTC: the day rule must use local time.
	c, err := svc.Request(context.Background(), uid, "2026-12-09",
		checkpointAt(9, 6).UTC(), checkpointAt(9, 17).UTC(), "  "+goodReason+"  ")
	if err != nil {
		t.Fatal(err)
	}
	if c.ID == "" || c.Status != domain.CheckpointPending || c.Reason != goodReason {
		t.Errorf("got %+v", c)
	}
}

func TestCheckpointDuplicateSameDate(t *testing.T) {
	for _, status := range []domain.CheckpointStatus{domain.CheckpointPending, domain.CheckpointApproved, domain.CheckpointRejected} {
		svc, uid := newCheckpointEnv(t, 0)
		if err := svc.repo.Create(context.Background(), &domain.CheckpointRequest{UserID: uid, Date: "2026-12-09", Status: status}); err != nil {
			t.Fatal(err)
		}
		_, err := requestDay(svc, uid, "2026-12-09", 9, goodReason)
		var c *pkgerrors.ErrConflict
		if !errors.As(err, &c) {
			t.Errorf("%s: err = %v, want conflict", status, err)
		}
	}
	// A different constraint failure must not be reported as a duplicate.
	svc, _ := newCheckpointEnv(t, 0)
	_, err := requestDay(svc, "no-such-user", "2026-12-09", 9, goodReason)
	var c *pkgerrors.ErrConflict
	if err == nil || errors.As(err, &c) {
		t.Errorf("unknown user: err = %v, want non-conflict error", err)
	}
}

func TestCheckpointTooOld(t *testing.T) {
	svc, uid := newCheckpointEnv(t, 0) // default 7
	if _, err := requestDay(svc, uid, "2026-12-03", 3, goodReason); err != nil {
		t.Errorf("7 days back: %v", err)
	}
	_, err := requestDay(svc, uid, "2026-12-02", 2, goodReason)
	wantValidation(t, err, "date")

	svc, uid = newCheckpointEnv(t, 1)
	_, err = requestDay(svc, uid, "2026-12-08", 8, goodReason)
	wantValidation(t, err, "date")
}

func TestCheckpointFutureDate(t *testing.T) {
	svc, uid := newCheckpointEnv(t, 0)
	_, err := requestDay(svc, uid, "2026-12-11", 11, goodReason)
	wantValidation(t, err, "date")
	_, err = requestDay(svc, uid, "11-12-2026", 11, goodReason)
	wantValidation(t, err, "date")
}

func TestCheckpointReasonRequired(t *testing.T) {
	svc, uid := newCheckpointEnv(t, 0)
	for _, reason := range []string{"", "123456789", "   123456789   ", "ééééééééé"} {
		_, err := requestDay(svc, uid, "2026-12-09", 9, reason)
		wantValidation(t, err, "reason")
	}
	if _, err := requestDay(svc, uid, "2026-12-09", 9, "1234567890"); err != nil {
		t.Errorf("10 characters: %v", err)
	}
}

func TestCheckpointTimeOrder(t *testing.T) {
	svc, uid := newCheckpointEnv(t, 0)
	for name, tc := range map[string]struct {
		in, out time.Time
		field   string
	}{
		"equal":            {checkpointAt(9, 9), checkpointAt(9, 9), "check_out"},
		"reversed":         {checkpointAt(9, 17), checkpointAt(9, 9), "check_out"},
		"in on other day":  {checkpointAt(8, 9), checkpointAt(9, 17), "check_in"},
		"out on other day": {checkpointAt(9, 22), checkpointAt(10, 6), "check_out"},
		"missing in":       {time.Time{}, checkpointAt(9, 17), "check_in"},
		"missing out":      {checkpointAt(9, 9), time.Time{}, "check_out"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svc.Request(context.Background(), uid, "2026-12-09", tc.in, tc.out, goodReason)
			wantValidation(t, err, tc.field)
		})
	}
}
