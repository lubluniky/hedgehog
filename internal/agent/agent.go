// Package agent provides an interface and implementations for running AI coding
// agents (Claude Code, Codex CLI, Gemini CLI) as subprocesses.
package agent

import (
	"context"
	"encoding/json"
)

// SecurityLevel controls the permission scope of an agent run.
type SecurityLevel string

const (
	LevelSafe SecurityLevel = "safe" // read-only access
	LevelWork SecurityLevel = "work" // read+write, scoped tools
	LevelYolo SecurityLevel = "yolo" // unrestricted
)

// EventType classifies streaming events produced by an agent.
type EventType string

const (
	EventText    EventType = "text"
	EventToolUse EventType = "tool_use"
	EventError   EventType = "error"
	EventDone    EventType = "done"
)

// RunOpts configures a single agent invocation.
type RunOpts struct {
	Prompt    string
	WorkDir   string
	Level     SecurityLevel
	SessionID string   // for claude --resume
	ExtraArgs []string // additional CLI flags
}

// Event is a single streaming output event from an agent subprocess.
type Event struct {
	Type    EventType
	Content string
	Raw     json.RawMessage
}

// Agent is the interface that all AI agent runners must implement.
type Agent interface {
	// Name returns the human-readable agent name (e.g. "claude").
	Name() string

	// Run starts the agent subprocess and returns a channel of streaming events.
	// The channel is closed when the process exits. Callers should cancel ctx to
	// stop the agent.
	Run(ctx context.Context, opts RunOpts) (<-chan Event, error)

	// Stop terminates any running agent subprocess.
	Stop() error

	// IsAvailable reports whether the agent binary exists in PATH.
	IsAvailable() bool
}
