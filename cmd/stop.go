package cmd

import (
	"fmt"
	"time"

	"github.com/lubluniky/hedgehog/internal/config"
	"github.com/lubluniky/hedgehog/internal/job"
	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/spf13/cobra"
)

var stopCmd = &cobra.Command{
	Use:   "stop <job_id>",
	Short: "Stop a running job",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		jobID := args[0]

		cfg, err := config.Load(cfgFile)
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		store, err := job.NewStore(cfg.Daemon.DbPath)
		if err != nil {
			return fmt.Errorf("opening job store: %w", err)
		}
		defer store.Close()

		// Try to find the job — support short IDs by listing and matching prefix.
		j, err := findJob(store, jobID)
		if err != nil {
			return err
		}

		if j.Status != job.StatusRunning && j.Status != job.StatusPending {
			return fmt.Errorf("job %s is not running (status: %s)", shortID(j.ID), j.Status)
		}

		j.Status = job.StatusCancelled
		j.UpdatedAt = time.Now()
		if err := store.Update(j); err != nil {
			return fmt.Errorf("updating job: %w", err)
		}

		fmt.Println(ui.ShortBanner())
		fmt.Println()
		fmt.Printf("  %s Job %s marked as cancelled.\n",
			ui.Success.Render("OK"),
			ui.Accent.Render(shortID(j.ID)),
		)
		fmt.Println(ui.Muted.Render("  Note: If a daemon is running, the job process will be terminated."))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(stopCmd)
}

// findJob looks up a job by full or partial ID.
func findJob(store *job.Store, idPrefix string) (*job.Job, error) {
	// Try exact match first.
	j, err := store.Get(idPrefix)
	if err == nil {
		return j, nil
	}

	// Try prefix match.
	all, err := store.List(0)
	if err != nil {
		return nil, fmt.Errorf("listing jobs for prefix search: %w", err)
	}

	var matches []*job.Job
	for _, j := range all {
		if len(j.ID) >= len(idPrefix) && j.ID[:len(idPrefix)] == idPrefix {
			matches = append(matches, j)
		}
	}

	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("no job found matching %q", idPrefix)
	case 1:
		return matches[0], nil
	default:
		return nil, fmt.Errorf("ambiguous job ID %q — matches %d jobs", idPrefix, len(matches))
	}
}
