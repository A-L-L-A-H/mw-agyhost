// Package tray provides platform-neutral badge/status modeling.
package tray

// Status is the host health badge state.
type Status string

const (
	// StatusHealthy means the host is operating normally.
	StatusHealthy Status = "healthy"
	// StatusApprovalPending means approvals await action with the given count.
	StatusApprovalPending Status = "approval_pending"
	// StatusDegraded means the host is operating with reduced capability.
	StatusDegraded Status = "degraded"
	// StatusKillSwitch means the host kill-switch is engaged.
	StatusKillSwitch Status = "kill_switch"
	// StatusBusy means the host is busy processing work.
	StatusBusy Status = "busy"
)

// Badge is the tray badge/status model.
type Badge struct {
	// Status is the current badge state.
	Status Status
	// Count is the pending-item count, meaningful for approval_pending.
	Count int
	// Label is an optional short human-readable label shown on the badge.
	Label string
}

// Healthy returns a healthy badge.
func Healthy() Badge { return Badge{Status: StatusHealthy, Count: 0, Label: "OK"} }

// ApprovalPending returns an approval_pending badge with the given count.
func ApprovalPending(count int) Badge {
	return Badge{Status: StatusApprovalPending, Count: count, Label: "Approvals"}
}

// Degraded returns a degraded badge.
func Degraded() Badge { return Badge{Status: StatusDegraded, Count: 0, Label: "Degraded"} }

// KillSwitch returns a kill_switch badge.
func KillSwitch() Badge { return Badge{Status: StatusKillSwitch, Count: 0, Label: "Kill Switch"} }

// Busy returns a busy badge.
func Busy() Badge { return Badge{Status: StatusBusy, Count: 0, Label: "Busy"} }

// IsHealthy reports whether the badge is healthy.
func (b Badge) IsHealthy() bool { return b.Status == StatusHealthy }

// PendingCount returns the pending count for approval_pending, zero otherwise.
func (b Badge) PendingCount() int {
	if b.Status == StatusApprovalPending {
		return b.Count
	}
	return 0
}
