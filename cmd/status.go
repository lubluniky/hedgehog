package cmd

import (
	"fmt"
	"time"

	"github.com/lubluniky/hedgehog/internal/config"
	"github.com/lubluniky/hedgehog/internal/job"
	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "List all jobs and their status",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		store, err := job.NewStore(cfg.Daemon.DbPath)
		if err != nil {
			return fmt.Errorf("opening job store: %w", err)
		}
		defer store.Close()

		jobs, err := store.List(20)
		if err != nil {
			return fmt.Errorf("listing jobs: %w", err)
		}

		fmt.Println(ui.ShortBanner())
		fmt.Println()

		rows := make([]ui.JobRow, len(jobs))
		for i, j := range jobs {
			elapsed := formatElapsed(j.CreatedAt, j.UpdatedAt, j.Status)
			rows[i] = ui.JobRow{
				ID:      shortID(j.ID),
				Agent:   j.Agent,
				Status:  string(j.Status),
				Prompt:  j.Prompt,
				Elapsed: elapsed,
			}
		}

		fmt.Println(ui.RenderJobTable(rows))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

// shortID returns the first 8 characters of a UUID for display.
func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// formatElapsed returns a human-readable duration string.
func formatElapsed(created, updated time.Time, status job.Status) string {
	var d time.Duration
	if status == job.StatusRunning {
		d = time.Since(created)
	} else {
		d = updated.Sub(created)
	}

	switch {
	case d < time.Second:
		return "<1s"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	default:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	}
}
