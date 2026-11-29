package service

import (
	"context"
	"sort"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

// S4's window and attribution rules apply to attendance and the employee's
// current shift. The end is exclusive so a subsequent shift can start there.
const shiftSessionBuffer = 2 * time.Hour

type shiftSession struct {
	shift       *domain.Shift
	anchor      time.Time
	start       time.Time
	end         time.Time
	windowStart time.Time
	windowEnd   time.Time
	checkedIn   bool
	closed      bool
	records     []domain.Attendance
}

type attendanceDay struct {
	shift    *domain.Shift
	sessions []*shiftSession
	records  []domain.Attendance
}

func (d *attendanceDay) current(now time.Time) ([]domain.Attendance, *shiftSession) {
	if session := d.resolveCrossingSession(now, false); session != nil {
		return session.records, session
	}
	return d.records, nil
}

// resolveCrossingSession prefers an unpaired check-in in overlapping windows.
// Otherwise use the nearest start. A previous date with no check-in only
// represents the scheduled shift until its nominal end.
func (d *attendanceDay) resolveCrossingSession(at time.Time, requireCheckIn bool) *shiftSession {
	var best *shiftSession
	for _, session := range d.sessions {
		if session.closed || at.Before(session.windowStart) || !at.Before(session.windowEnd) {
			continue
		}
		if !session.checkedIn && (requireCheckIn || !at.Before(session.end)) {
			continue
		}
		if best == nil ||
			(session.checkedIn && !best.checkedIn) ||
			(session.checkedIn == best.checkedIn && at.Sub(session.start).Abs() < at.Sub(best.start).Abs()) {
			best = session
		}
	}
	return best
}

// loadAttendanceDay assembles the user's attendance day. propagateShiftErr
// controls what happens on a real shift-repo failure (not a plain "no
// shift" outcome): recording attendance (CheckIn/CheckOut) must stay
// fail-open and fall back to CUTOFF_HOUR per TestShiftProviderErrorFallsBackToCutoff,
// while a pure shift query (ShiftToday) must fail closed so the caller sees
// a 500 instead of a misleading empty schedule.
func (s *AttendanceService) loadAttendanceDay(ctx context.Context, userID string, at time.Time, loc *time.Location, history, propagateShiftErr bool) (*attendanceDay, error) {
	shiftOn := func(d time.Time) (*domain.Shift, error) {
		sh, err := s.shiftOnDate(ctx, userID, d)
		if err != nil && !propagateShiftErr {
			return nil, nil
		}
		return sh, err
	}
	local := at.In(loc)
	date := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	todayShift, err := shiftOn(date)
	if err != nil {
		return nil, err
	}
	day := &attendanceDay{shift: todayShift}
	first, last := date, date
	if s.shifts != nil {
		// A late end plus its buffer can reach two dates after the anchor.
		// An early start can open the next anchor's window on this date.
		next, err := shiftOn(date.AddDate(0, 0, 2))
		if err != nil {
			return nil, err
		}
		for offset := 1; offset >= -2; offset-- {
			anchor := date.AddDate(0, 0, offset)
			shift := day.shift
			if offset != 0 {
				shift, err = shiftOn(anchor)
				if err != nil {
					return nil, err
				}
			}
			session := newShiftSession(anchor, shift, next)
			next = shift
			if session == nil {
				continue
			}
			day.sessions = append(day.sessions, session)
			if session.windowStart.Before(first) {
				start := session.windowStart
				first = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
			}
			if history && anchor.Equal(date) {
				last = session.windowEnd
			}
		}
	}

	// Replay in chronological order so each checkout closes its own check-in's
	// session before later records are considered, including in overlap windows.
	for cursor := first; !cursor.After(last); cursor = cursor.AddDate(0, 0, 1) {
		rows, err := s.repo.ListByUserDate(ctx, userID, cursor, loc)
		if err != nil {
			return day, err
		}
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].OccurredAt.Equal(rows[j].OccurredAt) {
				return rows[i].Type == domain.AttendanceCheckIn && rows[j].Type == domain.AttendanceCheckOut
			}
			return rows[i].OccurredAt.Before(rows[j].OccurredAt)
		})
		for _, row := range rows {
			if len(day.sessions) != 0 && !history && row.OccurredAt.After(at) {
				continue
			}
			day.attribute(row, date, loc)
		}
	}
	return day, nil
}

func newShiftSession(anchor time.Time, shift, next *domain.Shift) *shiftSession {
	if shift == nil || !shift.CrossesMidnight {
		return nil
	}
	nextDate := anchor.AddDate(0, 0, 1)
	start, startOK := clockOnDate(anchor, shift.StartTime)
	end, endOK := clockOnDate(nextDate, shift.EndTime)
	if !startOK || !endOK {
		return nil
	}
	windowEnd := end.Add(shiftSessionBuffer)
	if next != nil && next.CrossesMidnight {
		if nextStart, ok := clockOnDate(nextDate, next.StartTime); ok && nextStart.Before(windowEnd) {
			windowEnd = nextStart
		}
	}
	return &shiftSession{
		shift: shift, anchor: anchor, start: start, end: end,
		windowStart: start.Add(-shiftSessionBuffer), windowEnd: windowEnd,
	}
}

func (d *attendanceDay) attribute(row domain.Attendance, date time.Time, loc *time.Location) {
	isCheckout := row.Type == domain.AttendanceCheckOut
	session := d.resolveCrossingSession(row.OccurredAt, isCheckout)
	local := row.OccurredAt.In(loc)
	owner := local.Format(time.DateOnly)
	if session != nil {
		if isCheckout {
			row.EarlyLeave = isEarlyLeave(nil, session, local)
			session.closed = true
		} else {
			session.checkedIn = true
		}
		session.records = append(session.records, row)
		owner = session.anchor.Format(time.DateOnly)
	} else if isCheckout && owner == date.Format(time.DateOnly) {
		row.EarlyLeave = isEarlyLeave(d.shift, nil, local)
	}
	if owner == date.Format(time.DateOnly) {
		d.records = append(d.records, row)
	}
}
