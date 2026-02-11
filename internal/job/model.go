// Package job provides job lifecycle management, persistence, and output buffering
// for hedgehog agent runs.
package job

import (
	"time"

	"github.com/lubluniky/hedgehog/internal/agent"
)

// Status represents the lifecycle state of a job.
type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

// Job is a single agent execution request and its result.
type Job struct {
	ID        string
	Agent     string
	Prompt    string
	Status    Status
	Level     agent.SecurityLevel
	WorkDir   string
	SessionID string // agent session ID (e.g. claude --resume)
	Output    string // final captured output (persisted in DB)
	Error     string
	CreatedAt time.Time
	UpdatedAt time.Time
}
