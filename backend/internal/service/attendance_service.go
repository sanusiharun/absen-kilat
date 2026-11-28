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
	list, err := s.attendanceWindow(ctx, in.UserID, now, loc)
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
	list, err := s.attendanceWindow(ctx, in.UserID, now, loc)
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
	list, err := s.attendanceWindow(ctx, userID, now, loc)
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
		return s.sessionRecords(ctx, userID, sess, loc)
	}
	list, err := s.repo.ListByUserDate(ctx, userID, day, loc)
	if err != nil {
		return nil, err
	}
	// Buang baris yang jatuh pada tanggal kalender `day` tapi sebenarnya
	// milik sesi lintas tengah malam yang dimulai KEMARIN (mis. check-out
	// pagi dari shift malam semalam) — baris itu sudah dikembalikan di atas
	// saat anchor-nya (kemarin) yang diminta.
	prev := s.sessionForAnchor(ctx, userID, day.AddDate(0, 0, -1), loc)
	if prev == nil {
		return list, nil
	}
	var filtered []domain.Attendance
	for _, a := range list {
		if a.OccurredAt.Before(prev.windowStart) || !a.OccurredAt.Before(prev.windowEnd) {
			filtered = append(filtered, a)
		}
	}
	return filtered, nil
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
func (s *AttendanceService) checkInStatus(ctx context.Context, userID string, now time.Time, loc *time.Location) domain.AttendanceStatus {
	local := now.In(loc)
	if sess := s.resolveCrossingSession(ctx, userID, now, loc); sess != nil {
		if local.After(sess.start.Add(time.Duration(sess.shift.GraceMinutes) * time.Minute)) {
			return domain.StatusLate
		}
		return domain.StatusOnTime
	}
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
// ditugaskan. Nilai ini TURUNAN (tidak disimpan): kolom attendances.status
// dibatasi CHECK ('on_time','late') oleh migrasi 001, sehingga menulis status
// 'early_leave' akan gagal di DB nyata.
//
// Tanpa penugasan shift — atau bila shift tidak dapat dipakai (nonaktif,
// penugasan ganda, atau data shift tidak terbaca) — fungsi ini mengembalikan
// false, yaitu perilaku lama dipertahankan.
func (s *AttendanceService) isEarlyLeave(ctx context.Context, userID string, now time.Time, loc *time.Location) bool {
	local := now.In(loc)
	if sess := s.resolveCrossingSession(ctx, userID, now, loc); sess != nil {
		// Proposal §3.3: early-leave diukur dari end_time DIKURANGI grace_minutes
		// (sama seperti jalur shift biasa seharusnya — lihat S4 review #64).
		threshold := sess.end.Add(-time.Duration(sess.shift.GraceMinutes) * time.Minute)
		return local.Before(threshold)
	}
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

// earlyCheckInWindow membatasi seberapa jauh SEBELUM start_time sebuah
// check-in masih dianggap bagian dari sesi lintas tengah malam yang akan
// dimulai malam itu (dipakai rumus telat start_time+grace), bukan jatuh ke
// CUTOFF_HOUR lama. Proposal shift-247-s1s2 tidak menetapkan nilai ini;
// 2 jam dipilih sebagai keputusan konservatif sementara — PERLU KONFIRMASI
// product owner bila nilai yang dimaksud berbeda (lihat review S4 #64 temuan
// #3). Tanpa batas ini, jam-jam dini hari yang sebenarnya milik sesi KEMARIN
// bisa salah diklaim sebagai "datang sangat awal" untuk sesi hari ini.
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
}

// sessionForAnchor menghitung sesi lintas tengah malam yang dimulai pada
// tanggal lokal `anchor`, bila pegawai punya penugasan shift lintas tengah
// malam pada tanggal itu. nil bila tidak ada penugasan lintas tengah malam
// pada tanggal tersebut.
func (s *AttendanceService) sessionForAnchor(ctx context.Context, userID string, anchor time.Time, loc *time.Location) *shiftSession {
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
	windowEnd := localMidnight(anchor.AddDate(0, 0, 2), loc) // batas longgar default: akhir tanggal anchor+1.
	if nextSh := s.shiftOnDate(ctx, userID, anchor.AddDate(0, 0, 1)); nextSh != nil && nextSh.CrossesMidnight {
		if nextStart, ok := clockOnDate(anchor.AddDate(0, 0, 1), nextSh.StartTime); ok {
			// Besok juga memulai sesi lintas tengah malam baru: hentikan
			// jendela sesi ini SEBELUM jendela awal sesi berikutnya agar
			// check-in/check-out keduanya tidak saling tumpang tindih.
			if nextWindowStart := nextStart.Add(-earlyCheckInWindow); nextWindowStart.Before(windowEnd) {
				windowEnd = nextWindowStart
			}
		}
	}
	return &shiftSession{shift: sh, anchor: anchor, start: start, end: end, windowStart: windowStart, windowEnd: windowEnd}
}

// sessionRecords mengembalikan baris absensi milik sesi `sess`: diambil dari
// tanggal anchor dan anchor+1 (satu-satunya tanggal kalender yang bisa
// ditempati sesi lintas tengah malam), lalu difilter ke jendela
// [windowStart, windowEnd) sesi tersebut supaya baris milik sesi tetangga
// tidak ikut terbawa.
func (s *AttendanceService) sessionRecords(ctx context.Context, userID string, sess *shiftSession, loc *time.Location) ([]domain.Attendance, error) {
	day1, err := s.repo.ListByUserDate(ctx, userID, sess.anchor, loc)
	if err != nil {
		return nil, err
	}
	day2, err := s.repo.ListByUserDate(ctx, userID, sess.anchor.AddDate(0, 0, 1), loc)
	if err != nil {
		return nil, err
	}
	var out []domain.Attendance
	for _, a := range append(day1, day2...) {
		if !a.OccurredAt.Before(sess.windowStart) && a.OccurredAt.Before(sess.windowEnd) {
			out = append(out, a)
		}
	}
	return out, nil
}

// resolveCrossingSession mencari shift lintas tengah malam yang sedang
// berlaku pada waktu lokal `now`: baik sesi yang baru mulai malam ini (anchor
// = hari ini, termasuk datang awal dalam earlyCheckInWindow sebelum
// start_time) maupun sesi yang dimulai kemarin dan belum ditutup check-out
// (anchor = kemarin, dipakai saat check-out pagi atau lembur). nil berarti
// tidak ada sesi lintas tengah malam yang relevan saat ini; pemanggil jatuh
// ke jalur lama (shiftForDate biasa / CUTOFF_HOUR).
func (s *AttendanceService) resolveCrossingSession(ctx context.Context, userID string, now time.Time, loc *time.Location) *shiftSession {
	if s.shifts == nil {
		return nil
	}
	local := now.In(loc)

	if sess := s.sessionForAnchor(ctx, userID, local, loc); sess != nil &&
		!local.Before(sess.windowStart) && local.Before(sess.windowEnd) {
		return sess
	}

	yesterday := local.AddDate(0, 0, -1)
	if sess := s.sessionForAnchor(ctx, userID, yesterday, loc); sess != nil && local.Before(sess.windowEnd) {
		open, err := s.sessionStillOpen(ctx, userID, sess, loc)
		if err == nil && open {
			return sess
		}
	}
	return nil
}

// sessionStillOpen melaporkan apakah sesi `sess` belum ditutup check-out:
// relevan hanya bila sudah ada check-in (tanpa check-in tidak ada sesi untuk
// dilanjutkan) dan belum ada check-out di dalam jendela sesi itu — termasuk
// check-out yang tersimpan setelah tengah malam pada tanggal anchor+1.
// Mencegah check-in/check-out baru pada hari lain salah dikira kelanjutan
// sesi malam yang sudah selesai (review S4 #64 temuan #4).
func (s *AttendanceService) sessionStillOpen(ctx context.Context, userID string, sess *shiftSession, loc *time.Location) (bool, error) {
	list, err := s.sessionRecords(ctx, userID, sess, loc)
	if err != nil {
		return false, err
	}
	checkedIn, checkedOut := false, false
	for _, a := range list {
		switch a.Type {
		case domain.AttendanceCheckIn:
			checkedIn = true
		case domain.AttendanceCheckOut:
			checkedOut = true
		}
	}
	return checkedIn && !checkedOut, nil
}

// localMidnight mengembalikan tengah malam lokal (00:00) pada tanggal `day`.
func localMidnight(day time.Time, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
}

// attendanceWindow mengembalikan baris absensi yang relevan untuk pencocokan
// check-in/check-out pada waktu lokal `now`. Tanpa sesi lintas tengah malam
// yang berlaku, ini hanya baris tanggal kalender hari ini — perilaku lama,
// tidak berubah, MINUS baris yang sebenarnya milik sesi lintas tengah malam
// semalam yang sudah tertutup (lihat sessionForAnchor/temuan #4). Dengan
// sesi lintas tengah malam yang berlaku saat ini, dikembalikan baris milik
// sesi itu saja (sessionRecords), bukan seluruh dua hari kalender penuh,
// karena dua shift malam berturut-turut berbagi tanggal kalender yang sama
// untuk check-out pagi sesi pertama dan check-in sesi kedua (temuan #1).
func (s *AttendanceService) attendanceWindow(ctx context.Context, userID string, now time.Time, loc *time.Location) ([]domain.Attendance, error) {
	today := now.In(loc)
	if sess := s.resolveCrossingSession(ctx, userID, now, loc); sess != nil {
		return s.sessionRecords(ctx, userID, sess, loc)
	}
	list, err := s.repo.ListByUserDate(ctx, userID, today, loc)
	if err != nil {
		return nil, err
	}
	prev := s.sessionForAnchor(ctx, userID, today.AddDate(0, 0, -1), loc)
	if prev == nil {
		return list, nil
	}
	var filtered []domain.Attendance
	for _, a := range list {
		if a.OccurredAt.Before(prev.windowStart) || !a.OccurredAt.Before(prev.windowEnd) {
			filtered = append(filtered, a)
		}
	}
	return filtered, nil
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
