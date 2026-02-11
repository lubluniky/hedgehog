package council

import (
	"fmt"
	"strings"
	"time"

	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/charmbracelet/lipgloss"
)

// Council-specific colors.
var (
	StageColor    = lipgloss.Color("#F59E0B") // amber
	ChairmanColor = lipgloss.Color("#EC4899") // pink
)

// Badge styles.
var (
	StageBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#000000")).
			Background(StageColor).
			Bold(true).
			Padding(0, 1)

	ChairmanBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(ChairmanColor).
			Bold(true).
			Padding(0, 1)

	CouncilBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#000000")).
			Background(lipgloss.Color("#A78BFA")).
			Bold(true).
			Padding(0, 1)
)

// RenderCouncilHeader prints the council session banner with config details.
func RenderCouncilHeader(cfg Config) string {
	var sb strings.Builder
	sb.WriteString(ui.ShortBanner())
	sb.WriteString("\n\n")
	sb.WriteString("  ")
	sb.WriteString(CouncilBadge.Render(" COUNCIL "))
	sb.WriteString("\n\n")
	sb.WriteString(ui.RenderKeyValue("Mode", string(cfg.Mode)))
	sb.WriteString("\n")
	sb.WriteString(ui.RenderKeyValue("Agents", strings.Join(cfg.Agents, ", ")))
	sb.WriteString("\n")
	if cfg.Mode == ModeCouncil {
		sb.WriteString(ui.RenderKeyValue("Chairman", cfg.Chairman))
		sb.WriteString("\n")
	} else {
		sb.WriteString(ui.RenderKeyValue("Max Rounds", fmt.Sprintf("%d", cfg.MaxRounds)))
		sb.WriteString("\n")
	}
	sb.WriteString(ui.RenderKeyValue("Topic", cfg.Topic))
	sb.WriteString("\n")
	return sb.String()
}

// RenderStageHeader returns a styled stage name banner.
func RenderStageHeader(name string) string {
	return fmt.Sprintf("\n  %s\n", StageBadge.Render(" "+name+" "))
}

// RenderAgentResponse renders a single agent's response in a rounded border box.
func RenderAgentResponse(resp Response) string {
	agentStyled := ui.AgentStyle(resp.Agent)
	header := agentStyled.Render("● " + resp.Agent)
	dur := ui.Dim.Render(fmt.Sprintf(" (%s)", formatDuration(resp.Duration)))

	if !resp.OK() {
		content := ui.Error.Render("Error: " + resp.Error)
		box := lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ui.FailedColor).
			Padding(0, 2).
			MarginTop(1).
			Render(header + dur + "\n\n" + content)
		return box
	}

	box := lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(agentStyled.GetForeground()).
		Padding(0, 2).
		MarginTop(1).
		Render(header + dur + "\n\n" + resp.Content)
	return box
}

// RenderSynthesis renders the chairman's synthesis in a double-border box.
func RenderSynthesis(resp Response) string {
	header := ChairmanBadge.Render(" CHAIRMAN: "+resp.Agent+" ") +
		ui.Dim.Render(fmt.Sprintf(" (%s)", formatDuration(resp.Duration)))

	if !resp.OK() {
		content := ui.Error.Render("Error: " + resp.Error)
		box := lipgloss.NewStyle().
			BorderStyle(lipgloss.DoubleBorder()).
			BorderForeground(ChairmanColor).
			Padding(0, 2).
			MarginTop(1).
			Render(header + "\n\n" + content)
		return box
	}

	box := lipgloss.NewStyle().
		BorderStyle(lipgloss.DoubleBorder()).
		BorderForeground(ChairmanColor).
		Padding(0, 2).
		MarginTop(1).
		Render(header + "\n\n" + resp.Content)
	return box
}

// RenderCouncilSummary prints a summary of the completed council session.
func RenderCouncilSummary(t *Transcript) string {
	totalDur := t.EndedAt.Sub(t.StartedAt)
	totalResponses := 0
	for _, s := range t.Stages {
		totalResponses += len(s.Responses)
	}

	var sb strings.Builder
	sep := ui.Dim.Render(strings.Repeat("─", 60))
	sb.WriteString("\n" + sep + "\n\n")
	sb.WriteString(ui.RenderKeyValue("Duration", formatDuration(totalDur)))
	sb.WriteString("\n")
	sb.WriteString(ui.RenderKeyValue("Stages", fmt.Sprintf("%d", len(t.Stages))))
	sb.WriteString("\n")
	sb.WriteString(ui.RenderKeyValue("Responses", fmt.Sprintf("%d", totalResponses)))
	sb.WriteString("\n\n")
	sb.WriteString(ui.Success.Render("  Council complete."))
	sb.WriteString("\n")
	return sb.String()
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%dm%ds", m, s)
}
