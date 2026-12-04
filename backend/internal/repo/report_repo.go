package repo

import (
	"context"
	"database/sql"
	"fmt"
)

// ReportRepository membaca baris laporan cuti dan lembur.
type ReportRepository struct{ db *sql.DB }

func NewReportRepository(db *sql.DB) *ReportRepository { return &ReportRepository{db: db} }

// ReportFilter membatasi baris laporan. From/To (YYYY-MM-DD) inklusif.
// ManagerID dan UserID kosong berarti tanpa filter.
type ReportFilter struct {
	From, To  string
	ManagerID string
	UserID    string
}

func (f ReportFilter) args() []any {
	return []any{f.To, f.From, f.ManagerID, f.ManagerID, f.UserID, f.UserID}
}

// LeaveRows mengembalikan cuti (semua status) yang beririsan dengan rentang.
// Kolom: mulai, selesai, nip, nama, email, jenis, hari, status, alasan.
func (r *ReportRepository) LeaveRows(ctx context.Context, f ReportFilter) ([][]string, error) {
	return r.rows(ctx, `
		SELECT l.start_date, l.end_date, COALESCE(u.nip,''), u.name, u.email,
			COALESCE(t.name, l.leave_type), CAST(l.total_days AS TEXT), l.status, COALESCE(l.reason,'')
		FROM leaves l
		JOIN users u ON u.id = l.user_id
		LEFT JOIN leave_types t ON t.code = l.leave_type
		WHERE l.start_date <= ? AND l.end_date >= ?
		  AND (? = '' OR u.manager_id = ?) AND (? = '' OR l.user_id = ?)
		ORDER BY l.start_date, u.name, l.id`, 9, f.args())
}

// OvertimeRows mengembalikan lembur (semua status) dengan work_date dalam rentang.
// Kolom: tanggal, nip, nama, email, mulai, selesai, menit, status, alasan.
func (r *ReportRepository) OvertimeRows(ctx context.Context, f ReportFilter) ([][]string, error) {
	return r.rows(ctx, `
		SELECT o.work_date, COALESCE(u.nip,''), u.name, u.email, o.start_at, o.end_at,
			CAST(o.minutes AS TEXT), o.status, COALESCE(o.reason,'')
		FROM overtimes o
		JOIN users u ON u.id = o.user_id
		WHERE o.work_date <= ? AND o.work_date >= ?
		  AND (? = '' OR u.manager_id = ?) AND (? = '' OR o.user_id = ?)
		ORDER BY o.work_date, u.name, o.start_at, o.id`, 9, f.args())
}

func (r *ReportRepository) rows(ctx context.Context, query string, width int, args []any) ([][]string, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("repo.ReportRepository: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := [][]string{}
	for rows.Next() {
		row := make([]string, width)
		dest := make([]any, width)
		for i := range row {
			dest[i] = &row[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("repo.ReportRepository: scan: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repo.ReportRepository: %w", err)
	}
	return out, nil
}
