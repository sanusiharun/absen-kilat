package service

import (
	"context"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// ErrCheckOutBeforeCheckIn is returned when a user tries to check out
// without having checked in first.
var ErrCheckOutBeforeCheckIn = pkgerrors.Validation("type", "check out requires a check in first")

// ErrAlreadyCheckedIn is returned when a check-in already exists today.
var ErrAlreadyCheckedIn = pkgerrors.Validation("type", "already checked in today")

// ErrAlreadyCheckedOut is returned when a check-out already exists today.
var ErrAlreadyCheckedOut = pkgerrors.Validation("type", "already checked out today")

// ErrPhotoRequired is returned when the photo policy demands a photo and
// none was uploaded (outside the radius or at a field location).
var ErrPhotoRequired = pkgerrors.Validation("photo", "foto wajib untuk lokasi ini")

// validationLocationID is returned when the submitted location_id does not
// match an active location.
var validationLocationID = pkgerrors.Validation("location_id", "lokasi tidak ditemukan atau tidak aktif")

// AttendanceInput carries the fields needed to record an attendance.
type AttendanceInput struct {
	UserID     string
	Type       domain.AttendanceType
	PhotoPath  string
	Latitude   *float64
	Longitude  *float64
	Address    string
	Notes      string
	Device     string
	IPAddress  string
	LocationID string // "absen dimana": id of the selected location ("" = auto/nearest)
	Now        time.Time
	Location   *time.Location
}

// settingsProvider exposes the system settings needed by the attendance
// photo policy (satisfied by *SettingsService).
type settingsProvider interface {
	Get(ctx context.Context) (*domain.Settings, error)
}

// shiftProvider adalah bagian repo shift yang dibutuhkan absensi: penugasan
// pegawai pada suatu tanggal dan definisi shift-nya. *repo.ShiftRepository
// memenuhinya. May be nil → seluruh perhitungan memakai CUTOFF_HOUR lama.
type shiftProvider interface {
	AssignmentsForUser(ctx context.Context, userID, from, to string) ([]domain.ShiftAssignment, error)
	FindShiftByID(ctx context.Context, id string) (*domain.Shift, error)
}

// AttendanceService implements attendance business logic.
type AttendanceService struct {
	repo       domain.AttendanceRepository
	locations  domain.LocationRepository // may be nil → legacy office fallback
	settings   settingsProvider          // may be nil → photo policy "radius"
	cutoffHour int                       // local hour after which check-ins are "late"
	office     OfficeConfig              // legacy geofence fallback
	shifts     shiftProvider             // may be nil → legacy CUTOFF_HOUR only
}

// NewAttendanceService creates an AttendanceService. locations and settings
// may be nil: locations falls back to the legacy office point, settings
// falls back to the "radius" photo policy.
func NewAttendanceService(repo domain.AttendanceRepository, locations domain.LocationRepository, settings settingsProvider, cutoffHour int, office OfficeConfig) *AttendanceService {
	return &AttendanceService{
		repo:       repo,
		locations:  locations,
		settings:   settings,
		cutoffHour: cutoffHour,
		office:     office,
	}
}

// SetShiftProvider memasang sumber shift untuk perhitungan telat/early-leave.
// Metode ini aditif agar signature konstruktor lama (dan pemanggilnya) tetap.
// Tanpa provider, absensi memakai CUTOFF_HOUR seperti sebelumnya.
func (s *AttendanceService) SetShiftProvider(p shiftProvider) { s.shifts = p }

// CheckIn records a check-in for the user. The second check-in of the same
// day is rejected. Attendance outside the geofence radius is NO LONGER
// rejected: the photo becomes mandatory and the record lands in
// approval_status='pending' for admin/supervisor approval. Inside the
// radius with a photo at an office/client location it is auto-approved.
func (s *AttendanceService) CheckIn(ctx context.Context, in AttendanceInput) (*domain.Attendance, error) {
	now, loc := resolveNow(in)
	date := now.In(loc)
	list, err := s.repo.ListByUserDate(ctx, in.UserID, date, loc)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.Type == domain.AttendanceCheckIn {
			return nil, ErrAlreadyCheckedIn
		}
	}

	geo, err := s.checkGeofence(ctx, in)
	if err != nil {
		return nil, err
	}
	if s.photoRequired(ctx, geo) && in.PhotoPath == "" {
		return nil, ErrPhotoRequired
	}

	a := &domain.Attendance{
		UserID:         in.UserID,
		Type:           domain.AttendanceCheckIn,
		Status:         s.checkInStatus(ctx, in.UserID, now, loc),
		PhotoPath:      in.PhotoPath,
		Latitude:       in.Latitude,
		Longitude:      in.Longitude,
		Address:        in.Address,
		Notes:          in.Notes,
		Device:         in.Device,
		IPAddress:      in.IPAddress,
		Source:         domain.SourceApp,
		ApprovalStatus: approvalFor(geo, in.PhotoPath),
		LocationID:     geo.LocationID,
		OccurredAt:     now.UTC(),
		CreatedAt:      time.Now().UTC(),
	}
	if geo.DistanceM != nil {
		a.DistanceM = geo.DistanceM
	}
	if err := s.repo.Create(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// CheckOut records a check-out, requiring a prior check-in on the same day.
func (s *AttendanceService) CheckOut(ctx context.Context, in AttendanceInput) (*domain.Attendance, error) {
	now, loc := resolveNow(in)
	date := now.In(loc)
	list, err := s.repo.ListByUserDate(ctx, in.UserID, date, loc)
	if err != nil {
		return nil, err
	}

	hasCheckIn := false
	for _, a := range list {
		if a.Type == domain.AttendanceCheckIn {
			hasCheckIn = true
		}
		if a.Type == domain.AttendanceCheckOut {
			return nil, ErrAlreadyCheckedOut
		}
	}
	if !hasCheckIn {
		return nil, ErrCheckOutBeforeCheckIn
	}

	geo, err := s.checkGeofence(ctx, in)
	if err != nil {
		return nil, err
	}
	if s.photoRequired(ctx, geo) && in.PhotoPath == "" {
		return nil, ErrPhotoRequired
	}

	a := &domain.Attendance{
		UserID:         in.UserID,
		Type:           domain.AttendanceCheckOut,
		Status:         domain.StatusOnTime, // CHECK migrasi 001: hanya on_time/late
		EarlyLeave:     s.isEarlyLeave(ctx, in.UserID, now, loc),
		PhotoPath:      in.PhotoPath,
		Latitude:       in.Latitude,
		Longitude:      in.Longitude,
		Address:        in.Address,
		Notes:          in.Notes,
		Device:         in.Device,
		IPAddress:      in.IPAddress,
		Source:         domain.SourceApp,
		ApprovalStatus: approvalFor(geo, in.PhotoPath),
		LocationID:     geo.LocationID,
		OccurredAt:     now.UTC(),
		CreatedAt:      time.Now().UTC(),
	}
	if geo.DistanceM != nil {
		a.DistanceM = geo.DistanceM
	}
	if err := s.repo.Create(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// approvalFor derives the initial approval status:
// inside the radius at an office/client location WITH a photo → approved;
// otherwise (outside radius, field location, or missing photo) → pending.
func approvalFor(geo *geoResult, photoPath string) domain.ApprovalStatus {
	if !geo.Outside && geo.LocationType != "field" && photoPath != "" {
		return domain.ApprovalApproved
	}
	return domain.ApprovalPending
}

// TodayState summarises the user's attendance state for the current day,
// which drives the Home screen button ("Absen Masuk" / "Absen Keluar").
type TodayState struct {
	CheckedIn  bool
	CheckedOut bool
	Records    []domain.Attendance
}

// Today returns the day state and records for the user.
func (s *AttendanceService) Today(ctx context.Context, userID string, now time.Time, loc *time.Location) (*TodayState, error) {
	date := now.In(loc)
	list, err := s.repo.ListByUserDate(ctx, userID, date, loc)
	if err != nil {
		return nil, err
	}
	s.decorateEarlyLeave(ctx, userID, list, loc)
	st := &TodayState{Records: list}
	for _, a := range list {
		switch a.Type {
		case domain.AttendanceCheckIn:
			st.CheckedIn = true
		case domain.AttendanceCheckOut:
			st.CheckedOut = true
		}
	}
	return st, nil
}

// decorateEarlyLeave mengisi flag turunan EarlyLeave untuk record check_out yang
// dibaca dari DB (DB tidak menyimpan 'early_leave', lihat catatan di domain).
func (s *AttendanceService) decorateEarlyLeave(ctx context.Context, userID string, list []domain.Attendance, loc *time.Location) {
	if s.shifts == nil || len(list) == 0 {
		return
	}
	for i := range list {
		if list[i].Type != domain.AttendanceCheckOut {
			continue
		}
		list[i].EarlyLeave = s.isEarlyLeave(ctx, userID, list[i].OccurredAt, loc)
	}
}

// ListByDate returns records for a specific date.
func (s *AttendanceService) ListByDate(ctx context.Context, userID string, date time.Time, loc *time.Location) ([]domain.Attendance, error) {
	list, err := s.repo.ListByUserDate(ctx, userID, date, loc)
	if err != nil {
		return nil, err
	}
	s.decorateEarlyLeave(ctx, userID, list, loc)
	return list, nil
}

// Get returns a single attendance record by id.
func (s *AttendanceService) Get(ctx context.Context, id string) (*domain.Attendance, error) {
	return s.repo.FindByID(ctx, id)
}

// checkInStatus menentukan on_time/late. Bila pegawai punya tepat satu shift
// yang berlaku pada tanggal lokal, telat = check-in setelah start_time +
// grace_minutes. Selain itu (tanpa/ambigu/tidak berlaku) kembali ke
// CUTOFF_HOUR lama agar perilaku existing tidak berubah.
func (s *AttendanceService) checkInStatus(ctx context.Context, userID string, now time.Time, loc *time.Location) domain.AttendanceStatus {
	local := now.In(loc)
	sh := s.shiftForDate(ctx, userID, local)
	if sh == nil {
		return s.statusFor(now, loc)
	}
	start, ok := clockOnDate(local, sh.StartTime)
	if !ok {
		return s.statusFor(now, loc)
	}
	if local.After(start.Add(time.Duration(sh.GraceMinutes) * time.Minute)) {
		return domain.StatusLate
	}
	return domain.StatusOnTime
}

// isEarlyLeave melaporkan apakah check-out lebih awal dari end_time shift yang
// ditugaskan pada tanggal tersebut. Nilai ini TURUNAN dan tidak disimpan:
// kolom attendances.status dibatasi CHECK ('on_time','late') oleh migrasi 001,
// sehingga menulis status 'early_leave' akan gagal di DB nyata.
//
// Tanpa penugasan shift — atau bila shift tidak dapat dipakai (nonaktif,
// penugasan ganda, lintas tengah malam yang resolusinya belum ada di S4) —
// fungsi ini mengembalikan false, yaitu perilaku lama dipertahankan.
func (s *AttendanceService) isEarlyLeave(ctx context.Context, userID string, now time.Time, loc *time.Location) bool {
	local := now.In(loc)
	sh := s.shiftForDate(ctx, userID, local)
	if sh == nil {
		return false
	}
	end, ok := clockOnDate(local, sh.EndTime)
	if !ok {
		return false
	}
	return local.Before(end)
}

// shiftForDate mengembalikan shift yang berlaku untuk pegawai pada tanggal
// lokal. nil berarti "pakai perilaku lama": tidak ada penugasan, penugasan
// lebih dari satu (bentrok belum diatur — lihat domain.ShiftRepository), shift
// nonaktif, shift lintas tengah malam (resolusi tanggal adalah S4 #64), atau
// data shift tidak terbaca. Absensi tidak boleh gagal hanya karena jadwal
// bermasalah; fallback dipilih agar tidak mengarang status.
func (s *AttendanceService) shiftForDate(ctx context.Context, userID string, local time.Time) *domain.Shift {
	if s.shifts == nil {
		return nil
	}
	day := local.Format("2006-01-02")
	asg, err := s.shifts.AssignmentsForUser(ctx, userID, day, day)
	if err != nil || len(asg) != 1 {
		return nil
	}
	sh, err := s.shifts.FindShiftByID(ctx, asg[0].ShiftID)
	if err != nil || sh == nil || !sh.Active || sh.CrossesMidnight {
		return nil
	}
	return sh
}

// clockOnDate menempelkan jam "HH:MM" ke tanggal lokal yang diberikan.
func clockOnDate(day time.Time, hhmm string) (time.Time, bool) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, day.Location()), true
}

// statusFor derives on_time/late for a check-in from the legacy CUTOFF_HOUR:
// at or before cutoffHour:00 (local) is on time; anything after is late.
func (s *AttendanceService) statusFor(now time.Time, loc *time.Location) domain.AttendanceStatus {
	local := now.In(loc)
	cutoff := time.Date(local.Year(), local.Month(), local.Day(), s.cutoffHour, 0, 0, 0, loc)
	if local.After(cutoff) {
		return domain.StatusLate
	}
	return domain.StatusOnTime
}

// resolveNow returns the provided time (or time.Now) and location.
func resolveNow(in AttendanceInput) (time.Time, *time.Location) {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	loc := in.Location
	if loc == nil {
		loc = time.Local
	}
	return now, loc
}
