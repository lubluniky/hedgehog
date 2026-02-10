package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// JobRow represents a single row in the job status table.
type JobRow struct {
	ID      string
	Agent   string
	Status  string
	Prompt  string
	Elapsed string
}

// RenderJobTable renders a beautiful job status table using lipgloss.
func RenderJobTable(jobs []JobRow) string {
	if len(jobs) == 0 {
		return InfoBox.Render(Muted.Render("  No jobs found. Run one with: hedgehog run <prompt>"))
	}

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(PrimaryColor).
		Padding(0, 1)

	cellStyle := lipgloss.NewStyle().
		Padding(0, 1)

	// Column widths
	idW := 10
	agentW := 10
	statusW := 14
	elapsedW := 10
	promptW := 36

	// Header
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		headerStyle.Width(idW).Render("ID"),
		headerStyle.Width(agentW).Render("AGENT"),
		headerStyle.Width(statusW).Render("STATUS"),
		headerStyle.Width(elapsedW).Render("ELAPSED"),
		headerStyle.Width(promptW).Render("PROMPT"),
	)

	divider := Dim.Render(strings.Repeat("─", idW+agentW+statusW+elapsedW+promptW+10))

	var rows []string
	rows = append(rows, header)
	rows = append(rows, divider)

	for _, job := range jobs {
		prompt := job.Prompt
		if len(prompt) > promptW-2 {
			prompt = prompt[:promptW-5] + "..."
		}

		agentStyled := AgentStyle(job.Agent).Render(job.Agent)

		row := lipgloss.JoinHorizontal(lipgloss.Top,
			cellStyle.Width(idW).Render(job.ID),
			cellStyle.Width(agentW).Render(agentStyled),
			cellStyle.Width(statusW).Render(StatusBadge(job.Status)),
			cellStyle.Width(elapsedW).Render(job.Elapsed),
			cellStyle.Width(promptW).Render(prompt),
		)
		rows = append(rows, row)
	}

	table := lipgloss.JoinVertical(lipgloss.Left, rows...)

	return fmt.Sprintf("\n%s\n", table)
}

// RenderKeyValue renders a key-value pair with consistent styling.
func RenderKeyValue(key, value string) string {
	return fmt.Sprintf("  %s  %s",
		Muted.Render(key+":"),
		lipgloss.NewStyle().Foreground(BrightColor).Render(value),
	)
}
