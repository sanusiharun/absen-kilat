package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

// fakeShiftProvider is an in-memory shiftProvider untuk tes S3.
type fakeShiftProvider struct {
	assignments []domain.ShiftAssignment
	shifts      map[string]domain.Shift
	assignErr   error
	findErr     error
}

func (f *fakeShiftProvider) AssignmentsForUser(_ context.Context, userID, from, to string) ([]domain.ShiftAssignment, error) {
	if f.assignErr != nil {
		return nil, f.assignErr
	}
	var out []domain.ShiftAssignment
	for _, a := range f.assignments {
		if a.UserID == userID && a.StartDate <= to && a.EndDate >= from {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *fakeShiftProvider) FindShiftByID(_ context.Context, id string) (*domain.Shift, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	sh, ok := f.shifts[id]
	if !ok {
		return nil, domain.ErrShiftNotFound
	}
	return &sh, nil
}

// shiftFixture membangun service absensi dengan cutoff legacy 09:00 dan satu
// shift 08:00–17:00 (grace 15 menit) yang ditugaskan ke userID pada 14 Agustus
// 2026.
func shiftFixture(userID string, sh domain.Shift, assign bool) (*AttendanceService, *fakeAttendanceRepo) {
	provider := &fakeShiftProvider{
		shifts: map[string]domain.Shift{sh.ID: sh},
	}
	if assign {
		provider.assignments = []domain.ShiftAssignment{{
			ID: "asg-1", ShiftID: sh.ID, UserID: userID,
			StartDate: "2026-08-01", EndDate: "2026-08-31",
		}}
	}
	repo := &fakeAttendanceRepo{}
	svc := NewAttendanceService(repo, nil, nil, 9, OfficeConfig{}) // cutoff legacy 09:00
	svc.SetShiftProvider(provider)
	return svc, repo
}

func dayShift() domain.Shift {
	return domain.Shift{
		ID: "sh-day", Code: "PAGI", Name: "Pagi",
		StartTime: "08:00", EndTime: "17:00",
		GraceMinutes: 15, Active: true,
	}
}

var wib = time.FixedZone("WIB", 7*3600)

func TestShiftCheckInLateUsesStartPlusGrace(t *testing.T) {
	ctx := context.Background()

	// 08:10 masih dalam grace 15 menit → on_time, meski cutoff legacy 09:00
	// juga akan on_time. Kasus pembeda ada di bawah.
	svc, _ := shiftFixture("u-shift", dayShift(), true)
	att, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-shift", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 8, 10, 0, 0, wib), Location: wib,
	})
	if err != nil {
		t.Fatalf("CheckIn 08:10: %v", err)
	}
	if att.Status != domain.StatusOnTime {
		t.Fatalf("08:10 status = %q, want on_time", att.Status)
	}

	// 08:16 sudah lewat 08:00+15m → late, padahal cutoff legacy 09:00
	// akan menyebutnya on_time. Ini membuktikan shift menang atas cutoff.
	svc2, _ := shiftFixture("u-shift2", dayShift(), true)
	att, err = svc2.CheckIn(ctx, AttendanceInput{
		UserID: "u-shift2", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 8, 16, 0, 0, wib), Location: wib,
	})
	if err != nil {
		t.Fatalf("CheckIn 08:16: %v", err)
	}
	if att.Status != domain.StatusLate {
		t.Fatalf("08:16 status = %q, want late", att.Status)
	}

	// Tepat di batas grace (08:15) masih on_time.
	svc3, _ := shiftFixture("u-shift3", dayShift(), true)
	att, err = svc3.CheckIn(ctx, AttendanceInput{
		UserID: "u-shift3", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 8, 15, 0, 0, wib), Location: wib,
	})
	if err != nil {
		t.Fatalf("CheckIn 08:15: %v", err)
	}
	if att.Status != domain.StatusOnTime {
		t.Fatalf("08:15 status = %q, want on_time", att.Status)
	}
}

func TestShiftCheckOutEarlyLeave(t *testing.T) {
	ctx := context.Background()
	loc := wib

	// Check-in 07:55 lalu check-out 16:30 → sebelum end 17:00 → early_leave.
	svc, _ := shiftFixture("u-early", dayShift(), true)
	_, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-early", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 7, 55, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn: %v", err)
	}
	co, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: "u-early", Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 14, 16, 30, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut: %v", err)
	}
	// Status yang DISIMPAN tetap on_time: CHECK migrasi 001 membatasi
	// ('on_time','late'). Early-leave dibawa sebagai flag turunan.
	if co.Status != domain.StatusOnTime {
		t.Fatalf("check-out 16:30 status tersimpan = %q, want on_time", co.Status)
	}
	if !co.EarlyLeave {
		t.Fatal("check-out 16:30 harus ditandai EarlyLeave (lebih awal dari end_time shift)")
	}

	// Check-out tepat 17:00 bukan early leave.
	svc2, _ := shiftFixture("u-ontime", dayShift(), true)
	_, _ = svc2.CheckIn(ctx, AttendanceInput{
		UserID: "u-ontime", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 7, 55, 0, 0, loc), Location: loc,
	})
	co2, err := svc2.CheckOut(ctx, AttendanceInput{
		UserID: "u-ontime", Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 14, 17, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 17:00: %v", err)
	}
	if co2.Status != domain.StatusOnTime {
		t.Fatalf("check-out 17:00 status = %q, want on_time", co2.Status)
	}
}

func TestShiftFallbackToCutoffWithoutAssignment(t *testing.T) {
	ctx := context.Background()
	loc := wib

	// Shift ada di master data, tetapi TIDAK ditugaskan ke user → CUTOFF_HOUR.
	svc, _ := shiftFixture("u-noasg", dayShift(), false)

	onTime, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-noasg", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 8, 30, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 08:30: %v", err)
	}
	if onTime.Status != domain.StatusOnTime {
		t.Fatalf("fallback 08:30 status = %q, want on_time (cutoff 09:00)", onTime.Status)
	}

	svc2, _ := shiftFixture("u-noasg2", dayShift(), false)
	lateAtt, err := svc2.CheckIn(ctx, AttendanceInput{
		UserID: "u-noasg2", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 9, 30, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 09:30: %v", err)
	}
	if lateAtt.Status != domain.StatusLate {
		t.Fatalf("fallback 09:30 status = %q, want late (cutoff 09:00)", lateAtt.Status)
	}

	// Check-out tanpa shift mempertahankan status lama: on_time.
	co, err := svc2.CheckOut(ctx, AttendanceInput{
		UserID: "u-noasg2", Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 14, 12, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut: %v", err)
	}
	if co.Status != domain.StatusOnTime {
		t.Fatalf("fallback check-out status = %q, want on_time", co.Status)
	}
}

func nightShift() domain.Shift {
	return domain.Shift{
		ID: "sh-night", Code: "MALAM", Name: "Malam",
		StartTime: "22:00", EndTime: "06:00", CrossesMidnight: true,
		GraceMinutes: 15, Active: true,
	}
}

// nightFixture membangun service absensi dengan shift malam 22:00-06:00
// (grace 15 menit) ditugaskan ke userID untuk seluruh Agustus 2026.
func nightFixture(userID string) (*AttendanceService, *fakeAttendanceRepo) {
	return shiftFixture(userID, nightShift(), true)
}

// TestShiftCrossMidnightEarlyArrivalUsesShiftFormula memverifikasi review S4
// #64 temuan #3: check-in yang datang lebih awal (tapi masih dalam
// earlyCheckInWindow sebelum start_time) tetap dinilai dari rumus
// start_time+grace shift malam, BUKAN jatuh ke CUTOFF_HOUR lama — selama
// belum terlambat dari start_time+grace, statusnya on_time.
func TestShiftCrossMidnightEarlyArrivalUsesShiftFormula(t *testing.T) {
	ctx := context.Background()
	loc := wib

	// 21:50, 10 menit sebelum start_time (22:00) — datang awal, bukan telat.
	svc, _ := nightFixture("u-night")
	att, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 21, 50, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn: %v", err)
	}
	if att.Status != domain.StatusOnTime {
		t.Fatalf("cross-midnight check-in 21:50 status = %q, want on_time (datang awal, rumus shift)", att.Status)
	}
}

// TestShiftCrossMidnightFallsBackToCutoff memverifikasi batas earlyCheckInWindow:
// check-in yang jauh lebih awal dari start_time (di luar jendela datang-awal)
// belum dianggap bagian dari sesi malam, jatuh ke CUTOFF_HOUR seperti sebelum S4.
func TestShiftCrossMidnightFallsBackToCutoff(t *testing.T) {
	ctx := context.Background()
	loc := wib

	// 19:00, lebih dari 2 jam sebelum start_time (22:00): di luar
	// earlyCheckInWindow, belum ada sesi malam yang berlaku.
	svc, _ := nightFixture("u-night")
	att, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 19, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn: %v", err)
	}
	if att.Status != domain.StatusLate {
		t.Fatalf("cross-midnight check-in status = %q, want late from CUTOFF_HOUR 09:00", att.Status)
	}
}

// TestShiftCrossMidnightCheckInStatus memverifikasi telat dihitung dari
// start_time + grace shift malam begitu sesi dimulai (S4 #64), bukan lagi
// CUTOFF_HOUR.
func TestShiftCrossMidnightCheckInStatus(t *testing.T) {
	ctx := context.Background()
	loc := wib

	// 22:10 masih dalam grace 15 menit dari start 22:00 → on_time.
	svc, _ := nightFixture("u-night-a")
	att, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night-a", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 10, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 22:10: %v", err)
	}
	if att.Status != domain.StatusOnTime {
		t.Fatalf("22:10 status = %q, want on_time", att.Status)
	}

	// 22:20 sudah lewat 22:00+15m → late, meski CUTOFF_HOUR 09:00 legacy
	// juga akan menyebutnya late (malam hari selalu "lewat" cutoff jam kantor) —
	// jadi ini bukan pembeda; pembeda ada di TestShiftCrossMidnightFallsBackToCutoff
	// (21:50, sebelum shift mulai, tetap pakai cutoff).
	svc2, _ := nightFixture("u-night-b")
	att2, err := svc2.CheckIn(ctx, AttendanceInput{
		UserID: "u-night-b", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 20, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 22:20: %v", err)
	}
	if att2.Status != domain.StatusLate {
		t.Fatalf("22:20 status = %q, want late", att2.Status)
	}
}

// TestShiftCrossMidnightCheckOutPairsWithYesterday adalah invarian utama S4:
// check-in 23:50 dan check-out 07:10 keesokan harinya harus terpasang sebagai
// satu sesi (proposal shift-247-s1s2 §3 aturan 4), bukan ditolak sebagai
// "check-out tanpa check-in".
func TestShiftCrossMidnightCheckOutPairsWithYesterday(t *testing.T) {
	ctx := context.Background()
	loc := wib

	svc, repo := nightFixture("u-night-pair")
	_, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night-pair", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 23, 50, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 23:50: %v", err)
	}

	// Check-out 07:10 keesokan harinya (15 Agustus) → setelah end 06:00, bukan
	// early leave, dan HARUS berhasil (dipasangkan dengan check-in kemarin).
	co, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: "u-night-pair", Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 7, 10, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 07:10 harus berhasil dipasangkan dengan check-in 23:50: %v", err)
	}
	if co.EarlyLeave {
		t.Fatal("check-out 07:10 (setelah end 06:00) tidak boleh early_leave")
	}
	if len(repo.records) != 2 {
		t.Fatalf("records tersimpan = %d, want 2 (check-in + check-out)", len(repo.records))
	}
}

// TestShiftCrossMidnightEarlyLeave memverifikasi review S4 #64 temuan #5:
// ambang early-leave untuk shift lintas tengah malam adalah end_time DIKURANGI
// grace_minutes (proposal §3.3, selaras dengan jalur shift biasa), bukan
// end_time mentah. Shift malam di sini berakhir 06:00 dengan grace 15 menit,
// jadi ambangnya 05:45.
func TestShiftCrossMidnightEarlyLeave(t *testing.T) {
	ctx := context.Background()
	loc := wib

	checkInThenOut := func(userID string, checkOutAt time.Time) *domain.Attendance {
		t.Helper()
		svc, _ := nightFixture(userID)
		if _, err := svc.CheckIn(ctx, AttendanceInput{
			UserID: userID, Type: domain.AttendanceCheckIn,
			Now: time.Date(2026, 8, 14, 22, 5, 0, 0, loc), Location: loc,
		}); err != nil {
			t.Fatalf("CheckIn: %v", err)
		}
		co, err := svc.CheckOut(ctx, AttendanceInput{
			UserID: userID, Type: domain.AttendanceCheckOut,
			Now: checkOutAt, Location: loc,
		})
		if err != nil {
			t.Fatalf("CheckOut %s: %v", checkOutAt, err)
		}
		return co
	}

	// 05:40, sebelum ambang 05:45 → early_leave.
	if co := checkInThenOut("u-night-early", time.Date(2026, 8, 15, 5, 40, 0, 0, loc)); !co.EarlyLeave {
		t.Fatal("check-out 05:40 (sebelum ambang 05:45) harus early_leave")
	}

	// Satu detik sebelum ambang → tetap early_leave.
	if co := checkInThenOut("u-night-early-boundary-before", time.Date(2026, 8, 15, 5, 44, 59, 0, loc)); !co.EarlyLeave {
		t.Fatal("check-out 05:44:59 (sebelum ambang 05:45) harus early_leave")
	}

	// Tepat di ambang 05:45 (end 06:00 - grace 15m) → bukan early_leave.
	if co := checkInThenOut("u-night-ontime-boundary", time.Date(2026, 8, 15, 5, 45, 0, 0, loc)); co.EarlyLeave {
		t.Fatal("check-out 05:45 (tepat di ambang) tidak boleh early_leave")
	}
}

// TestShiftCrossMidnightNoDuplicateCheckInAcrossMidnight memverifikasi
// percobaan check-in kedua pada dini hari (sesi malam masih terbuka, belum
// check-out) ditolak sebagai duplikat — bukan dianggap hari baru.
func TestShiftCrossMidnightNoDuplicateCheckInAcrossMidnight(t *testing.T) {
	ctx := context.Background()
	loc := wib

	svc, _ := nightFixture("u-night-dup")
	_, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night-dup", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 23, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn 23:00: %v", err)
	}
	_, err = svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night-dup", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 15, 2, 0, 0, 0, loc), Location: loc,
	})
	if !errors.Is(err, ErrAlreadyCheckedIn) {
		t.Fatalf("CheckIn 02:00 kedua = %v, want ErrAlreadyCheckedIn", err)
	}
}

// TestShiftCrossMidnightLateCheckoutStillPairs memverifikasi check-out yang
// terlambat (lembur, setelah end_time) tetap terpasang dengan check-in
// kemarin selama masih di dalam buffer windowEnd = end + 2 jam (aturan §2,
// docs/reengineering/features/shift-crossing-session-rule.md) — bukan
// ditolak hanya karena sudah lewat end_time mentah.
func TestShiftCrossMidnightLateCheckoutStillPairs(t *testing.T) {
	ctx := context.Background()
	loc := wib

	svc, _ := nightFixture("u-night-late-co")
	_, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night-late-co", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 0, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn: %v", err)
	}
	// 07:30: 1.5 jam setelah end_time (06:00), masih di dalam buffer 2 jam
	// (§2) → harus tetap terpasang.
	co, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: "u-night-late-co", Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 7, 30, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckOut 07:30 harus tetap terpasang: %v", err)
	}
	if co.EarlyLeave {
		t.Fatal("check-out 07:30 tidak boleh early_leave")
	}
}

// TestShiftCrossMidnightCheckoutOutsideWindowEndRejected adalah kasus baku
// keputusan owner 2026-11-29 (batas keras windowEnd): check-out yang jatuh DI
// LUAR windowEnd (end + 2 jam = 08:00 untuk shift 22:00-06:00) TIDAK boleh
// dipasangkan ke sesi malam, meski sesi itu masih terbuka (belum ada
// check-out). Sesi harus tetap terbuka setelah penolakan — bukan tertutup
// diam-diam dan bukan menyerap baris check-in/check-out tanggal berikutnya.
func TestShiftCrossMidnightCheckoutOutsideWindowEndRejected(t *testing.T) {
	ctx := context.Background()
	loc := wib

	svc, repo := nightFixture("u-night-late-reject")
	if _, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night-late-reject", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 22, 5, 0, 0, loc), Location: loc,
	}); err != nil {
		t.Fatalf("CheckIn 22:05: %v", err)
	}

	// 08:30: di luar windowEnd (08:00) → ditolak sebagai pasangan. Tanpa
	// check-in pada tanggal kalender 15 Agustus sendiri, ini harus muncul
	// sebagai "check-out tanpa check-in", bukan dipasangkan ke sesi semalam.
	if _, err := svc.CheckOut(ctx, AttendanceInput{
		UserID: "u-night-late-reject", Type: domain.AttendanceCheckOut,
		Now: time.Date(2026, 8, 15, 8, 30, 0, 0, loc), Location: loc,
	}); err != ErrCheckOutBeforeCheckIn {
		t.Fatalf("CheckOut 08:30 (di luar windowEnd) = %v, want ErrCheckOutBeforeCheckIn", err)
	}

	// Sesi semalam tetap terbuka: hanya baris check-in yang tersimpan, TIDAK
	// ada baris check-out apa pun — check-out tidak "ditutup diam-diam"
	// dengan cara lain (mis. menyerap baris tanggal berikutnya).
	if len(repo.records) != 1 {
		t.Fatalf("records tersimpan = %d, want 1 (hanya check-in, check-out ditolak)", len(repo.records))
	}
	if repo.records[0].Type != domain.AttendanceCheckIn {
		t.Fatalf("satu-satunya baris tersimpan = %+v, want check_in", repo.records[0])
	}

	// Membaca ulang tanggal anchor (14 Agustus, §1 attendance.date = tanggal
	// mulai shift) harus menampilkan sesi itu bertanda terbuka: check-in
	// tanpa check-out — "ditandai butuh tindakan", bukan hilang begitu saja.
	list14, err := svc.ListByDate(ctx, "u-night-late-reject", time.Date(2026, 8, 14, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 14 Agustus: %v", err)
	}
	if len(list14) != 1 || list14[0].Type != domain.AttendanceCheckIn {
		t.Fatalf("ListByDate 14 Agustus = %+v, want 1 baris check_in (sesi terbuka)", list14)
	}

	// Rule 3: pembacaan tanggal berikutnya (15 Agustus) tidak menampilkan
	// baris sesi malam ini sama sekali.
	list15, err := svc.ListByDate(ctx, "u-night-late-reject", time.Date(2026, 8, 15, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("ListByDate 15 Agustus: %v", err)
	}
	if len(list15) != 0 {
		t.Fatalf("ListByDate 15 Agustus = %d baris, want 0", len(list15))
	}
}

// TestShiftCrossMidnightTodayReflectsOpenNightSession memverifikasi layar
// Home ("Absen Masuk"/"Absen Keluar") tetap melihat sesi malam yang masih
// terbuka meski tanggal kalender sudah berganti.
func TestShiftCrossMidnightTodayReflectsOpenNightSession(t *testing.T) {
	ctx := context.Background()
	loc := wib

	svc, _ := nightFixture("u-night-today")
	_, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-night-today", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 23, 50, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn: %v", err)
	}

	st, err := svc.Today(ctx, "u-night-today", time.Date(2026, 8, 15, 1, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if !st.CheckedIn || st.CheckedOut {
		t.Fatalf("Today 01:00 (keesokan harinya) = %+v, want CheckedIn=true CheckedOut=false", st)
	}
}

func TestShiftProviderErrorFallsBackToCutoff(t *testing.T) {
	ctx := context.Background()
	loc := wib

	provider := &fakeShiftProvider{
		assignErr: errors.New("db down"),
		shifts:    map[string]domain.Shift{},
	}
	svc := NewAttendanceService(&fakeAttendanceRepo{}, nil, nil, 9, OfficeConfig{})
	svc.SetShiftProvider(provider)

	att, err := svc.CheckIn(ctx, AttendanceInput{
		UserID: "u-err", Type: domain.AttendanceCheckIn,
		Now: time.Date(2026, 8, 14, 8, 30, 0, 0, loc), Location: loc,
	})
	if err != nil {
		t.Fatalf("CheckIn should not fail on shift lookup error: %v", err)
	}
	if att.Status != domain.StatusOnTime {
		t.Fatalf("status = %q, want on_time from CUTOFF_HOUR", att.Status)
	}
}

func TestShiftProviderErrorFallsBackAtCutoffBoundary(t *testing.T) {
	provider := &fakeShiftProvider{assignErr: errors.New("db down"), shifts: map[string]domain.Shift{}}
	for _, tc := range []struct {
		name   string
		at     time.Time
		status domain.AttendanceStatus
	}{
		{"exactly cutoff", time.Date(2026, 8, 14, 9, 0, 0, 0, wib), domain.StatusOnTime},
		{"after cutoff", time.Date(2026, 8, 14, 9, 0, 1, 0, wib), domain.StatusLate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewAttendanceService(&fakeAttendanceRepo{}, nil, nil, 9, OfficeConfig{})
			svc.SetShiftProvider(provider)
			attendance, err := svc.CheckIn(context.Background(), AttendanceInput{UserID: tc.name, Now: tc.at, Location: wib})
			if err != nil || attendance.Status != tc.status {
				t.Fatalf("CheckIn = (%+v, %v), want status %q", attendance, err, tc.status)
			}
		})
	}
}
