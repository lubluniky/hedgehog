// Package council implements a multi-agent discussion system where AI agents
// discuss topics together using either a structured council protocol (independent
// answers → peer review → chairman synthesis) or iterative debate.
package council

import "time"

// Mode selects the council discussion protocol.
type Mode string

const (
	ModeCouncil Mode = "council"
	ModeDebate  Mode = "debate"
)

// Config holds all parameters for a council session.
type Config struct {
	Topic     string
	Mode      Mode
	Agents    []string // agent names to participate
	Chairman  string   // agent that produces the final synthesis
	MaxRounds int      // max debate rounds (debate mode only)
	WorkDir   string
	Level     string // security level (safe/work/yolo)
}

// Response records a single agent's contribution to the discussion.
type Response struct {
	Agent    string
	Stage    string
	Content  string
	Error    string
	Duration time.Duration
}

// OK reports whether the response completed without error.
func (r Response) OK() bool { return r.Error == "" }

// Stage groups all responses produced in one phase of the discussion.
type Stage struct {
	Name      string
	Responses []Response
}

// Transcript is the full record of a council session.
type Transcript struct {
	Config    Config
	Stages    []Stage
	StartedAt time.Time
	EndedAt   time.Time
}
