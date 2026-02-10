package ui

import (
	"fmt"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// SpinnerFrames defines the animation frames for the hedgehog spinner.
var SpinnerFrames = []string{
	"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏",
}

// HedgehogFrames defines cute hedgehog-themed spinner frames.
var HedgehogFrames = []string{
	" 🦔    ",
	"  🦔   ",
	"   🦔  ",
	"    🦔 ",
	"   🦔  ",
	"  🦔   ",
}

// Spinner holds spinner state for rendering animated progress.
type Spinner struct {
	frames  []string
	current int
	label   string
	style   lipgloss.Style
}

// NewSpinner creates a new spinner with the given label and agent color.
func NewSpinner(label string, agent string) *Spinner {
	color := PrimaryColor
	switch agent {
	case "claude":
		color = ClaudeColor
	case "codex":
		color = CodexColor
	case "gemini":
		color = GeminiColor
	}

	return &Spinner{
		frames:  SpinnerFrames,
		current: 0,
		label:   label,
		style:   lipgloss.NewStyle().Foreground(color).Bold(true),
	}
}

// Frame returns the current spinner frame as a styled string and advances.
func (s *Spinner) Frame() string {
	frame := s.frames[s.current%len(s.frames)]
	s.current++
	return fmt.Sprintf("%s %s", s.style.Render(frame), s.label)
}

// Interval returns the recommended duration between frames.
func (s *Spinner) Interval() time.Duration {
	return 80 * time.Millisecond
}

// RenderRunning returns a styled "running" indicator string for inline display.
func RenderRunning(agent string, prompt string) string {
	agentStyled := AgentStyle(agent).Render(agent)
	return fmt.Sprintf("  %s  Running %s: %s",
		Warning.Render("●"),
		agentStyled,
		Muted.Render(truncate(prompt, 50)),
	)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
