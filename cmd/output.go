package cmd

import (
	"fmt"

	"github.com/lubluniky/hedgehog/internal/config"
	"github.com/lubluniky/hedgehog/internal/job"
	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/spf13/cobra"
)

var outputCmd = &cobra.Command{
	Use:   "output <job_id>",
	Short: "View output of a job",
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

		j, err := findJob(store, jobID)
		if err != nil {
			return err
		}

		fmt.Println(ui.ShortBanner())
		fmt.Println()
		fmt.Println(ui.RenderKeyValue("Job", shortID(j.ID)))
		fmt.Println(ui.RenderKeyValue("Agent", j.Agent))
		fmt.Println(ui.RenderKeyValue("Status", string(j.Status)))
		fmt.Println(ui.RenderKeyValue("Prompt", j.Prompt))
		fmt.Println()

		if j.Output == "" {
			fmt.Println(ui.Muted.Render("  (no output)"))
		} else {
			agentStyle := ui.AgentStyle(j.Agent)
			fmt.Println(agentStyle.Render(j.Output))
		}

		if j.Error != "" {
			fmt.Println()
			fmt.Println(ui.Error.Render("  Error: " + j.Error))
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(outputCmd)
}
