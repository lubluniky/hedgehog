package cmd

import (
	"fmt"

	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

const Version = "0.1.0"

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the version",
	Run: func(cmd *cobra.Command, args []string) {
		nameStyle := lipgloss.NewStyle().
			Foreground(ui.PrimaryColor).
			Bold(true)

		versionStyle := lipgloss.NewStyle().
			Foreground(ui.SecondaryColor).
			Bold(true)

		fmt.Printf("\n  %s %s\n\n",
			nameStyle.Render("hedgehog"),
			versionStyle.Render("v"+Version),
		)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
