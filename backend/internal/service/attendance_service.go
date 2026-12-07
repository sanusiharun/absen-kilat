package service

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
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

// ErrOutsideAttendanceWindow is returned by CheckIn when
// attendance_window_mode=block and the attempt falls outside
// work_start-grace..work_end. Check-out is never rejected by this rule.
var ErrOutsideAttendanceWindow = pkgerrors.Validation("type", "di luar jam absensi; gunakan checkpoint sebagai jalur resmi")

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
// With attendance_window_mode=block, a check-in outside work_start-grace..
// work_end is rejected with ErrOutsideAttendanceWindow (see checkBlockWindow).
func (s *AttendanceService) CheckIn(ctx context.Context, in AttendanceInput) (*domain.Attendance, error) {
	now, loc := resolveNow(in)
	list, err := s.attendanceWindow(ctx, in.UserID, now, loc, true)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.Type == domain.AttendanceCheckIn {
			return nil, ErrAlreadyCheckedIn
		}
	}

	if err := s.checkBlockWindow(ctx, in.UserID, now, loc); err != nil {
		return nil, err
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
	list, err := s.attendanceWindow(ctx, in.UserID, now, loc, true)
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
		EarlyLeave:     s.isEarlyLeave(ctx, in.UserID, now, loc, true),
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

const needsActionOpenShiftExpired = "open_shift_window_expired"

// ShiftTodayState is the read model for GET /my/shift/today. NeedsAction is
// derived from attendance rows; it is deliberately not persisted.
type ShiftTodayState struct {
	Shift             *domain.Shift
	Date              string
	NeedsAction       bool
	NeedsActionReason string
}

// Today returns the day state and records for the user.
func (s *AttendanceService) Today(ctx context.Context, userID string, now time.Time, loc *time.Location) (*TodayState, error) {
	list, err := s.attendanceWindow(ctx, userID, now, loc, false)
	if err != nil {
		return nil, err
	}
	s.decorateEarlyLeave(ctx, userID, list, loc)
	st := &TodayState{Records: list}
	// State ditentukan oleh URUTAN baris, bukan agregasi "ada jenis X":
	// sesi malam yang sudah ditutup (check-out 06:10) lalu check-in kalender
	// 07:00 berarti pegawai SEDANG masuk (CheckedOut=false), bukan selesai
	// (review putaran 5). CheckedOut hanya true bila baris terakhir = check-out.
	var last *domain.Attendance
	for i := range list {
		if list[i].Type == domain.AttendanceCheckIn {
			st.CheckedIn = true
		}
		if last == nil || list[i].OccurredAt.After(last.OccurredAt) {
			last = &list[i]
		}
	}
	st.CheckedOut = last != nil && last.Type == domain.AttendanceCheckOut
	return st, nil
}

// decorateEarlyLeave mengisi flag turunan EarlyLeave untuk record check_out yang
// dibaca dari DB (DB tidak menyimpan 'early_leave', lihat catatan di domain).
func (s *AttendanceService) decorateEarlyLeave(ctx context.Context, userID string, list []domain.Attendance, loc *time.Location) {
	for i := range list {
		if list[i].Type != domain.AttendanceCheckOut {
			continue
		}
		list[i].EarlyLeave = s.isEarlyLeave(ctx, userID, list[i].OccurredAt, loc, false)
	}
}

// ListByDate returns records for a specific date. Untuk shift lintas tengah
// malam, baris tanggal berikutnya (check-out pagi) digabung di sini: proposal
// shift-247-s1s2 §3 aturan 4 menetapkan attendance.date = tanggal mulai shift,
// jadi melihat tanggal mulai harus menampilkan sesi lengkap.
func (s *AttendanceService) ListByDate(ctx context.Context, userID string, date time.Time, loc *time.Location) ([]domain.Attendance, error) {
	list, err := s.dateWindow(ctx, userID, date, loc)
	if err != nil {
		return nil, err
	}
	s.decorateEarlyLeave(ctx, userID, list, loc)
	return list, nil
}

// sortAttendanceByTime mengurutkan baris absensi secara kronologis (stabil),
// supaya riwayat dan Today selalu tampil berurutan waktu.
func sortAttendanceByTime(rows []domain.Attendance) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].OccurredAt.Before(rows[j].OccurredAt) })
}

// rowOwnedBySession melaporkan apakah baris pada waktu `t` benar-benar milik
// sesi `sess`: di dalam [windowStart, claimEnd]. claimEnd inklusif karena
// check-out penutup itu sendiri milik sesinya.
func rowOwnedBySession(sess *shiftSession, t time.Time) bool {
	if sess == nil {
		return false
	}
	return !t.Before(sess.windowStart) && !t.After(sess.claimEnd)
}

// sameLocalDate membandingkan dua instan pada tanggal lokal yang sama.
func sameLocalDate(a, b time.Time, loc *time.Location) bool {
	la, lb := a.In(loc), b.In(loc)
	return la.Year() == lb.Year() && la.Month() == lb.Month() && la.Day() == lb.Day()
}

// filterCalendarRows membuang baris yang sebenarnya milik sesi lintas tengah
// malam pada tanggal LAIN (anchor berbeda). Atribusi memakai fungsi yang sama
// dengan jalur tulis dan Today (resolveCrossingSession + rowOwnedBySession),
// sehingga tidak ada lagi perbedaan antara operasi tulis, Today, dan riwayat
// (review S4 #64 putaran 4 temuan #1/#2).
func (s *AttendanceService) filterCalendarRows(ctx context.Context, userID string, rows []domain.Attendance, day time.Time, loc *time.Location) []domain.Attendance {
	var out []domain.Attendance
	for _, a := range rows {
		owner := s.resolveCrossingSession(ctx, userID, a.OccurredAt, loc, false)
		if owner != nil && rowOwnedBySession(owner, a.OccurredAt) && !sameLocalDate(owner.anchor, day, loc) {
			continue
		}
		if a.Type == domain.AttendanceCheckOut {
			owner = nil
			for daysAgo := 1; daysAgo <= 2; daysAgo++ {
				sess := s.sessionForAnchor(ctx, userID, day.AddDate(0, 0, -daysAgo), loc)
				legacy, ok := s.legacyCheckoutAfterWindow(ctx, userID, sess, loc)
				if ok && legacy.ID == a.ID {
					owner = sess
					break
				}
			}
			if owner != nil && !sameLocalDate(owner.anchor, day, loc) {
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

// calendarRowsAfter mengembalikan baris absensi yang jatuh SESUDAH check-out
// penutup sesi lintas tengah malam pada tanggal-tanggal yang beririsan dengan
// jendelanya — baris itu milik hari kalender, bukan sesi.
func (s *AttendanceService) calendarRowsAfter(ctx context.Context, userID string, sess *shiftSession, loc *time.Location) ([]domain.Attendance, error) {
	if !sess.claimEnd.Before(sess.windowEnd) {
		return nil, nil
	}
	rows, err := s.listOverlappingDates(ctx, userID, sess.windowStart, sess.windowEnd, loc)
	if err != nil {
		return nil, err
	}
	var out []domain.Attendance
	for _, a := range rows {
		if a.OccurredAt.After(sess.claimEnd) {
			out = append(out, a)
		}
	}
	return out, nil
}

// dateWindow mengembalikan baris absensi yang beratribusi ke tanggal lokal
// `date`. Proposal shift-247-s1s2 §3 aturan 4 (ditegaskan ulang di review S4
// #64 §3.4): attendance.date = tanggal MULAI shift, jadi satu sesi lintas
// tengah malam harus ditampilkan utuh pada tanggal mulainya saja — bukan
// terbelah/berduplikat ke tanggal berikutnya tempat check-out paginya jatuh
// secara kalender. Berbeda dari attendanceWindow: ini murni berbasis tanggal
// (untuk melihat riwayat), bukan jam "sekarang".
func (s *AttendanceService) dateWindow(ctx context.Context, userID string, date time.Time, loc *time.Location) ([]domain.Attendance, error) {
	day := date.In(loc)
	if sess := s.sessionForAnchor(ctx, userID, day, loc); sess != nil {
		rows, err := s.sessionRecords(ctx, userID, sess, loc)
		if err != nil {
			return nil, err
		}
		// Compatibility for rows written before the hard windowEnd rule: an
		// already-persisted checkout just outside the window remains attributed
		// to its original check-in session. This is read-only; CheckOut still
		// rejects new rows outside windowEnd.
		if legacy, ok := s.legacyCheckoutAfterWindow(ctx, userID, sess, loc); ok {
			rows = append(rows, legacy)
		}
		// Baris kalender pada tanggal yang sama tetapi BUKAN milik sesi ini
		// (mis. pasangan 07:00/07:10 dari sesi malam sebelumnya) tetap harus
		// ikut ditampilkan (review putaran 5).
		cal, err := s.repo.ListByUserDate(ctx, userID, day, loc)
		if err != nil {
			return nil, err
		}
		for _, a := range cal {
			if rowOwnedBySession(sess, a.OccurredAt) {
				continue
			}
			owner := s.resolveCrossingSession(ctx, userID, a.OccurredAt, loc, false)
			if owner != nil && rowOwnedBySession(owner, a.OccurredAt) && !sameLocalDate(owner.anchor, day, loc) {
				continue
			}
			rows = append(rows, a)
		}
		sortAttendanceByTime(rows)
		return rows, nil
	}
	list, err := s.repo.ListByUserDate(ctx, userID, day, loc)
	if err != nil {
		return nil, err
	}
	// Buang baris yang jatuh pada tanggal kalender `day` tapi sebenarnya milik
	// sesi lintas tengah malam pada tanggal lain (anchor kemarin ATAU dua hari
	// lalu untuk shift sangat panjang) — baris itu dikembalikan saat anchor-nya
	// diminta. Kepemilikan memakai predikat yang sama dengan jalur tulis.
	return s.filterCalendarRows(ctx, userID, list, day, loc), nil
}

func (s *AttendanceService) legacyCheckoutAfterWindow(ctx context.Context, userID string, sess *shiftSession, loc *time.Location) (domain.Attendance, bool) {
	if sess == nil {
		return domain.Attendance{}, false
	}
	within, err := s.rawSessionRecords(ctx, userID, sess, loc)
	if err != nil {
		return domain.Attendance{}, false
	}
	hasCheckIn, hasCheckOut := false, false
	for _, row := range within {
		hasCheckIn = hasCheckIn || row.Type == domain.AttendanceCheckIn
		hasCheckOut = hasCheckOut || row.Type == domain.AttendanceCheckOut
	}
	if !hasCheckIn || hasCheckOut {
		return domain.Attendance{}, false
	}
	rows, err := s.repo.ListByUserDate(ctx, userID, sess.end, loc)
	if err != nil {
		return domain.Attendance{}, false
	}
	var first *domain.Attendance
	for i := range rows {
		row := &rows[i]
		if row.Type != domain.AttendanceCheckOut || row.OccurredAt.Before(sess.windowEnd) {
			continue
		}
		// A checkout on the following calendar date is only a legacy orphan
		// when that date has no earlier check-in of its own. Otherwise it closes
		// the normal calendar/session path that began with that check-in and must
		// never be annexed to this stale overnight session.
		hasOwnCheckIn := false
		for j := range rows {
			if rows[j].Type == domain.AttendanceCheckIn && rows[j].OccurredAt.Before(row.OccurredAt) {
				hasOwnCheckIn = true
				break
			}
		}
		if hasOwnCheckIn {
			continue
		}
		if first == nil || row.OccurredAt.Before(first.OccurredAt) {
			first = row
		}
	}
	if first == nil {
		return domain.Attendance{}, false
	}
	return *first, true
}

// Get returns a single attendance record by id.
func (s *AttendanceService) Get(ctx context.Context, id string) (*domain.Attendance, error) {
	return s.repo.FindByID(ctx, id)
}

// checkInStatus menentukan on_time/late. Untuk shift lintas tengah malam yang
// sesinya berlaku saat ini (S4 #64), telat dihitung dari start_time sesi itu.
// Bila pegawai punya tepat satu shift biasa yang berlaku pada tanggal lokal,
// telat = check-in setelah start_time + grace_minutes. Selain itu
// (tanpa/ambigu/tidak berlaku) kembali ke CUTOFF_HOUR lama agar perilaku
// existing tidak berubah.
// CheckInStatusAt exposes checkInStatus for callers outside this package that
// backfill a check-in at a given instant (checkpoint approve, issue #30).
func (s *AttendanceService) CheckInStatusAt(ctx context.Context, userID string, at time.Time, loc *time.Location) domain.AttendanceStatus {
	return s.checkInStatus(ctx, userID, at, loc)
}

func (s *AttendanceService) checkInStatus(ctx context.Context, userID string, now time.Time, loc *time.Location) domain.AttendanceStatus {
	local := now.In(loc)
	if sess := s.resolveCrossingSession(ctx, userID, now, loc, true); sess != nil {
		if local.After(sess.start.Add(time.Duration(sess.shift.GraceMinutes) * time.Minute)) {
			return domain.StatusLate
		}
		return domain.StatusOnTime
	}
	sh := s.shiftForDate(ctx, userID, local)
	if sh == nil {
		return s.statusFor(ctx, now, loc)
	}
	start, ok := clockOnDate(local, sh.StartTime)
	if !ok {
		return s.statusFor(ctx, now, loc)
	}
	if local.After(start.Add(time.Duration(sh.GraceMinutes) * time.Minute)) {
		return domain.StatusLate
	}
	return domain.StatusOnTime
}

// isEarlyLeave melaporkan apakah check-out lebih awal dari end_time shift yang
// ditugaskan. Nilai ini TURUNAN (tidak disimpan): kolom attendances.status
// dibatasi CHECK ('on_time','late') oleh migrasi 001, sehingga menulis status
// 'early_leave' akan gagal di DB nyata.
//
// Tanpa penugasan shift — atau bila shift tidak dapat dipakai (nonaktif,
// penugasan ganda, atau data shift tidak terbaca) — berlaku jam kantor
// (earlyLeaveByWorkEnd).
//
// live membedakan konteks pemanggilan (lihat resolveCrossingSession): true
// saat CheckOut() menghitung EarlyLeave SEBELUM baris disimpan; false saat
// decorateEarlyLeave menghitung ulang baris yang SUDAH tersimpan (Today/
// ListByDate, aturan §7) — perbedaannya menentukan apakah sesi yang baru saja
// ditutup oleh baris check-out itu sendiri masih dianggap sesi asalnya.
func (s *AttendanceService) isEarlyLeave(ctx context.Context, userID string, now time.Time, loc *time.Location, live bool) bool {
	local := now.In(loc)
	if sess := s.resolveCrossingSession(ctx, userID, now, loc, live); sess != nil {
		// Proposal §3.3: early-leave diukur dari end_time DIKURANGI grace_minutes
		// (sama seperti jalur shift biasa seharusnya — lihat S4 review #64).
		threshold := sess.end.Add(-time.Duration(sess.shift.GraceMinutes) * time.Minute)
		return local.Before(threshold)
	}
	sh := s.shiftOnDate(ctx, userID, local)
	if sh == nil {
		return s.earlyLeaveByWorkEnd(ctx, local)
	}
	if sh.CrossesMidnight {
		return false // di luar sesi yang berlaku: jam kantor tidak dipakai
	}
	end, ok := clockOnDate(local, sh.EndTime)
	if !ok {
		return false
	}
	return local.Before(end)
}

// checkBlockWindow menolak check-in di luar work_start-grace..work_end saat
// attendance_window_mode=block, pada hari kerja, dan hanya untuk pegawai
// TANPA shift aktif pada tanggal itu — sama seperti statusFor/
// earlyLeaveByWorkEnd, pegawai berjadwal shift memakai jam shift sendiri dan
// belum tercakup aturan block ini (lihat catatan PR). Tanpa settings yang
// bisa dibaca, work_start belum diisi, atau hari non-kerja: tidak ditolak.
// Check-out TIDAK PERNAH melewati fungsi ini (dipanggil hanya dari CheckIn).
func (s *AttendanceService) checkBlockWindow(ctx context.Context, userID string, now time.Time, loc *time.Location) error {
	if s.settings == nil {
		return nil
	}
	st, err := s.settings.Get(ctx)
	if err != nil || st.AttendanceWindowMode != AttendanceWindowBlock || !st.WorkStartSet {
		return nil
	}
	local := now.In(loc)
	if !isWorkday(st.Workdays, local) {
		return nil
	}
	if s.shiftForDate(ctx, userID, local) != nil || s.resolveCrossingSession(ctx, userID, now, loc, true) != nil {
		return nil
	}
	start, ok := clockOnDate(local, st.WorkStart)
	if !ok {
		return nil
	}
	end, ok := clockOnDate(local, st.WorkEnd)
	if !ok {
		return nil
	}
	windowStart := start.Add(-time.Duration(st.LateGraceMinutes) * time.Minute)
	if local.Before(windowStart) || local.After(end) {
		return ErrOutsideAttendanceWindow
	}
	return nil
}

// earlyLeaveByWorkEnd menandai check-out tanpa shift yang berlaku sebelum
// settings.work_end pada hari di workdays, kecuali attendance_window_mode=off.
// Mode mark dan block sama-sama menandai early_leave dengan aturan ini.
// Tanpa settings yang bisa dibaca, tidak ada penanda.
func (s *AttendanceService) earlyLeaveByWorkEnd(ctx context.Context, local time.Time) bool {
	if s.settings == nil {
		return false
	}
	st, err := s.settings.Get(ctx)
	if err != nil || st.AttendanceWindowMode == AttendanceWindowOff || !isWorkday(st.Workdays, local) {
		return false
	}
	end, ok := clockOnDate(local, st.WorkEnd)
	return ok && local.Before(end)
}

// ShiftToday returns the current schedule read model. Unlike attendance
// writes, this pure query fails closed when shift data cannot be read.
func (s *AttendanceService) ShiftToday(ctx context.Context, userID string, now time.Time, loc *time.Location) (*ShiftTodayState, error) {
	local := now.In(loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)

	// The S4 resolver can inspect anchors up to two days back and the following
	// anchor when calculating a hard windowEnd. Preflight exactly that range so
	// its intentionally fail-open helpers cannot hide a repository failure here.
	for offset := -2; offset <= 1; offset++ {
		if _, err := s.shiftOnDateStrict(ctx, userID, day.AddDate(0, 0, offset)); err != nil {
			return nil, err
		}
	}

	result := &ShiftTodayState{}
	if session := s.resolveCrossingSession(ctx, userID, now, loc, false); session != nil {
		// Before nominal end the assigned overnight shift is current even when
		// the employee has not checked in. After nominal end it remains current
		// only while its check-in is still open.
		open, err := s.sessionOpenBefore(ctx, userID, session, local.Add(time.Nanosecond), loc)
		if err != nil {
			return nil, err
		}
		if local.Before(session.end) || open {
			result.Shift = session.shift
			result.Date = session.anchor.Format(time.DateOnly)
		}
	}
	if result.Shift == nil {
		shift, err := s.shiftOnDateStrict(ctx, userID, day)
		if err != nil {
			return nil, err
		}
		if shift != nil && !shift.CrossesMidnight {
			result.Shift = shift
			result.Date = day.Format(time.DateOnly)
		}
	}

	needsAction, err := s.expiredOpenShift(ctx, userID, day, local, loc)
	if err != nil {
		return nil, err
	}
	if needsAction {
		result.NeedsAction = true
		result.NeedsActionReason = needsActionOpenShiftExpired
	}
	return result, nil
}

func (s *AttendanceService) shiftOnDateStrict(ctx context.Context, userID string, day time.Time) (*domain.Shift, error) {
	if s.shifts == nil {
		return nil, nil
	}
	d := day.Format(time.DateOnly)
	asg, err := s.shifts.AssignmentsForUser(ctx, userID, d, d)
	if err != nil {
		return nil, err
	}
	if len(asg) != 1 {
		return nil, nil
	}
	shift, err := s.shifts.FindShiftByID(ctx, asg[0].ShiftID)
	if err != nil {
		if errors.Is(err, domain.ErrShiftNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if shift == nil || !shift.Active {
		return nil, nil
	}
	return shift, nil
}

// expiredOpenShift detects a recent overnight session whose hard checkout
// window has passed with a check-in but no accepted checkout. Two prior
// anchors cover the maximum S4 window (a crossing shift is shorter than 24h,
// plus the fixed two-hour buffer).
func (s *AttendanceService) expiredOpenShift(ctx context.Context, userID string, day, asOf time.Time, loc *time.Location) (bool, error) {
	for offset := -2; offset <= 0; offset++ {
		anchor := day.AddDate(0, 0, offset)
		shift, err := s.shiftOnDateStrict(ctx, userID, anchor)
		if err != nil {
			return false, err
		}
		if shift == nil || !shift.CrossesMidnight {
			continue
		}
		session := s.sessionForAnchor(ctx, userID, anchor, loc)
		if session == nil || asOf.Before(session.windowEnd) {
			continue
		}
		if _, closedByLegacyOrphan := s.legacyCheckoutAfterWindow(ctx, userID, session, loc); closedByLegacyOrphan {
			continue
		}
		open, err := s.sessionOpenBefore(ctx, userID, session, session.windowEnd.Add(time.Nanosecond), loc)
		if err != nil {
			return false, err
		}
		if open {
			return true, nil
		}
	}
	return false, nil
}

// shiftOnDate mengembalikan shift yang ditugaskan pada tanggal lokal
// tertentu, apa adanya (termasuk yang lintas tengah malam). nil bila tidak
// ada penugasan, penugasan lebih dari satu (bentrok belum diatur — lihat
// domain.ShiftRepository), shift nonaktif, atau data shift tidak terbaca.
func (s *AttendanceService) shiftOnDate(ctx context.Context, userID string, day time.Time) *domain.Shift {
	if s.shifts == nil {
		return nil
	}
	d := day.Format("2006-01-02")
	asg, err := s.shifts.AssignmentsForUser(ctx, userID, d, d)
	if err != nil || len(asg) != 1 {
		return nil
	}
	sh, err := s.shifts.FindShiftByID(ctx, asg[0].ShiftID)
	if err != nil || sh == nil || !sh.Active {
		return nil
	}
	return sh
}

// shiftForDate mengembalikan shift BIASA (bukan lintas tengah malam) yang
// berlaku untuk pegawai pada tanggal lokal. Shift lintas tengah malam
// ditangani terpisah oleh resolveCrossingSession (S4 #64), karena jam
// mulai/selesainya membentang dua tanggal kalender.
func (s *AttendanceService) shiftForDate(ctx context.Context, userID string, local time.Time) *domain.Shift {
	sh := s.shiftOnDate(ctx, userID, local)
	if sh == nil || sh.CrossesMidnight {
		return nil
	}
	return sh
}

// earlyCheckInWindow adalah besaran buffer "2 jam" dari aturan sesi §2
// (docs/reengineering/features/shift-crossing-session-rule.md): dipakai DUA
// arah — windowStart = start − earlyCheckInWindow (datang awal masih dinilai
// dari rumus shift, bukan CUTOFF_HOUR) dan windowEnd default = end +
// earlyCheckInWindow (lembur/telat check-out masih dianggap bagian sesi yang
// sama) sebelum dipotong oleh start shift lintas tengah malam berikutnya.
//
// Batas keras (keputusan owner 2026-11-29, lihat klarifikasi di dokumen
// aturan): check-out di luar windowEnd TIDAK dipasangkan ke sesi ini, titik
// — bukan sekadar preferensi pencocokan. Nilai 2 jam sendiri TIDAK diubah
// oleh keputusan ini dan tidak ditambah toleransi baru.
const earlyCheckInWindow = 2 * time.Hour

// shiftSession adalah satu sesi shift lintas tengah malam yang telah
// diresolusi ke instan absolut. anchor adalah tanggal lokal MULAI shift —
// proposal shift-247-s1s2 §3 aturan 4: attendance.date = tanggal mulai shift.
// windowStart/windowEnd membatasi instan absolut [windowStart, windowEnd)
// yang dianggap MILIK sesi ini saat mencocokkan/mengatribusikan baris
// absensi — mencegah sesi yang bersebelahan (dua shift malam berturut-turut)
// saling menelan baris satu sama lain (review S4 #64 temuan #1/#2).
type shiftSession struct {
	shift       *domain.Shift
	anchor      time.Time
	start       time.Time
	end         time.Time
	windowStart time.Time
	windowEnd   time.Time
	// claimEnd adalah batas KLAIM baris, dipakai sama oleh jalur tulis, Today,
	// dan riwayat (review S4 #64 putaran 4 temuan #1): selama sesi terbuka,
	// nilainya = windowEnd; begitu check-out penutup tersimpan, nilainya =
	// waktu check-out itu (inklusif). Baris SESUDAH check-out (mis. check-in
	// 07:00 setelah check-out 06:10) jadi milik hari kalender, bukan sesi.
	claimEnd time.Time
}

// sessionForAnchor menghitung sesi lintas tengah malam yang dimulai pada
// tanggal lokal `anchor`, bila pegawai punya penugasan shift lintas tengah
// malam pada tanggal itu. nil bila tidak ada penugasan lintas tengah malam
// pada tanggal tersebut.
//
// anchor DITEGASKAN ke tengah malam lokal di awal: resolveCrossingSession
// memanggil fungsi ini dengan anchor = now (jam berapa pun, bukan hanya
// 00:00), dan shiftSession.anchor hasilnya dipakai sebagai kunci identitas
// sesi (sessionRecords membandingkannya via anchor.Equal). Tanpa penegasan
// ini, dua panggilan pada "tanggal anchor" yang sama tapi jam berbeda akan
// menghasilkan anchor yang TIDAK Equal satu sama lain — sesi yang sebenarnya
// sama akan dianggap berbeda identitasnya.
func (s *AttendanceService) sessionForAnchor(ctx context.Context, userID string, anchor time.Time, loc *time.Location) *shiftSession {
	anchor = time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, loc)
	sh := s.shiftOnDate(ctx, userID, anchor)
	if sh == nil || !sh.CrossesMidnight {
		return nil
	}
	start, ok1 := clockOnDate(anchor, sh.StartTime)
	end, ok2 := clockOnDate(anchor, sh.EndTime)
	if !ok1 || !ok2 {
		return nil
	}
	end = end.AddDate(0, 0, 1) // end_time jatuh pada tanggal setelah anchor.

	windowStart := start.Add(-earlyCheckInWindow)
	// Aturan §2 (batas keras, keputusan owner 2026-11-29): windowEnd = min(end
	// + 2 jam, start shift lintas tengah malam BERIKUTNYA) bila ada; jika
	// tidak ada, end + 2 jam. Shift yang sangat panjang (mis. 22:00-21:00 dua
	// hari berturut-turut) bisa saja mencapai batas awal sesi berikutnya
	// SEBELUM end+2h — §5 menyerahkan jam-jam tumpang tindih itu ke sesi asal
	// lewat prioritas pencocokan di resolveCrossingSession, bukan lewat
	// pemotongan windowEnd di sini. Check-out yang jatuh DI LUAR windowEnd
	// TIDAK dipasangkan — lihat resolveCrossingSession/sessionOpenBefore.
	windowEnd := end.Add(earlyCheckInWindow)
	if nextSh := s.shiftOnDate(ctx, userID, anchor.AddDate(0, 0, 1)); nextSh != nil && nextSh.CrossesMidnight {
		if nextStart, ok := clockOnDate(anchor.AddDate(0, 0, 1), nextSh.StartTime); ok && nextStart.Before(windowEnd) {
			windowEnd = nextStart
		}
	}
	sess := &shiftSession{shift: sh, anchor: anchor, start: start, end: end,
		windowStart: windowStart, windowEnd: windowEnd, claimEnd: windowEnd}
	// Batas klaim: check-out penutup pertama sesudah check-in (bila ada),
	// dihitung dari baris MENTAH pada tanggal-tanggal yang beririsan dengan
	// jendela (tanpa disambiguasi kepemilikan, supaya tidak rekursif).
	if closeAt, ok := s.sessionCloseTime(ctx, userID, sess, loc); ok && closeAt.Before(sess.claimEnd) {
		sess.claimEnd = closeAt
	}
	return sess
}

// sessionCloseTime mencari waktu check-out yang MENUTUP sesi `sess` (check-in
// pertama sesudah windowStart lalu check-out pertama sesudahnya, keduanya di
// dalam jendela). ok=false bila sesi belum ditutup.
func (s *AttendanceService) sessionCloseTime(ctx context.Context, userID string, sess *shiftSession, loc *time.Location) (time.Time, bool) {
	all, err := s.listOverlappingDates(ctx, userID, sess.windowStart, sess.windowEnd, loc)
	if err != nil {
		return time.Time{}, false
	}
	// HANYA baris di dalam jendela sesi ini. Tanpa filter ini, baris kalender
	// 07:00/07:10 milik hari yang sama (sebelum windowStart sesi kedua) ikut
	// terbaca dan salah dianggap check-out penutup sesi kedua (review putaran 5).
	var rows []domain.Attendance
	for _, a := range all {
		if a.OccurredAt.Before(sess.windowStart) || a.OccurredAt.After(sess.windowEnd) {
			continue
		}
		rows = append(rows, a)
	}
	checkedIn := false
	var closeAt time.Time
	for _, a := range rows {
		switch a.Type {
		case domain.AttendanceCheckIn:
			if !checkedIn {
				checkedIn = true
			}
		case domain.AttendanceCheckOut:
			if checkedIn {
				if closeAt.IsZero() || a.OccurredAt.Before(closeAt) {
					closeAt = a.OccurredAt
				}
			}
		}
		if !closeAt.IsZero() {
			break
		}
	}
	if closeAt.IsZero() {
		return time.Time{}, false
	}
	return closeAt, true
}

// listOverlappingDates membaca baris absensi pada SEMUA tanggal lokal yang
// beririsan dengan [from, to) — bukan hanya anchor dan anchor+1 (review S4 #64
// putaran 4 temuan #2: shift sangat panjang bisa mencapai anchor+2).
func (s *AttendanceService) listOverlappingDates(ctx context.Context, userID string, from, to time.Time, loc *time.Location) ([]domain.Attendance, error) {
	startLocal := from.In(loc)
	day := time.Date(startLocal.Year(), startLocal.Month(), startLocal.Day(), 0, 0, 0, 0, loc)
	last := to.Add(-time.Nanosecond).In(loc)
	var out []domain.Attendance
	for !day.After(last) {
		rows, err := s.repo.ListByUserDate(ctx, userID, day, loc)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		day = day.AddDate(0, 0, 1)
	}
	return out, nil
}

// rawSessionRecords mengembalikan baris absensi yang jatuh di jendela
// [windowStart, windowEnd) sesi `sess`, diambil dari tanggal anchor dan
// anchor+1 (satu-satunya tanggal kalender yang bisa ditempati sesi lintas
// tengah malam) — TANPA disambiguasi kepemilikan terhadap sesi tetangga yang
// jendelanya tumpang tindih (aturan §5; lihat sessionRecords). Dipakai
// HANYA oleh sessionOpenBefore (yang sudah menjadi bagian dari proses
// disambiguasi itu sendiri) agar tidak rekursif.
func (s *AttendanceService) rawSessionRecords(ctx context.Context, userID string, sess *shiftSession, loc *time.Location) ([]domain.Attendance, error) {
	// Semua tanggal lokal yang beririsan dengan jendela sesi (bisa sampai
	// anchor+2 untuk shift hampir 24 jam) dan hanya sampai `claimEnd`:
	// baris sesudah check-out penutup bukan milik sesi ini (review putaran 4).
	rows, err := s.listOverlappingDates(ctx, userID, sess.windowStart, sess.windowEnd, loc)
	if err != nil {
		return nil, err
	}
	var out []domain.Attendance
	for _, a := range rows {
		if a.OccurredAt.Before(sess.windowStart) || a.OccurredAt.After(sess.claimEnd) {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

// sessionRecords mengembalikan baris absensi MILIK sesi `sess`: dimulai dari
// rawSessionRecords (jendela [windowStart, windowEnd)), lalu setiap baris
// didisambiguasi ulang terhadap kepemilikannya sendiri — perlu, karena pada
// shift yang sangat panjang (aturan §5, mis. 22:00-21:00 dua hari
// berturut-turut) jendela dua sesi bertetangga bisa tumpang tindih, sehingga
// rawSessionRecords(sess) bisa ikut menangkap baris yang SEBENARNYA milik
// sesi tetangga (mis. check-out sesi pertama yang jatuh di buffer awal sesi
// kedua). Baris disimpan hanya bila resolveCrossingSession, dievaluasi pada
// waktu baris itu sendiri (mode baca, bukan live), benar-benar memilih
// `sess` — persis aturan prioritas yang sama dipakai untuk memutuskan sesi
// mana yang berlaku pada suatu waktu (review S4 #64 fix round, temuan #1).
func (s *AttendanceService) sessionRecords(ctx context.Context, userID string, sess *shiftSession, loc *time.Location) ([]domain.Attendance, error) {
	raw, err := s.rawSessionRecords(ctx, userID, sess, loc)
	if err != nil {
		return nil, err
	}
	var out []domain.Attendance
	for _, a := range raw {
		owner := s.resolveCrossingSession(ctx, userID, a.OccurredAt, loc, false)
		if owner != nil && owner.anchor.Equal(sess.anchor) {
			out = append(out, a)
		}
	}
	return out, nil
}

// resolveCrossingSession mencari shift lintas tengah malam yang beratribusi
// untuk waktu lokal `now`, di antara sesi yang dimulai hari ini, kemarin,
// atau dua hari lalu (windowEnd = end + 2 jam bisa melebar sampai dua hari
// kalender pada shift yang hampir mengisi 24 jam). Sesi "hari ini" selalu
// jadi kandidat struktural (dialah sesi yang mulai malam ini) selama
// jendelanya memuat `now`.
//
// Sesi dari hari sebelumnya jadi kandidat KELANJUTAN dengan syarat berbeda
// menurut `live`:
//   - live=true (CheckIn/CheckOut MEMPROSES baris baru): sesi itu harus masih
//     punya check-in tanpa check-out SEBELUM `now` (sessionOpenBefore) —
//     review S4 #64 temuan #4, mencegah baris baru yang kebetulan jatuh di
//     buffer end+2h diserap sesi yang sudah ditutup.
//   - live=false (Today/ListByDate MEMBACA ULANG baris yang sudah tersimpan,
//     §7): jendela yang memuat `now` sudah cukup, tanpa syarat belum ditutup
//     — review S4 #64 temuan #3 (fix kedua): sesi yang baru saja ditutup
//     tetap harus tampil sebagai sesi asal baris itu saat dibaca ulang.
//
// Bila beberapa kandidat tumpang tindih pada `now` (shift sangat panjang,
// mis. 22:00-21:00 dua hari berturut-turut — aturan §5), prioritas tetap: (a)
// sesi dengan check-in belum berpasangan check-out sebelum `now`, lalu (b)
// sesi dengan start_time paling dekat ke `now`. sessionOpenBefore memakai
// `now` sebagai batas (bukan status akhir di DB), sehingga baris check-out
// itu sendiri tidak membuat sesinya terhitung "tertutup" terhadap dirinya
// sendiri saat dihitung ulang persis pada waktunya sendiri.
//
// Check-out yang jatuh DI LUAR windowEnd sebuah sesi (now >= windowEnd) tidak
// pernah jadi kandidat sama sekali (lihat filter di bawah) — batas keras
// keputusan owner 2026-11-29: sesi itu TIDAK dipasangkan, sesi tetap terbuka,
// pemanggil jatuh ke jalur lama yang akan menolaknya sebagai check-out tanpa
// check-in pada tanggal kalender saat ini.
//
// nil berarti tidak ada sesi lintas tengah malam yang relevan; pemanggil
// jatuh ke jalur lama (shiftForDate biasa / CUTOFF_HOUR).
func (s *AttendanceService) resolveCrossingSession(ctx context.Context, userID string, now time.Time, loc *time.Location, live bool) *shiftSession {
	if s.shifts == nil {
		return nil
	}
	local := now.In(loc)

	type candidate struct {
		sess *shiftSession
		open bool
	}
	var candidates []candidate
	for daysAgo := 0; daysAgo <= 2; daysAgo++ {
		anchor := local.AddDate(0, 0, -daysAgo)
		sess := s.sessionForAnchor(ctx, userID, anchor, loc)
		if sess == nil || local.Before(sess.windowStart) || !local.Before(sess.windowEnd) {
			continue
		}
		if daysAgo == 0 {
			candidates = append(candidates, candidate{sess: sess})
			continue
		}
		open, err := s.sessionOpenBefore(ctx, userID, sess, local, loc)
		if err != nil {
			continue
		}
		if open || !live {
			candidates = append(candidates, candidate{sess: sess, open: open})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) == 1 {
		return candidates[0].sess
	}

	closer := func(a, b candidate) bool {
		da, db := local.Sub(a.sess.start), local.Sub(b.sess.start)
		if da < 0 {
			da = -da
		}
		if db < 0 {
			db = -db
		}
		return da < db
	}

	best := candidate{}
	for _, c := range candidates {
		if !c.open {
			continue
		}
		if best.sess == nil || closer(c, best) {
			best = c
		}
	}
	if best.sess != nil {
		return best.sess
	}

	best = candidates[0]
	for _, c := range candidates[1:] {
		if closer(c, best) {
			best = c
		}
	}
	return best.sess
}

// sessionOpenBefore melaporkan apakah sesi `sess` punya check-in TANPA
// check-out di antara baris yang terjadi SEBELUM `asOf` (strict) — baris pada
// atau setelah `asOf`, termasuk baris yang sedang dievaluasi sendiri, tidak
// dihitung. Lihat resolveCrossingSession untuk alasan memakai `asOf` dan
// bukan status akhir di DB.
//
// Urutan di bawah PENTING untuk menghindari rekursi tanpa henti: filter
// `OccurredAt.Before(asOf)` dijalankan SEBELUM disambiguasi kepemilikan
// (bukan sesudah). Baris yang sedang coba diresolusi pemanggil sendiri (mis.
// check-out yang pas diresolusi lagi pada `asOf` yang sama) punya
// OccurredAt >= asOf, jadi sudah terbuang sebelum resolveCrossingSession
// dipanggil lagi untuknya — rekursi hanya pernah terjadi pada baris yang
// Occurred STRICTLY sebelum `asOf`, jadi setiap level rekursi memakai asOf
// yang strictly lebih kecil dan pasti berhenti (dibatasi baris paling awal
// di DB). Disambiguasi kepemilikan (bukan rawSessionRecords mentah) tetap
// perlu dipertahankan di sini: tanpanya, baris sesi TETANGGA yang jendelanya
// tumpang tindih (aturan §5, shift sangat panjang) bisa salah dihitung milik
// `sess` — review S4 #64 fix round.
func (s *AttendanceService) sessionOpenBefore(ctx context.Context, userID string, sess *shiftSession, asOf time.Time, loc *time.Location) (bool, error) {
	raw, err := s.rawSessionRecords(ctx, userID, sess, loc)
	if err != nil {
		return false, err
	}
	checkedIn, checkedOut := false, false
	for _, a := range raw {
		if !a.OccurredAt.Before(asOf) {
			continue
		}
		owner := s.resolveCrossingSession(ctx, userID, a.OccurredAt, loc, false)
		if owner == nil || !owner.anchor.Equal(sess.anchor) {
			continue
		}
		switch a.Type {
		case domain.AttendanceCheckIn:
			checkedIn = true
		case domain.AttendanceCheckOut:
			checkedOut = true
		}
	}
	return checkedIn && !checkedOut, nil
}

// attendanceWindow mengembalikan baris absensi yang relevan untuk waktu lokal
// `now`. Tanpa sesi lintas tengah malam yang berlaku, ini hanya baris tanggal
// kalender hari ini — perilaku lama, tidak berubah, MINUS baris yang
// sebenarnya milik sesi lintas tengah malam semalam yang sudah tertutup
// (lihat sessionForAnchor/temuan #4). Dengan sesi lintas tengah malam yang
// berlaku saat ini, dikembalikan baris milik sesi itu saja (sessionRecords),
// bukan seluruh dua hari kalender penuh, karena dua shift malam berturut-turut
// berbagi tanggal kalender yang sama untuk check-out pagi sesi pertama dan
// check-in sesi kedua (temuan #1).
//
// `live` diteruskan ke resolveCrossingSession: true saat MEMPROSES check-in/
// check-out baru (CheckIn/CheckOut — baris belum tersimpan, sesi yang sudah
// tertutup TIDAK boleh menyerap baris baru, temuan #4); false saat MEMBACA
// status (Today — sesi yang baru saja ditutup tetap harus tampil, bukan
// hilang begitu check-out-nya tersimpan, temuan #3).
//
// Check-out di luar windowEnd (batas keras, keputusan owner 2026-11-29)
// membuat resolveCrossingSession mengembalikan nil di sini juga, sehingga
// jalur lama di bawah berlaku: baris tanggal kalender hari ini saja — yang
// pada kasus check-out pagi lanjut (tanpa check-in hari itu) membuat
// CheckOut() menolaknya sebagai ErrCheckOutBeforeCheckIn, PERSIS yang
// diminta: sesi semalam tetap terbuka, tidak ditutup diam-diam.
func (s *AttendanceService) attendanceWindow(ctx context.Context, userID string, now time.Time, loc *time.Location, live bool) ([]domain.Attendance, error) {
	today := now.In(loc)
	if sess := s.resolveCrossingSession(ctx, userID, now, loc, live); sess != nil {
		rows, err := s.sessionRecords(ctx, userID, sess, loc)
		if err != nil {
			return nil, err
		}
		// Baris kalender SESUDAH sesi ditutup (mis. check-in 07:00 setelah
		// check-out 06:10) tetap harus terlihat di Today — atribusinya sama
		// dengan jalur tulis dan riwayat (review putaran 4 temuan #1).
		tail, err := s.calendarRowsAfter(ctx, userID, sess, loc)
		if err != nil {
			return nil, err
		}
		merged := append(rows, tail...)
		// Urut kronologis: baris kalender sesudah sesi tidak boleh muncul
		// mendahului/mengikuti secara keliru di UI (review putaran 6 minor).
		sortAttendanceByTime(merged)
		return merged, nil
	}
	list, err := s.repo.ListByUserDate(ctx, userID, today, loc)
	if err != nil {
		return nil, err
	}
	return s.filterCalendarRows(ctx, userID, list, today, loc), nil
}

// clockOnDate menempelkan jam "HH:MM" ke tanggal lokal yang diberikan.
func clockOnDate(day time.Time, hhmm string) (time.Time, bool) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, day.Location()), true
}

// statusFor derives on_time/late for a check-in without a usable shift. With
// work_start configured, a check-in is late only on a workday and only after
// work_start + late_grace_minutes. Settings are read on every call so changes
// apply without a restart. Without them (no provider, read error, work_start
// empty or invalid) the legacy CUTOFF_HOUR rule applies: at or before
// cutoffHour:00 (local) is on time.
func (s *AttendanceService) statusFor(ctx context.Context, now time.Time, loc *time.Location) domain.AttendanceStatus {
	local := now.In(loc)
	cutoff := time.Date(local.Year(), local.Month(), local.Day(), s.cutoffHour, 0, 0, 0, loc)
	if s.settings != nil {
		if st, err := s.settings.Get(ctx); err == nil && st.WorkStartSet {
			if start, ok := clockOnDate(local, st.WorkStart); ok {
				if !isWorkday(st.Workdays, local) {
					return domain.StatusOnTime
				}
				cutoff = start.Add(time.Duration(st.LateGraceMinutes) * time.Minute)
			}
		}
	}
	if local.After(cutoff) {
		return domain.StatusLate
	}
	return domain.StatusOnTime
}

// scheduledStart mengembalikan jadwal masuk pegawai pada tanggal lokal `day`
// dengan urutan yang sama seperti checkInStatus: shift yang berlaku, lalu
// work_start pada hari kerja. ok=false bila tidak ada jadwal (hari non-kerja,
// atau work_start kosong/tidak valid/tidak terbaca).
func (s *AttendanceService) scheduledStart(ctx context.Context, userID string, day time.Time) (time.Time, bool) {
	if sh := s.shiftOnDate(ctx, userID, day); sh != nil {
		if start, ok := clockOnDate(day, sh.StartTime); ok {
			return start, true
		}
	}
	if s.settings == nil {
		return time.Time{}, false
	}
	st, err := s.settings.Get(ctx)
	if err != nil || !st.WorkStartSet || !isWorkday(st.Workdays, day) {
		return time.Time{}, false
	}
	return clockOnDate(day, st.WorkStart)
}

// isWorkday melaporkan apakah tanggal lokal `day` ada di daftar "mon".."sun".
func isWorkday(workdays []string, day time.Time) bool {
	return slices.Contains(workdays, strings.ToLower(day.Weekday().String()[:3]))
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
