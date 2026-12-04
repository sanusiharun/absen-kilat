package service

import (
	"context"
	"math"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// Status baris absensi tim.
const (
	TeamIn     = "in"
	TeamLate   = "late"
	TeamOut    = "out"
	TeamAbsent = "absent"
	TeamLeave  = "leave"
)

// TeamAttendanceRow adalah keadaan satu pegawai pada satu tanggal.
type TeamAttendanceRow struct {
	User           domain.User
	Status         string
	ScheduledStart *time.Time // nil bila tidak ada jadwal pada tanggal itu
	CheckIn        *domain.Attendance
	CheckOut       *domain.Attendance
	// DeltaMinutes = jam masuk aktual dikurangi jadwal masuk, dibulatkan ke
	// atas (positif = sesudah jadwal), sehingga telat selalu > grace. nil bila
	// tidak ada jadwal atau tidak ada check-in.
	DeltaMinutes *int
}

// SetTeamSources memasang sumber data yang dibutuhkan TeamAttendance.
func (s *AdminService) SetTeamSources(attendance *AttendanceService, leaves *repo.LeaveRepository) {
	s.teamAttendance = attendance
	s.teamLeaves = leaves
}

// TeamAttendance mengembalikan satu baris per pegawai aktif dalam cakupan
// pemanggil pada tanggal `date` (YYYY-MM-DD, "" = hari ini), terurut seperti
// daftar pengguna sumbernya. status "" = semua.
//
// Urutan status: ada check-in → out (sudah check-out), late, atau in; tanpa
// check-in → leave (cuti disetujui) atau absent.
//
// ponytail: beberapa query per pegawai; ganti dengan query batch bila tim
// sudah ratusan orang.
func (s *AdminService) TeamAttendance(ctx context.Context, scope ReportScope, loc *time.Location, date, status string) ([]TeamAttendanceRow, error) {
	switch status {
	case "", TeamIn, TeamLate, TeamOut, TeamAbsent, TeamLeave:
	default:
		return nil, pkgerrors.Validation("status", "must be in, late, out, absent, or leave")
	}
	if date == "" {
		date = time.Now().In(loc).Format(time.DateOnly)
	}
	day, err := time.ParseInLocation(time.DateOnly, date, loc)
	if err != nil {
		return nil, pkgerrors.Validation("date", "must be YYYY-MM-DD")
	}

	var users []domain.User
	if scope.ManagerID != nil {
		users, err = s.users.ListByManager(ctx, *scope.ManagerID)
	} else {
		users, err = s.users.ListAll(ctx)
	}
	if err != nil {
		return nil, err
	}

	out := make([]TeamAttendanceRow, 0, len(users))
	for _, u := range users {
		if !u.IsActive {
			continue
		}
		row, err := s.teamRow(ctx, u, day, loc)
		if err != nil {
			return nil, err
		}
		if status == "" || row.Status == status {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *AdminService) teamRow(ctx context.Context, u domain.User, day time.Time, loc *time.Location) (TeamAttendanceRow, error) {
	row := TeamAttendanceRow{User: u, Status: TeamAbsent}
	// ListByDate sudah mengatribusikan sesi shift lintas tengah malam ke
	// tanggal mulainya; barisnya terurut kronologis.
	records, err := s.teamAttendance.ListByDate(ctx, u.ID, day, loc)
	if err != nil {
		return row, err
	}
	for i := range records {
		switch a := &records[i]; {
		case a.Type == domain.AttendanceCheckIn && row.CheckIn == nil:
			row.CheckIn = a
		case a.Type == domain.AttendanceCheckOut && row.CheckIn != nil:
			row.CheckOut = a
		}
	}
	if start, ok := s.teamAttendance.scheduledStart(ctx, u.ID, day); ok {
		row.ScheduledStart = &start
		if row.CheckIn != nil {
			delta := int(math.Ceil(row.CheckIn.OccurredAt.Sub(start).Minutes()))
			row.DeltaMinutes = &delta
		}
	}
	switch {
	case row.CheckOut != nil:
		row.Status = TeamOut
	case row.CheckIn != nil && row.CheckIn.Status == domain.StatusLate:
		row.Status = TeamLate
	case row.CheckIn != nil:
		row.Status = TeamIn
	default:
		date := day.Format(time.DateOnly)
		leaves, err := s.teamLeaves.ListOverlapping(ctx, u.ID, date, date)
		if err != nil {
			return row, err
		}
		for _, l := range leaves {
			if l.Status == domain.LeaveApproved {
				row.Status = TeamLeave
			}
		}
	}
	return row, nil
}
