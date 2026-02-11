package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lubluniky/hedgehog/internal/agent"
	"github.com/lubluniky/hedgehog/internal/council"
	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

var (
	councilMode     string
	councilAgents   string
	councilChairman string
	councilRounds   int
	councilLevel    string
	councilDir      string
	councilTUI      bool
)

var councilCmd = &cobra.Command{
	Use:   "council <topic>",
	Short: "Multi-agent discussion on a topic",
	Long:  "Run a council of AI agents that discuss a topic together.\nSupports council mode (3-stage pipeline) and debate mode (iterative convergence).",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		topic := strings.Join(args, " ")

		// Resolve working directory.
		var err error
		if !cmd.Flags().Changed("dir") {
			councilDir, err = os.Getwd()
			if err != nil {
				return fmt.Errorf("getting current directory: %w", err)
			}
		} else {
			councilDir, err = filepath.Abs(councilDir)
			if err != nil {
				return fmt.Errorf("resolving work dir: %w", err)
			}
		}

		// Build registry and resolve agent list.
		registry := agent.NewRegistry()

		var agentNames []string
		if cmd.Flags().Changed("agents") {
			for _, name := range strings.Split(councilAgents, ",") {
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				ag, err := registry.Get(name)
				if err != nil {
					return err
				}
				if !ag.IsAvailable() {
					return fmt.Errorf("agent %q binary not found in PATH", name)
				}
				agentNames = append(agentNames, name)
			}
		} else {
			for _, ag := range registry.Available() {
				agentNames = append(agentNames, ag.Name())
			}
		}

		if len(agentNames) < 2 {
			return fmt.Errorf("council requires at least 2 available agents, found: %v", agentNames)
		}

		// Resolve chairman.
		chairman := councilChairman
		if chairman == "" {
			chairman = agentNames[0]
		} else {
			found := false
			for _, n := range agentNames {
				if n == chairman {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("chairman %q is not in the agent list %v", chairman, agentNames)
			}
		}

		// Validate mode.
		mode := council.Mode(councilMode)
		if mode != council.ModeCouncil && mode != council.ModeDebate {
			return fmt.Errorf("unknown mode %q, use 'council' or 'debate'", councilMode)
		}

		cfg := council.Config{
			Topic:     topic,
			Mode:      mode,
			Agents:    agentNames,
			Chairman:  chairman,
			MaxRounds: councilRounds,
			WorkDir:   councilDir,
			Level:     councilLevel,
		}

		// Create and run council.
		c := council.New(cfg, registry)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		// Decide whether to use TUI or plain mode.
		useTUI := councilTUI && isatty.IsTerminal(os.Stdout.Fd())

		if useTUI {
			transcript, err := council.RunTUI(ctx, c, cfg)
			// Print summary after alt screen exits.
			if transcript != nil {
				fmt.Print(council.RenderCouncilSummary(transcript))
			}
			return err
		}

		// Plain mode (existing behavior for pipes / CI).
		fmt.Print(council.RenderCouncilHeader(cfg))
		fmt.Println()

		// Consume events in the main goroutine, run council in background.
		var transcript *council.Transcript
		var runErr error
		done := make(chan struct{})

		go func() {
			defer close(done)
			transcript, runErr = c.Run(ctx)
		}()

		// Track active spinners for parallel stages.
		spinners := map[string]*ui.Spinner{}
		spinnerDone := make(chan struct{})
		var spinnerCancel context.CancelFunc

		// Collected responses per stage for batch rendering.
		stageResponses := map[string][]council.Response{}
		var currentStage string
		var streamingText strings.Builder

		for ev := range c.Events() {
			switch ev.Kind {
			case council.StageStart:
				currentStage = ev.Stage
				stageResponses[currentStage] = nil
				fmt.Print(council.RenderStageHeader(ev.Stage))

				// Start spinners for the stage.
				spinners = map[string]*ui.Spinner{}

			case council.AgentStart:
				s := ui.NewSpinner("thinking...", ev.Agent)
				spinners[ev.Agent] = s

				// Run a combined spinner display in background.
				if spinnerCancel != nil {
					spinnerCancel()
					<-spinnerDone
				}
				spinnerDone = make(chan struct{})
				var sctx context.Context
				sctx, spinnerCancel = context.WithCancel(context.Background())
				go runSpinners(sctx, spinners, spinnerDone)

			case council.AgentText:
				// Live streaming for chairman synthesis.
				if spinnerCancel != nil {
					spinnerCancel()
					<-spinnerDone
					spinnerCancel = nil
					// Clear spinner line.
					fmt.Fprint(os.Stderr, "\r"+strings.Repeat(" ", 80)+"\r")
				}
				fmt.Print(ev.Text)
				streamingText.WriteString(ev.Text)

			case council.AgentDone:
				if ev.Response != nil {
					stageResponses[currentStage] = append(stageResponses[currentStage], *ev.Response)
				}
				delete(spinners, ev.Agent)

			case council.StageDone:
				// Stop spinners.
				if spinnerCancel != nil {
					spinnerCancel()
					<-spinnerDone
					spinnerCancel = nil
					fmt.Fprint(os.Stderr, "\r"+strings.Repeat(" ", 80)+"\r")
				}

				// Render collected responses.
				responses := stageResponses[ev.Stage]
				if streamingText.Len() > 0 {
					// Chairman was streamed live — render as synthesis box.
					if len(responses) > 0 {
						fmt.Println()
						fmt.Println(council.RenderSynthesis(responses[0]))
					}
					streamingText.Reset()
				} else {
					for _, resp := range responses {
						fmt.Println(council.RenderAgentResponse(resp))
					}
				}

			case council.CouncilDone:
				// handled after loop
			}
		}

		<-done

		if transcript != nil {
			fmt.Print(council.RenderCouncilSummary(transcript))
		}

		return runErr
	},
}

// runSpinners displays animated spinners for all active agents on stderr.
func runSpinners(ctx context.Context, spinners map[string]*ui.Spinner, done chan struct{}) {
	defer close(done)
	tick := time.NewTicker(80 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			var parts []string
			for name, s := range spinners {
				_ = name
				parts = append(parts, s.Frame())
			}
			if len(parts) > 0 {
				fmt.Fprintf(os.Stderr, "\r  %s", strings.Join(parts, "  "))
			}
		case <-ctx.Done():
			fmt.Fprint(os.Stderr, "\r"+strings.Repeat(" ", 80)+"\r")
			return
		}
	}
}

func init() {
	councilCmd.Flags().StringVar(&councilMode, "mode", "council", "discussion mode (council/debate)")
	councilCmd.Flags().StringVar(&councilAgents, "agents", "", "comma-separated agent names (default: all available)")
	councilCmd.Flags().StringVar(&councilChairman, "chairman", "", "agent to synthesize final answer (default: first agent)")
	councilCmd.Flags().IntVar(&councilRounds, "rounds", 2, "max debate rounds (debate mode)")
	councilCmd.Flags().StringVarP(&councilLevel, "level", "l", "safe", "security level (safe/work/yolo)")
	councilCmd.Flags().StringVarP(&councilDir, "dir", "d", ".", "working directory")
	councilCmd.Flags().BoolVar(&councilTUI, "tui", true, "use interactive TUI (auto-disabled for pipes)")

	rootCmd.AddCommand(councilCmd)
}
