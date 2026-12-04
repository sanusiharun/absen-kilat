package service

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// Table adalah satu tabel laporan: dipakai untuk tampilan JSON maupun ekspor.
type Table struct {
	Title   string     `json:"title"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// EmployeeReportService menyusun laporan cuti, lembur, dan ringkasan pegawai.
// Semua pembacaan menerima ReportScope sehingga supervisor hanya melihat timnya.
type EmployeeReportService struct {
	reports     *repo.ReportRepository
	users       *repo.UserRepository
	attendances *repo.AttendanceRepository
	shifts      *repo.ShiftRepository
}

func NewEmployeeReportService(reports *repo.ReportRepository, users *repo.UserRepository,
	attendances *repo.AttendanceRepository, shifts *repo.ShiftRepository) *EmployeeReportService {
	return &EmployeeReportService{reports: reports, users: users, attendances: attendances, shifts: shifts}
}

// reportRange memakai batas yang sama dengan laporan yang ada: MaxReportDays di
// layar, MaxExportDays untuk ekspor. Tanggal setelah hari ini boleh karena cuti
// dan jadwal sah berada di masa depan.
func reportRange(fromRaw, toRaw string, maxDays int) (time.Time, time.Time, error) {
	from, to, err := parseDateRange(fromRaw, toRaw, exportLocation)
	if err != nil {
		return from, to, err
	}
	if days := inclusiveDays(from, to); days > maxDays {
		return from, to, pkgerrors.Validation("range",
			fmt.Sprintf("rentang maksimum %d hari, diminta %d", maxDays, days))
	}
	return from, to, nil
}

// Leave adalah laporan cuti yang beririsan dengan rentang tanggal.
func (s *EmployeeReportService) Leave(ctx context.Context, scope ReportScope, from, to string, maxDays int) (Table, error) {
	if _, _, err := reportRange(from, to, maxDays); err != nil {
		return Table{}, err
	}
	return s.leave(ctx, repo.ReportFilter{From: from, To: to, ManagerID: scope.managerIDValue()})
}

// Overtime adalah laporan lembur dengan tanggal kerja dalam rentang.
func (s *EmployeeReportService) Overtime(ctx context.Context, scope ReportScope, from, to string, maxDays int) (Table, error) {
	if _, _, err := reportRange(from, to, maxDays); err != nil {
		return Table{}, err
	}
	return s.overtime(ctx, repo.ReportFilter{From: from, To: to, ManagerID: scope.managerIDValue()})
}

func (s *EmployeeReportService) leave(ctx context.Context, f repo.ReportFilter) (Table, error) {
	rows, err := s.reports.LeaveRows(ctx, f)
	if err != nil {
		return Table{}, err
	}
	return Table{Title: "Cuti", Rows: rows, Columns: []string{
		"tanggal_mulai", "tanggal_selesai", "nip", "nama", "email", "jenis", "total_hari", "status", "alasan",
	}}, nil
}

func (s *EmployeeReportService) overtime(ctx context.Context, f repo.ReportFilter) (Table, error) {
	rows, err := s.reports.OvertimeRows(ctx, f)
	if err != nil {
		return Table{}, err
	}
	for _, r := range rows {
		r[4], r[5] = localClock(r[4]), localClock(r[5])
	}
	return Table{Title: "Lembur", Rows: rows, Columns: []string{
		"tanggal", "nip", "nama", "email", "mulai", "selesai", "menit", "status", "alasan",
	}}, nil
}

// localClock mengubah timestamp RFC3339 ke "YYYY-MM-DD HH:MM" Asia/Jakarta.
func localClock(value string) string {
	ts, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return ts.In(exportLocation).Format("2006-01-02 15:04")
}

// Employee menyusun ringkasan satu pegawai. Pegawai di luar cakupan dijawab
// "tidak ditemukan" supaya keberadaannya tidak bocor.
func (s *EmployeeReportService) Employee(ctx context.Context, scope ReportScope, userID, fromRaw, toRaw string, maxDays int) ([]Table, error) {
	from, to, err := reportRange(fromRaw, toRaw, maxDays)
	if err != nil {
		return nil, err
	}
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if scope.ManagerID != nil && u.ManagerID != *scope.ManagerID {
		return nil, pkgerrors.NotFound("user", userID)
	}

	attendance, late, err := s.employeeAttendance(ctx, userID, from, to)
	if err != nil {
		return nil, err
	}
	filter := repo.ReportFilter{From: fromRaw, To: toRaw, UserID: userID}
	leave, err := s.leave(ctx, filter)
	if err != nil {
		return nil, err
	}
	overtime, err := s.overtime(ctx, filter)
	if err != nil {
		return nil, err
	}
	assignments, err := s.shifts.ListAssignments(ctx, "", userID, fromRaw, toRaw)
	if err != nil {
		return nil, err
	}
	schedule := Table{Title: "Jadwal", Columns: []string{"tanggal_mulai", "tanggal_selesai", "kode_shift", "nama_shift"}, Rows: [][]string{}}
	for _, a := range assignments {
		schedule.Rows = append(schedule.Rows, []string{a.StartDate, a.EndDate, a.ShiftCode, a.ShiftName})
	}

	profile := Table{Title: "Profil", Columns: []string{"data", "nilai"}, Rows: [][]string{
		{"nama", u.Name},
		{"email", u.Email},
		{"nip", u.NIP},
		{"kode_pegawai", u.EmployeeCode},
		{"departemen", u.Department},
		{"jabatan", u.Position},
		{"tanggal_bergabung", u.JoinDate},
		{"periode", fromRaw + " s.d. " + toRaw},
	}}
	totals := Table{Title: "Jumlah Data", Columns: []string{"data", "jumlah"}, Rows: [][]string{
		{"catatan_absensi", strconv.Itoa(len(attendance.Rows))},
		{"keterlambatan", strconv.Itoa(len(late.Rows))},
		{"pengajuan_cuti", strconv.Itoa(len(leave.Rows))},
		{"pengajuan_lembur", strconv.Itoa(len(overtime.Rows))},
		{"penugasan_shift", strconv.Itoa(len(schedule.Rows))},
	}}
	return []Table{profile, totals, attendance, late, leave, overtime, schedule}, nil
}

// employeeAttendance mengembalikan seluruh catatan absensi satu pegawai (urut
// lama ke baru) dan subset check-in yang terlambat.
func (s *EmployeeReportService) employeeAttendance(ctx context.Context, userID string, from, to time.Time) (Table, Table, error) {
	columns := []string{"waktu", "tipe", "status", "approval_status", "sumber"}
	all := Table{Title: "Absensi", Columns: columns, Rows: [][]string{}}
	late := Table{Title: "Keterlambatan", Columns: columns, Rows: [][]string{}}
	for offset := 0; ; {
		rows, total, err := s.attendances.ListAdmin(ctx, repo.AdminAttendanceFilter{
			From: from.UTC(), To: to.AddDate(0, 0, 1).UTC(), UserID: userID,
			Limit: exportPageSize, Offset: offset,
		})
		if err != nil {
			return all, late, err
		}
		for _, r := range rows {
			row := []string{localClock(r.OccurredAt), r.Type, r.Status, r.ApprovalStatus, r.Source}
			all.Rows = append(all.Rows, row)
			if r.Type == string(domain.AttendanceCheckIn) && r.Status == string(domain.StatusLate) {
				late.Rows = append(late.Rows, row)
			}
		}
		offset += len(rows)
		if len(rows) == 0 || offset >= total {
			break
		}
	}
	slices.Reverse(all.Rows)
	slices.Reverse(late.Rows)
	return all, late, nil
}

// records meratakan tabel menjadi baris ekspor. Lebih dari satu tabel diberi
// baris judul dan dipisah baris kosong.
func records(tables []Table) [][]string {
	var out [][]string
	for i, t := range tables {
		if len(tables) > 1 {
			if i > 0 {
				out = append(out, []string{})
			}
			out = append(out, []string{t.Title})
		}
		out = append(out, t.Columns)
		out = append(out, t.Rows...)
	}
	return out
}

// WriteTablesCSV menulis tabel sebagai CSV dengan sel yang sudah dinetralkan
// dari formula injection.
func WriteTablesCSV(w io.Writer, tables []Table) error {
	cw := csv.NewWriter(w)
	for _, record := range records(tables) {
		safe := make([]string, len(record))
		for i, value := range record {
			safe[i] = sanitizeCSVCell(value)
		}
		if err := cw.Write(safe); err != nil {
			return fmt.Errorf("reports.WriteTablesCSV: %w", err)
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteTablesXLSX menulis tabel ke satu lembar XLSX.
func WriteTablesXLSX(w io.Writer, tables []Table) error {
	return writeXLSX(w, "Laporan", records(tables))
}
