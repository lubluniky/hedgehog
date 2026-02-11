package cmd

import (
	"fmt"
	"os"

	"github.com/lubluniky/hedgehog/internal/config"
	"github.com/lubluniky/hedgehog/internal/daemon"
	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/spf13/cobra"
)

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the hedgehog daemon",
	Long:  "Start the hedgehog daemon with Telegram bot and job manager.",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		// Prevent double-start via PID file.
		if err := daemon.CheckPID(cfg.Daemon.PidFile); err != nil {
			return err
		}

		d, err := daemon.NewDaemon(cfg)
		if err != nil {
			return fmt.Errorf("initializing daemon: %w", err)
		}

		// Write PID file and ensure cleanup.
		if err := daemon.WritePID(cfg.Daemon.PidFile); err != nil {
			return fmt.Errorf("writing pid file: %w", err)
		}
		defer daemon.RemovePID(cfg.Daemon.PidFile)

		ctx := daemon.SetupSignalHandler()

		if err := d.Start(ctx); err != nil {
			return err
		}

		fmt.Fprintln(os.Stderr, ui.Muted.Render("  Goodbye."))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(startCmd)
}
