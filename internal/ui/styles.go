package ui

import "github.com/charmbracelet/lipgloss"

// Agent colors
var (
	ClaudeColor = lipgloss.Color("#8B5CF6") // purple/indigo
	CodexColor  = lipgloss.Color("#10B981") // green
	GeminiColor = lipgloss.Color("#3B82F6") // blue
)

// Status colors
var (
	RunningColor   = lipgloss.Color("#F59E0B") // amber
	CompletedColor = lipgloss.Color("#10B981") // green
	FailedColor    = lipgloss.Color("#EF4444") // red
	PendingColor   = lipgloss.Color("#6B7280") // gray
	CancelledColor = lipgloss.Color("#F97316") // orange
)

// Accent colors
var (
	PrimaryColor   = lipgloss.Color("#A78BFA") // light purple
	SecondaryColor = lipgloss.Color("#6EE7B7") // light green
	MutedColor     = lipgloss.Color("#6B7280") // gray
	DimColor       = lipgloss.Color("#4B5563") // dark gray
	BrightColor    = lipgloss.Color("#F9FAFB") // near white
)

// Text styles
var (
	Bold = lipgloss.NewStyle().Bold(true)

	Title = lipgloss.NewStyle().
		Bold(true).
		Foreground(PrimaryColor)

	Subtitle = lipgloss.NewStyle().
			Foreground(MutedColor).
			Italic(true)

	Accent = lipgloss.NewStyle().
		Foreground(PrimaryColor)

	Muted = lipgloss.NewStyle().
		Foreground(MutedColor)

	Dim = lipgloss.NewStyle().
		Foreground(DimColor)

	Success = lipgloss.NewStyle().
		Foreground(CompletedColor).
		Bold(true)

	Error = lipgloss.NewStyle().
		Foreground(FailedColor).
		Bold(true)

	Warning = lipgloss.NewStyle().
		Foreground(RunningColor).
		Bold(true)
)

// Box / container styles
var (
	HeaderBox = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(PrimaryColor).
			Padding(0, 2)

	InfoBox = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(MutedColor).
		Padding(0, 2).
		MarginTop(1)

	ErrorBox = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(FailedColor).
			Padding(0, 2).
			MarginTop(1)
)

// Agent-specific styles
var (
	ClaudeStyle = lipgloss.NewStyle().
			Foreground(ClaudeColor).
			Bold(true)

	CodexStyle = lipgloss.NewStyle().
			Foreground(CodexColor).
			Bold(true)

	GeminiStyle = lipgloss.NewStyle().
			Foreground(GeminiColor).
			Bold(true)
)

// Status badge styles
var (
	RunningBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#000000")).
			Background(RunningColor).
			Bold(true).
			Padding(0, 1)

	CompletedBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#000000")).
			Background(CompletedColor).
			Bold(true).
			Padding(0, 1)

	FailedBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(FailedColor).
			Bold(true).
			Padding(0, 1)

	PendingBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(PendingColor).
			Bold(true).
			Padding(0, 1)
)

// AgentStyle returns the lipgloss style for a given agent name.
func AgentStyle(agent string) lipgloss.Style {
	switch agent {
	case "claude":
		return ClaudeStyle
	case "codex":
		return CodexStyle
	case "gemini":
		return GeminiStyle
	default:
		return Bold
	}
}

// StatusBadge returns the appropriate badge style for a job status.
func StatusBadge(status string) string {
	switch status {
	case "running":
		return RunningBadge.Render(" RUNNING ")
	case "completed":
		return CompletedBadge.Render(" DONE ")
	case "failed":
		return FailedBadge.Render(" FAILED ")
	case "cancelled":
		return FailedBadge.Render(" CANCELLED ")
	case "pending":
		return PendingBadge.Render(" PENDING ")
	default:
		return PendingBadge.Render(" " + status + " ")
	}
}
