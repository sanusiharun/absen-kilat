package repo

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

// ShiftRepository adalah implementasi SQLite untuk shift dan penugasannya.
type ShiftRepository struct {
	db *sql.DB
}

// NewShiftRepository creates a ShiftRepository.
func NewShiftRepository(db *sql.DB) *ShiftRepository { return &ShiftRepository{db: db} }

// constShiftCodeIndex adalah nama index unik lower(code) pada tabel shifts.
const constShiftCodeIndex = "idx_shifts_code"

// wrapShiftErr memetakan pelanggaran unique index kode ke error domain agar
// handler dapat menjawab 400 VALIDATION tanpa mencocokkan string SQLite sendiri.
func wrapShiftErr(op string, err error) error {
	if err != nil && strings.Contains(err.Error(), constShiftCodeIndex) {
		return fmt.Errorf("shift.%s: %w", op, domain.ErrShiftCodeExists)
	}
	return fmt.Errorf("shift.%s: %w", op, err)
}

// CreateShift menyimpan definisi shift baru.
func (r *ShiftRepository) CreateShift(ctx context.Context, s *domain.Shift) error {
	if s.ID == "" {
		s.ID = uuid.NewString()
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO shifts (id, code, name, start_time, end_time, crosses_midnight,
		                     grace_minutes, break_minutes, location_id, active, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, s.Code, s.Name, s.StartTime, s.EndTime, boolToInt(s.CrossesMidnight),
		s.GraceMinutes, s.BreakMinutes, nullable(s.LocationID), boolToInt(s.Active), fmtTime(s.CreatedAt))
	if err != nil {
		return wrapShiftErr("CreateShift", err)
	}
	return nil
}

// ListShifts mengembalikan semua shift, urut kode.
func (r *ShiftRepository) ListShifts(ctx context.Context) ([]domain.Shift, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, code, name, start_time, end_time, crosses_midnight, grace_minutes,
		        break_minutes, COALESCE(location_id,''), active, created_at
		   FROM shifts ORDER BY code`)
	if err != nil {
		return nil, fmt.Errorf("shift.ListShifts: %w", err)
	}
	defer rows.Close()

	var out []domain.Shift
	for rows.Next() {
		var s domain.Shift
		var crosses, active int
		var createdAt string
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.StartTime, &s.EndTime, &crosses,
			&s.GraceMinutes, &s.BreakMinutes, &s.LocationID, &active, &createdAt); err != nil {
			return nil, fmt.Errorf("shift.ListShifts: scan: %w", err)
		}
		s.CrossesMidnight = crosses == 1
		s.Active = active == 1
		s.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, s)
	}
	return out, rows.Err()
}

// FindShiftByID mengembalikan satu shift atau domain.ErrShiftNotFound.
func (r *ShiftRepository) FindShiftByID(ctx context.Context, id string) (*domain.Shift, error) {
	var s domain.Shift
	var crosses, active int
	var createdAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, code, name, start_time, end_time, crosses_midnight, grace_minutes,
		        break_minutes, COALESCE(location_id,''), active, created_at
		   FROM shifts WHERE id = ?`, id).
		Scan(&s.ID, &s.Code, &s.Name, &s.StartTime, &s.EndTime, &crosses,
			&s.GraceMinutes, &s.BreakMinutes, &s.LocationID, &active, &createdAt)
	if err == sql.ErrNoRows {
		return nil, domain.ErrShiftNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("shift.FindShiftByID: %w", err)
	}
	s.CrossesMidnight = crosses == 1
	s.Active = active == 1
	s.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return &s, nil
}

// UpdateShift menyimpan perubahan definisi shift.
func (r *ShiftRepository) UpdateShift(ctx context.Context, s *domain.Shift) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE shifts SET code=?, name=?, start_time=?, end_time=?, crosses_midnight=?,
		        grace_minutes=?, break_minutes=?, location_id=?, active=? WHERE id=?`,
		s.Code, s.Name, s.StartTime, s.EndTime, boolToInt(s.CrossesMidnight),
		s.GraceMinutes, s.BreakMinutes, nullable(s.LocationID), boolToInt(s.Active), s.ID)
	if err != nil {
		return wrapShiftErr("UpdateShift", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("shift.UpdateShift: rows affected: %w", err)
	}
	if n == 0 {
		return domain.ErrShiftNotFound
	}
	return nil
}

// CreateAssignment menyimpan penugasan apa adanya. Aturan bentrok sengaja tidak
// diterapkan di sini (lihat komentar interface di domain.ShiftRepository).
func (r *ShiftRepository) CreateAssignment(ctx context.Context, a *domain.ShiftAssignment) error {
	return createAssignment(ctx, r.db, a)
}

// CreateAssignments persists the roster batch as one unit.
func (r *ShiftRepository) CreateAssignments(ctx context.Context, assignments []domain.ShiftAssignment) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i := range assignments {
		if err := createAssignment(ctx, tx, &assignments[i]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func createAssignment(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, a *domain.ShiftAssignment) error {
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	if a.Source == "" {
		a.Source = "manual"
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO shift_assignments (id, shift_id, user_id, start_date, end_date, source, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.ShiftID, nullable(a.UserID), a.StartDate, a.EndDate, a.Source, a.CreatedBy, fmtTime(a.CreatedAt)); err != nil {
		return fmt.Errorf("shift.CreateAssignment: %w", err)
	}
	return nil
}

// AssignmentsForUser mengembalikan penugasan yang beririsan dengan rentang.
func (r *ShiftRepository) AssignmentsForUser(ctx context.Context, userID, from, to string) ([]domain.ShiftAssignment, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, shift_id, COALESCE(user_id,''), start_date, end_date, source, created_by, created_at
		   FROM shift_assignments
		  WHERE user_id = ? AND start_date <= ? AND end_date >= ?
		  ORDER BY start_date`, userID, to, from)
	if err != nil {
		return nil, fmt.Errorf("shift.AssignmentsForUser: %w", err)
	}
	defer rows.Close()

	var out []domain.ShiftAssignment
	for rows.Next() {
		var a domain.ShiftAssignment
		var createdAt string
		if err := rows.Scan(&a.ID, &a.ShiftID, &a.UserID, &a.StartDate, &a.EndDate, &a.Source, &a.CreatedBy, &createdAt); err != nil {
			return nil, fmt.Errorf("shift.AssignmentsForUser: scan: %w", err)
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListAssignments mengembalikan penugasan roster dengan nama shift dan
// pegawai yang sudah di-join, disaring opsional per shift/user dan beririsan
// dengan [from, to] bila diisi (string kosong = tidak membatasi sisi itu).
func (r *ShiftRepository) ListAssignments(ctx context.Context, shiftID, userID, from, to string) ([]domain.RosterEntry, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT a.id, a.shift_id, COALESCE(a.user_id,''), a.start_date, a.end_date, a.source,
		        a.created_by, a.created_at, s.code, s.name, COALESCE(u.name,'')
		   FROM shift_assignments a
		   JOIN shifts s ON s.id = a.shift_id
		   LEFT JOIN users u ON u.id = a.user_id
		  WHERE (? = '' OR a.shift_id = ?)
		    AND (? = '' OR a.user_id = ?)
		    AND (? = '' OR a.end_date >= ?)
		    AND (? = '' OR a.start_date <= ?)
		  ORDER BY a.start_date, s.code`,
		shiftID, shiftID, userID, userID, from, from, to, to)
	if err != nil {
		return nil, fmt.Errorf("shift.ListAssignments: %w", err)
	}
	defer rows.Close()

	var out []domain.RosterEntry
	for rows.Next() {
		var e domain.RosterEntry
		var createdAt string
		if err := rows.Scan(&e.ID, &e.ShiftID, &e.UserID, &e.StartDate, &e.EndDate, &e.Source,
			&e.CreatedBy, &createdAt, &e.ShiftCode, &e.ShiftName, &e.UserName); err != nil {
			return nil, fmt.Errorf("shift.ListAssignments: scan: %w", err)
		}
		e.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, e)
	}
	return out, rows.Err()
}

// RosterOptions lists active shifts and users without exposing unrelated fields.
func (r *ShiftRepository) RosterOptions(ctx context.Context) (domain.RosterOptions, error) {
	out := domain.RosterOptions{Shifts: []domain.RosterShiftOption{}, Users: []domain.RosterUserOption{}}
	shifts, err := r.ListShifts(ctx)
	if err != nil {
		return out, err
	}
	for _, shift := range shifts {
		if shift.Active {
			out.Shifts = append(out.Shifts, domain.RosterShiftOption{ID: shift.ID, Code: shift.Code, Name: shift.Name})
		}
	}

	rows, err := r.db.QueryContext(ctx, `SELECT id, name FROM users WHERE is_active = 1 ORDER BY name, id`)
	if err != nil {
		return out, fmt.Errorf("shift.RosterOptions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var user domain.RosterUserOption
		if err := rows.Scan(&user.ID, &user.Name); err != nil {
			return out, fmt.Errorf("shift.RosterOptions: %w", err)
		}
		out.Users = append(out.Users, user)
	}
	return out, rows.Err()
}

// DeleteAssignment menghapus satu baris penugasan roster (unassign).
func (r *ShiftRepository) DeleteAssignment(ctx context.Context, id string) error {
	return r.DeleteAssignmentAt(ctx, id, time.Now())
}

// DeleteAssignmentAt checks the session and deletes under the same SQLite write transaction.
func (r *ShiftRepository) DeleteAssignmentAt(ctx context.Context, id string, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var userID, first, last, startClock, endClock string
	var crossing bool
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(a.user_id,''), a.start_date, a.end_date,
		s.active AND s.crosses_midnight, s.start_time, s.end_time
		FROM shift_assignments a JOIN shifts s ON s.id = a.shift_id WHERE a.id = ?`, id).
		Scan(&userID, &first, &last, &crossing, &startClock, &endClock)
	if err == sql.ErrNoRows {
		return domain.ErrAssignmentNotFound
	}
	if err != nil {
		return fmt.Errorf("shift.DeleteAssignment: %w", err)
	}
	if crossing && userID != "" {
		open, err := openRosterSession(ctx, tx, now, userID, first, last, startClock, endClock)
		if err != nil {
			return fmt.Errorf("shift.DeleteAssignment: %w", err)
		}
		if open {
			return domain.ErrAssignmentSessionOpen
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM shift_assignments WHERE id = ?`, id); err != nil {
		return fmt.Errorf("shift.DeleteAssignment: %w", err)
	}
	return tx.Commit()
}

// A two-hour buffer can move the beginning or end of a session across a calendar boundary.
func openRosterSession(ctx context.Context, tx *sql.Tx, now time.Time, userID, first, last, startClock, endClock string) (bool, error) {
	const dateLayout = "2006-01-02"
	const localClock = dateLayout + " 15:04"
	const buffer = 2 * time.Hour
	for offset := -2; offset <= 1; offset++ {
		anchor := now.AddDate(0, 0, offset)
		day := anchor.Format(dateLayout)
		if day < first || day > last {
			continue
		}
		nextDay := anchor.AddDate(0, 0, 1).Format(dateLayout)
		start, err := time.ParseInLocation(localClock, day+" "+startClock, now.Location())
		if err != nil {
			return false, err
		}
		end, err := time.ParseInLocation(localClock, nextDay+" "+endClock, now.Location())
		if err != nil {
			return false, err
		}
		windowStart, windowEnd := start.Add(-buffer), end.Add(buffer)
		// Sesi belum dimulai -> tidak relevan.
		if now.Before(windowStart) {
			continue
		}
		// Lewat jendela sesi BUKAN berarti sesi sudah tutup: pegawai bisa check-out
		// terlambat (lembur). Keputusan buka/tutup diambil di bawah dari data absensi,
		// bukan hanya dari jam — kalau tidak, unassign bisa menghapus penugasan saat
		// sesi masih terbuka (temuan review PR #97).
		_ = windowEnd

		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM shift_assignments
			WHERE user_id = ? AND start_date <= ? AND end_date >= ?`, userID, day, day).Scan(&count); err != nil {
			return false, err
		}
		if count != 1 {
			continue
		}

		var nextClock string
		err = tx.QueryRowContext(ctx, `SELECT MIN(s.start_time) FROM shift_assignments a JOIN shifts s ON s.id = a.shift_id
			WHERE a.user_id = ? AND a.start_date <= ? AND a.end_date >= ?
			HAVING COUNT(*) = 1 AND s.active = 1 AND s.crosses_midnight = 1`, userID, nextDay, nextDay).Scan(&nextClock)
		if err != nil && err != sql.ErrNoRows {
			return false, err
		}
		if err == nil {
			nextStart, err := time.ParseInLocation(localClock, nextDay+" "+nextClock, now.Location())
			if err != nil {
				return false, err
			}
			if !now.Before(nextStart) {
				continue
			}
		}

		// Sesi dianggap TERBUKA hanya bila event terakhir di sesi ini (mulai windowStart,
		// termasuk check-in dini sebelum start_time) adalah check-in yang belum
		// berpasangan check-out. Waktu saja tidak cukup: di dalam jendela tapi pegawai
		// belum check-in berarti tidak ada sesi berjalan yang perlu dilindungi, dan
		// setelah check-out tersimpan sesi sudah tutup walau jam masih di jendela.
		open, err := lastRosterEventIsCheckIn(ctx, tx, userID, windowStart, now)
		if err != nil || open {
			return open, err
		}
	}
	return false, nil
}

func lastRosterEventIsCheckIn(ctx context.Context, tx *sql.Tx, userID string, start, now time.Time) (bool, error) {
	// Prefilter by whole UTC seconds using the indexed column. RFC3339Nano
	// omits trailing zeroes, so strings within a second can sort out of order.
	const secondLayout = "2006-01-02T15:04:05"
	rows, err := tx.QueryContext(ctx, `SELECT type, occurred_at FROM attendances
		WHERE user_id = ? AND occurred_at >= ? AND occurred_at < ?`,
		userID, start.UTC().Format(secondLayout), now.UTC().Add(time.Second).Format(secondLayout))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	var latest time.Time
	var checkedIn bool
	for rows.Next() {
		var kind, timestamp string
		if err := rows.Scan(&kind, &timestamp); err != nil {
			return false, err
		}
		occurredAt, err := time.Parse(time.RFC3339Nano, timestamp)
		if err != nil {
			return false, err
		}
		if occurredAt.Before(start) || occurredAt.After(now) || occurredAt.Before(latest) {
			continue
		}
		// When timestamps tie, an open check-in takes precedence.
		if occurredAt.After(latest) {
			checkedIn = false
		}
		latest = occurredAt
		checkedIn = checkedIn || kind == string(domain.AttendanceCheckIn)
	}
	return checkedIn, rows.Err()
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
