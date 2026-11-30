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
	day, err := s.loadAttendanceDay(ctx, in.UserID, now, loc, false, false)
	if err != nil {
		return nil, err
	}
	list, session := day.current(now)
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
		Status:         s.checkInStatus(day.shift, session, now, loc),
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
	day, err := s.loadAttendanceDay(ctx, in.UserID, now, loc, false, false)
	if err != nil {
		return nil, err
	}
	// Match the same way as replay: an overnight window only owns a checkout
	// if it has an open check-in. An upcoming shift can overlap the calendar day.
	session := day.resolveCrossingSession(now, true)
	list := day.records
	if session != nil {
		list = session.records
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
		EarlyLeave:     isEarlyLeave(day.shift, session, now.In(loc)),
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
	day, err := s.loadAttendanceDay(ctx, userID, now, loc, false, false)
	if err != nil {
		return nil, err
	}
	list, _ := day.current(now)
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

// ListByDate returns attendance attributed to the requested local date.
func (s *AttendanceService) ListByDate(ctx context.Context, userID string, date time.Time, loc *time.Location) ([]domain.Attendance, error) {
	day, err := s.loadAttendanceDay(ctx, userID, date, loc, true, false)
	if err != nil {
		return nil, err
	}
	return day.records, nil
}

// Get returns a single attendance record by id.
func (s *AttendanceService) Get(ctx context.Context, id string) (*domain.Attendance, error) {
	return s.repo.FindByID(ctx, id)
}

func (s *AttendanceService) checkInStatus(shift *domain.Shift, session *shiftSession, now time.Time, loc *time.Location) domain.AttendanceStatus {
	var start time.Time
	switch {
	case session != nil:
		start = session.start
		shift = session.shift
	case shift != nil && !shift.CrossesMidnight:
		start, _ = clockOnDate(now.In(loc), shift.StartTime)
	}
	if start.IsZero() {
		return s.statusFor(now, loc)
	}
	if now.After(start.Add(time.Duration(shift.GraceMinutes) * time.Minute)) {
		return domain.StatusLate
	}
	return domain.StatusOnTime
}

func isEarlyLeave(shift *domain.Shift, session *shiftSession, local time.Time) bool {
	if session != nil {
		return local.Before(session.end)
	}
	if shift == nil || shift.CrossesMidnight {
		return false
	}
	end, ok := clockOnDate(local, shift.EndTime)
	return ok && local.Before(end)
}

// ShiftToday returns an ongoing overnight shift or the shift scheduled for
// the local calendar day, together with its starting date.
func (s *AttendanceService) ShiftToday(ctx context.Context, userID string, now time.Time, loc *time.Location) (*domain.Shift, string, error) {
	day, err := s.loadAttendanceDay(ctx, userID, now, loc, false, true)
	if err != nil {
		return nil, "", err
	}
	if _, session := day.current(now); session != nil {
		return session.shift, session.anchor.Format(time.DateOnly), nil
	}
	if day.shift != nil {
		return day.shift, now.In(loc).Format(time.DateOnly), nil
	}
	return nil, "", nil
}

// shiftOnDate mengembalikan shift yang ditugaskan pada tanggal lokal
// tertentu, apa adanya (termasuk yang lintas tengah malam). Shift nil (tanpa
// error) berarti kondisi bisnis normal: tidak ada penugasan, penugasan lebih
// dari satu (bentrok belum diatur — lihat domain.ShiftRepository), shift
// nonaktif, atau shift tidak ditemukan (domain.ErrShiftNotFound). Error
// repo asli (bukan ErrShiftNotFound) dikembalikan apa adanya agar caller
// tidak keliru menganggap kegagalan DB sebagai "tidak ada shift".
func (s *AttendanceService) shiftOnDate(ctx context.Context, userID string, day time.Time) (*domain.Shift, error) {
	if s.shifts == nil {
		return nil, nil
	}
	d := day.Format("2006-01-02")
	asg, err := s.shifts.AssignmentsForUser(ctx, userID, d, d)
	if err != nil {
		return nil, err
	}
	if len(asg) != 1 {
		return nil, nil
	}
	sh, err := s.shifts.FindShiftByID(ctx, asg[0].ShiftID)
	if err != nil {
		if err == domain.ErrShiftNotFound {
			return nil, nil
		}
		return nil, err
	}
	if sh == nil || !sh.Active {
		return nil, nil
	}
	return sh, nil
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
