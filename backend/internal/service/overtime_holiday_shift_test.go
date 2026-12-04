package service

import (
	"context"
	"testing"
)

// Keputusan owner 2026-11-27 (shift-scheduling.md §8.4): shift pada hari libur
// dihitung lembur penuh. Klaim yang mencakup seluruh jam shift tidak boleh
// dikurangi jam jadwal.
func TestSubmitOvertimeOnHolidayShiftCountsFullRange(t *testing.T) {
	svc := NewOvertimeService(&fakeOvertimeRepo{})
	claim, err := svc.Submit(context.Background(), SubmitInput{
		UserID: "u1",
		// 2026-08-15 adalah Sabtu; shift 08:00-20:00.
		StartAt: "2026-08-15T08:00:00+07:00",
		EndAt:   "2026-08-15T20:00:00+07:00",
	})
	if err != nil {
		t.Fatal(err)
	}
	if claim.Minutes != 12*60 || claim.WorkDate != "2026-08-15" {
		t.Fatalf("minutes = %d, work_date = %s; want 720, 2026-08-15", claim.Minutes, claim.WorkDate)
	}
}
