package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Banner renders the stylized hedgehog banner for the CLI.
func Banner() string {
	var b strings.Builder

	purple := lipgloss.Color("#A78BFA")
	violet := lipgloss.Color("#8B5CF6")
	dim := lipgloss.Color("#7C3AED")

	spineStyle := lipgloss.NewStyle().Foreground(violet)

	titleStyle := lipgloss.NewStyle().
		Foreground(purple).
		Bold(true)

	subtitleStyle := lipgloss.NewStyle().
		Foreground(dim).
		Italic(true)

	versionStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#6B7280"))

	hedgehogArt := `
       ╱╲  ╱╲  ╱╲  ╱╲
      ╱▓▓╲╱▓▓╲╱▓▓╲╱▓▓╲
     ╱▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓╲
    ┌────────────────────┐
    │   (◕)        (◕)   │
    │       ╲    ╱       │
    │        ╲  ╱        │
    │    ╰────╲╱────╯    │
    └────────────────────┘
         │  ════  │
         ╰────────╯`

	coloredArt := spineStyle.Render(hedgehogArt)

	nameArt := `
 ██╗  ██╗███████╗██████╗  ██████╗ ███████╗██╗  ██╗ ██████╗  ██████╗
 ██║  ██║██╔════╝██╔══██╗██╔════╝ ██╔════╝██║  ██║██╔═══██╗██╔════╝
 ███████║█████╗  ██║  ██║██║  ███╗█████╗  ███████║██║   ██║██║  ███╗
 ██╔══██║██╔══╝  ██║  ██║██║   ██║██╔══╝  ██╔══██║██║   ██║██║   ██║
 ██║  ██║███████╗██████╔╝╚██████╔╝███████╗██║  ██║╚██████╔╝╚██████╔╝
 ╚═╝  ╚═╝╚══════╝╚═════╝  ╚═════╝ ╚══════╝╚═╝  ╚═╝ ╚═════╝  ╚═════╝`

	coloredName := titleStyle.Render(nameArt)

	tagline := subtitleStyle.Render("   Remote AI Agent Orchestrator")
	version := versionStyle.Render("   v0.1.0")

	agents := fmt.Sprintf("   %s  %s  %s",
		ClaudeStyle.Render("● Claude"),
		CodexStyle.Render("● Codex"),
		GeminiStyle.Render("● Gemini"),
	)

	separator := Dim.Render(strings.Repeat("─", 68))

	b.WriteString(coloredArt)
	b.WriteString("\n")
	b.WriteString(coloredName)
	b.WriteString("\n\n")
	b.WriteString(tagline)
	b.WriteString("  ")
	b.WriteString(version)
	b.WriteString("\n")
	b.WriteString(agents)
	b.WriteString("\n\n")
	b.WriteString(separator)

	return b.String()
}

// ShortBanner renders a compact banner for subcommand headers.
func ShortBanner() string {
	titleStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#A78BFA")).
		Bold(true)

	return titleStyle.Render("  hedgehog") +
		Muted.Render(" — Remote AI Agent Orchestrator")
}
