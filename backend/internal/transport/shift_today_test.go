package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

type fakeShiftTodayService struct {
	shift *domain.Shift
	err   error
}

func (f *fakeShiftTodayService) ShiftToday(_ context.Context, _ string, _ time.Time, _ *time.Location) (*domain.Shift, error) {
	return f.shift, f.err
}

func shiftTodayRequest(userID string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/my/shift/today", nil)
	if userID != "" {
		req = req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, userID))
	}
	return req
}

func TestShiftTodayHandler_NoShiftReturns200WithNullShift(t *testing.T) {
	h := ShiftTodayHandler(&fakeShiftTodayService{})
	rec := httptest.NewRecorder()
	h(rec, shiftTodayRequest("u1"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Data struct {
			Shift *shiftTodaySummary `json:"shift"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Shift != nil {
		t.Fatalf("shift = %+v, want null", body.Data.Shift)
	}
}

// Repo error must NOT surface as 200 + empty schedule.
func TestShiftTodayHandler_RepoErrorDoesNotReturn200(t *testing.T) {
	h := ShiftTodayHandler(&fakeShiftTodayService{err: errors.New("db: connection reset")})
	rec := httptest.NewRecorder()
	h(rec, shiftTodayRequest("u1"))

	if rec.Code == http.StatusOK {
		t.Fatalf("status = 200 with body %q, want an error status on repo failure", rec.Body.String())
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestShiftTodayHandler_Unauthenticated(t *testing.T) {
	h := ShiftTodayHandler(&fakeShiftTodayService{})
	rec := httptest.NewRecorder()
	h(rec, shiftTodayRequest(""))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestShiftTodayHandler_ReturnsShift(t *testing.T) {
	sh := &domain.Shift{Name: "Pagi", StartTime: "08:00", EndTime: "17:00"}
	h := ShiftTodayHandler(&fakeShiftTodayService{shift: sh})
	rec := httptest.NewRecorder()
	h(rec, shiftTodayRequest("u1"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Data struct {
			Shift *shiftTodaySummary `json:"shift"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Shift == nil || body.Data.Shift.Name != "Pagi" {
		t.Fatalf("shift = %+v, want Pagi", body.Data.Shift)
	}
}
