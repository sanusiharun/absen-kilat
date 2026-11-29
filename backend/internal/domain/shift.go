package domain

import (
	"context"
	"fmt"
	"time"
)

// Shift adalah satu definisi jam kerja (mendukung lintas tengah malam).
type Shift struct {
	ID              string
	Code            string
	Name            string
	StartTime       string // HH:MM
	EndTime         string // HH:MM
	CrossesMidnight bool
	GraceMinutes    int
	BreakMinutes    int
	LocationID      string
	Active          bool
	CreatedAt       time.Time
}

// ShiftAssignment menautkan shift ke pegawai pada rentang tanggal (inklusif).
type ShiftAssignment struct {
	ID        string
	ShiftID   string
	UserID    string
	StartDate string // YYYY-MM-DD
	EndDate   string // YYYY-MM-DD
	Source    string // manual | pattern | import
	CreatedBy string
	CreatedAt time.Time
}

// RosterEntry adalah ShiftAssignment dengan nama shift dan pegawai yang sudah
// di-join, dipakai khusus untuk tampilan roster admin (GET /admin/roster).
type RosterEntry struct {
	ShiftAssignment
	ShiftCode string
	ShiftName string
	UserName  string
}

// RosterOptions contains the minimal data required by the assignment form.
type RosterOptions struct {
	Shifts []RosterShiftOption `json:"shifts"`
	Users  []RosterUserOption  `json:"users"`
}

type RosterShiftOption struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type RosterUserOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ShiftRepository menyimpan shift dan penugasannya.
type ShiftRepository interface {
	CreateShift(ctx context.Context, s *Shift) error
	ListShifts(ctx context.Context) ([]Shift, error)
	FindShiftByID(ctx context.Context, id string) (*Shift, error)
	UpdateShift(ctx context.Context, s *Shift) error
	// CreateAssignment menyimpan penugasan apa adanya. Aturan penolakan rentang
	// bertumpuk sengaja TIDAK diterapkan: proposal shift-247-s1s2 §3 menyatakan
	// aturan bentrok belum disetujui owner, sehingga menebaknya = mengarang aturan
	// bisnis. Roster (#65) mewarisi keputusan yang sama sampai owner memutuskan.
	CreateAssignment(ctx context.Context, a *ShiftAssignment) error
	AssignmentsForUser(ctx context.Context, userID, from, to string) ([]ShiftAssignment, error)
	// ListAssignments mengembalikan penugasan untuk roster admin, disaring
	// opsional per shift/user dan beririsan dengan [from, to] bila diisi.
	ListAssignments(ctx context.Context, shiftID, userID, from, to string) ([]RosterEntry, error)
	// DeleteAssignment menghapus satu baris penugasan (unassign dari roster).
	DeleteAssignment(ctx context.Context, id string) error
}

// ErrShiftNotFound dikembalikan bila shift tidak ada.
var ErrShiftNotFound = fmt.Errorf("shift tidak ditemukan")

// ErrShiftCodeExists dikembalikan bila kode shift sudah dipakai (tanpa memandang
// huruf besar/kecil).
var ErrShiftCodeExists = fmt.Errorf("kode shift sudah dipakai")

// ErrAssignmentNotFound dikembalikan bila penugasan roster tidak ada.
var ErrAssignmentNotFound = fmt.Errorf("penugasan roster tidak ditemukan")

// ErrAssignmentSessionOpen indicates an overnight check-in is awaiting checkout.
var ErrAssignmentSessionOpen = fmt.Errorf("sesi shift lintas tengah malam masih berjalan")
