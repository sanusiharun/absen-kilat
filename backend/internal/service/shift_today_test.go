package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

func TestShiftTodayReturnsAssignedShift(t *testing.T) {
	svc, _ := shiftFixture("u-shift", dayShift(), true)
	sh, err := svc.ShiftToday(context.Background(), "u-shift", time.Date(2026, 8, 14, 8, 0, 0, 0, wib), wib)
	if err != nil {
		t.Fatalf("ShiftToday: %v", err)
	}
	if sh == nil || sh.ID != "sh-day" {
		t.Fatalf("ShiftToday = %+v, want shift sh-day", sh)
	}
}

func TestShiftTodayNoAssignmentReturnsNilWithoutError(t *testing.T) {
	svc, _ := shiftFixture("u-shift", dayShift(), false)
	sh, err := svc.ShiftToday(context.Background(), "u-shift", time.Date(2026, 8, 14, 8, 0, 0, 0, wib), wib)
	if err != nil {
		t.Fatalf("ShiftToday: %v", err)
	}
	if sh != nil {
		t.Fatalf("ShiftToday = %+v, want nil (no assignment)", sh)
	}
}

func TestShiftTodayNoProviderReturnsNilWithoutError(t *testing.T) {
	repo := &fakeAttendanceRepo{}
	svc := NewAttendanceService(repo, nil, nil, 9, OfficeConfig{}) // no SetShiftProvider
	sh, err := svc.ShiftToday(context.Background(), "u-shift", time.Date(2026, 8, 14, 8, 0, 0, 0, wib), wib)
	if err != nil {
		t.Fatalf("ShiftToday: %v", err)
	}
	if sh != nil {
		t.Fatalf("ShiftToday = %+v, want nil (no provider)", sh)
	}
}

// Repo error must propagate, not be reported as "no shift today" (200 +
// empty schedule) — the bug this test guards against.
func TestShiftTodayPropagatesAssignmentsRepoError(t *testing.T) {
	boom := errors.New("db: connection reset")
	svc, _ := shiftFixture("u-shift", dayShift(), true)
	svc.SetShiftProvider(&fakeShiftProvider{assignErr: boom})

	sh, err := svc.ShiftToday(context.Background(), "u-shift", time.Date(2026, 8, 14, 8, 0, 0, 0, wib), wib)
	if !errors.Is(err, boom) {
		t.Fatalf("ShiftToday err = %v, want %v", err, boom)
	}
	if sh != nil {
		t.Fatalf("ShiftToday shift = %+v, want nil on repo error", sh)
	}
}

// Likewise for a FindShiftByID failure that is not "shift not found".
func TestShiftTodayPropagatesFindShiftRepoError(t *testing.T) {
	boom := errors.New("db: connection reset")
	svc, _ := shiftFixture("u-shift", dayShift(), true)
	svc.SetShiftProvider(&fakeShiftProvider{
		assignments: []domain.ShiftAssignment{{
			ID: "asg-1", ShiftID: "sh-day", UserID: "u-shift",
			StartDate: "2026-08-01", EndDate: "2026-08-31",
		}},
		findErr: boom,
	})

	sh, err := svc.ShiftToday(context.Background(), "u-shift", time.Date(2026, 8, 14, 8, 0, 0, 0, wib), wib)
	if !errors.Is(err, boom) {
		t.Fatalf("ShiftToday err = %v, want %v", err, boom)
	}
	if sh != nil {
		t.Fatalf("ShiftToday shift = %+v, want nil on repo error", sh)
	}
}

// Shift not found (dangling shift_id) stays a normal "no shift" case, not an error.
func TestShiftTodayShiftNotFoundIsNotAnError(t *testing.T) {
	svc, _ := shiftFixture("u-shift", dayShift(), true)
	svc.SetShiftProvider(&fakeShiftProvider{
		assignments: []domain.ShiftAssignment{{
			ID: "asg-1", ShiftID: "missing-shift", UserID: "u-shift",
			StartDate: "2026-08-01", EndDate: "2026-08-31",
		}},
	})

	sh, err := svc.ShiftToday(context.Background(), "u-shift", time.Date(2026, 8, 14, 8, 0, 0, 0, wib), wib)
	if err != nil {
		t.Fatalf("ShiftToday: %v", err)
	}
	if sh != nil {
		t.Fatalf("ShiftToday = %+v, want nil (dangling shift_id)", sh)
	}
}
