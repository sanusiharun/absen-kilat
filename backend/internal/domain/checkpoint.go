package domain

import "time"

// CheckpointStatus is the lifecycle of one checkpoint request.
type CheckpointStatus string

const (
	CheckpointPending  CheckpointStatus = "pending"
	CheckpointApproved CheckpointStatus = "approved"
	CheckpointRejected CheckpointStatus = "rejected"
)

// CheckpointRequest is an attendance regularization request ("lupa absen").
// It never overwrites the original attendance record.
type CheckpointRequest struct {
	ID              string
	UserID          string
	UserName        string // filled for the approver queue only
	Date            string // YYYY-MM-DD
	CheckInAt       *time.Time
	CheckOutAt      *time.Time
	Reason          string
	Status          CheckpointStatus
	DecidedBy       string
	DecidedAt       *time.Time
	RejectionReason string
	AttendanceID    string // attendances.id ("" until one is created)
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
