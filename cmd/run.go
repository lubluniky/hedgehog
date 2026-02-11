package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lubluniky/hedgehog/internal/agent"
	"github.com/lubluniky/hedgehog/internal/config"
	"github.com/lubluniky/hedgehog/internal/security"
	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var (
	runAgent string
	runLevel string
	runDir   string
)

var runCmd = &cobra.Command{
	Use:   "run <prompt>",
	Short: "Run an AI agent with a prompt",
	Long:  "Execute an AI agent (Claude, Codex, or Gemini) with the given prompt.\nBy default, uses the current working directory.",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		prompt := strings.Join(args, " ")

		cfg, err := config.Load(cfgFile)
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		// Apply defaults from config for unset flags.
		if !cmd.Flags().Changed("agent") {
			runAgent = cfg.Defaults.Agent
		}
		if !cmd.Flags().Changed("level") {
			runLevel = cfg.Defaults.Level
		}

		// Working directory: use --dir if set, otherwise CWD.
		if !cmd.Flags().Changed("dir") {
			runDir, err = os.Getwd()
			if err != nil {
				return fmt.Errorf("getting current directory: %w", err)
			}
		} else {
			runDir, err = filepath.Abs(runDir)
			if err != nil {
				return fmt.Errorf("resolving work dir: %w", err)
			}
		}

		// Check prompt against blocked patterns.
		filter, err := security.CompilePatterns(cfg.Security.BlockedPatterns)
		if err != nil {
			return fmt.Errorf("compiling security patterns: %w", err)
		}
		if blocked, pattern := filter.Check(prompt); blocked {
			return fmt.Errorf("prompt blocked by security filter (matched %q)", pattern)
		}

		// Look up agent.
		registry := agent.NewRegistry()
		ag, err := registry.Get(runAgent)
		if err != nil {
			return err
		}
		if !ag.IsAvailable() {
			return fmt.Errorf("agent %q binary not found in PATH — run the login command first", runAgent)
		}

		// Print header.
		fmt.Println(ui.ShortBanner())
		fmt.Println()
		fmt.Println(ui.RenderKeyValue("Agent", runAgent))
		fmt.Println(ui.RenderKeyValue("Level", runLevel))
		fmt.Println(ui.RenderKeyValue("Dir", runDir))
		fmt.Println(ui.RenderKeyValue("Prompt", prompt))
		fmt.Println()

		level := agent.SecurityLevel(runLevel)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		events, err := ag.Run(ctx, agent.RunOpts{
			Prompt:  prompt,
			WorkDir: runDir,
			Level:   level,
		})
		if err != nil {
			return fmt.Errorf("starting agent: %w", err)
		}

		// Stream output to terminal.
		agentColor := ui.AgentStyle(runAgent)
		separator := ui.Dim.Render(strings.Repeat("─", 60))
		fmt.Println(separator)

		spinner := ui.NewSpinner("Running...", runAgent)
		spinDone := make(chan struct{})

		// Spinner on stderr so it doesn't mix with agent output.
		go func() {
			defer close(spinDone)
			tick := time.NewTicker(spinner.Interval())
			defer tick.Stop()
			for {
				select {
				case <-tick.C:
					fmt.Fprintf(os.Stderr, "\r  %s", spinner.Frame())
				case <-ctx.Done():
					fmt.Fprint(os.Stderr, "\r"+strings.Repeat(" ", 40)+"\r")
					return
				}
			}
		}()

		var output strings.Builder
		var lastError string

		for ev := range events {
			switch ev.Type {
			case agent.EventText:
				// Clear spinner line before printing output.
				fmt.Fprint(os.Stderr, "\r"+strings.Repeat(" ", 40)+"\r")
				fmt.Println(agentColor.Render(ev.Content))
				output.WriteString(ev.Content)
			case agent.EventToolUse:
				fmt.Fprint(os.Stderr, "\r"+strings.Repeat(" ", 40)+"\r")
				toolStyle := lipgloss.NewStyle().Foreground(ui.MutedColor).Italic(true)
				fmt.Println(toolStyle.Render("  [tool use]"))
			case agent.EventError:
				lastError = ev.Content
			case agent.EventDone:
				// Stop spinner.
				cancel()
			}
		}

		<-spinDone
		fmt.Println(separator)

		// Print final status.
		if lastError != "" {
			fmt.Println(ui.Error.Render("  Error: " + lastError))
			return nil
		}
		fmt.Println(ui.Success.Render("  Done."))
		return nil
	},
}

func init() {
	runCmd.Flags().StringVarP(&runAgent, "agent", "a", "claude", "agent to use (claude/codex/gemini)")
	runCmd.Flags().StringVarP(&runLevel, "level", "l", "work", "security level (safe/work/yolo)")
	runCmd.Flags().StringVarP(&runDir, "dir", "d", ".", "working directory (default: current dir)")

	rootCmd.AddCommand(runCmd)
}
