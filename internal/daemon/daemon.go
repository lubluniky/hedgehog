// Package daemon provides the long-running hedgehog process that manages
// agents, jobs, and the Telegram bot.
package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/borkiss/hedgehog/internal/agent"
	"github.com/borkiss/hedgehog/internal/bot"
	"github.com/borkiss/hedgehog/internal/config"
	"github.com/borkiss/hedgehog/internal/job"
	"github.com/borkiss/hedgehog/internal/ui"
	"github.com/charmbracelet/lipgloss"
	clog "github.com/charmbracelet/log"
)

// Daemon is the main hedgehog process. It initialises the agent registry,
// job store, job manager, and (optionally) the Telegram bot.
type Daemon struct {
	cfg      *config.Config
	registry *agent.Registry
	store    *job.Store
	manager  *job.Manager
	log      *clog.Logger
}

// registryAdapter wraps agent.Registry to satisfy job.AgentProvider.
type registryAdapter struct {
	r *agent.Registry
}

func (a *registryAdapter) Get(name string) (agent.Agent, bool) {
	ag, err := a.r.Get(name)
	if err != nil {
		return nil, false
	}
	return ag, true
}

// NewDaemon creates a Daemon from the given configuration but does not start
// anything yet. Call Start to begin processing.
func NewDaemon(cfg *config.Config) (*Daemon, error) {
	logger := clog.New(os.Stderr)
	switch cfg.Daemon.LogLevel {
	case "debug":
		logger.SetLevel(clog.DebugLevel)
	case "warn":
		logger.SetLevel(clog.WarnLevel)
	case "error":
		logger.SetLevel(clog.ErrorLevel)
	default:
		logger.SetLevel(clog.InfoLevel)
	}

	// Ensure the directory for the database exists.
	dbDir := filepath.Dir(cfg.Daemon.DbPath)
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating db directory: %w", err)
	}

	store, err := job.NewStore(cfg.Daemon.DbPath)
	if err != nil {
		return nil, fmt.Errorf("opening job store: %w", err)
	}

	registry := agent.NewRegistry()
	// Apply binary overrides from config.
	if ag, err := registry.Get("claude"); err == nil {
		ag.(*agent.ClaudeAgent).Binary = cfg.Agents.Claude.Binary
	}
	if ag, err := registry.Get("codex"); err == nil {
		ag.(*agent.CodexAgent).Binary = cfg.Agents.Codex.Binary
	}
	if ag, err := registry.Get("gemini"); err == nil {
		ag.(*agent.GeminiAgent).Binary = cfg.Agents.Gemini.Binary
	}

	manager := job.NewManager(store, &registryAdapter{r: registry})

	return &Daemon{
		cfg:      cfg,
		registry: registry,
		store:    store,
		manager:  manager,
		log:      logger,
	}, nil
}

// Manager returns the daemon's job manager.
func (d *Daemon) Manager() *job.Manager {
	return d.manager
}

// Registry returns the daemon's agent registry.
func (d *Daemon) Registry() *agent.Registry {
	return d.registry
}

// Start runs the daemon until the context is cancelled. It prints the
// startup banner, shows agent availability, optionally starts the Telegram
// bot, and blocks until a signal arrives.
func (d *Daemon) Start(ctx context.Context) error {
	fmt.Println(ui.Banner())
	fmt.Println()

	d.printAgentStatus()

	if d.cfg.Telegram.Token != "" && d.cfg.Telegram.Token != "BOT_TOKEN_HERE" {
		tgBot, err := bot.New(d.cfg, d.manager)
		if err != nil {
			d.log.Error("failed to create Telegram bot", "err", err)
		} else {
			d.log.Info("starting Telegram bot")
			go tgBot.Start(ctx)
		}
	} else {
		d.log.Warn("No Telegram bot token configured — running without Telegram")
	}

	d.log.Info("daemon started", "db", d.cfg.Daemon.DbPath)
	fmt.Println()

	// Block until context is cancelled (signal handler or manual stop).
	<-ctx.Done()

	d.log.Info("shutting down...")
	return d.Shutdown()
}

// Shutdown cleanly stops the daemon, cancelling all running jobs and
// closing the database.
func (d *Daemon) Shutdown() error {
	return d.manager.Close()
}

// printAgentStatus displays which agents are available.
func (d *Daemon) printAgentStatus() {
	headerStyle := lipgloss.NewStyle().
		Foreground(ui.PrimaryColor).
		Bold(true)

	fmt.Println(headerStyle.Render("  Agent Status"))
	fmt.Println()

	agents := []struct {
		name    string
		style   lipgloss.Style
		enabled bool
	}{
		{"claude", ui.ClaudeStyle, d.cfg.Agents.Claude.Enabled},
		{"codex", ui.CodexStyle, d.cfg.Agents.Codex.Enabled},
		{"gemini", ui.GeminiStyle, d.cfg.Agents.Gemini.Enabled},
	}

	for _, a := range agents {
		ag, err := d.registry.Get(a.name)
		if err != nil {
			continue
		}

		status := ui.Error.Render("not found")
		if !a.enabled {
			status = ui.Muted.Render("disabled")
		} else if ag.IsAvailable() {
			status = ui.Success.Render("ready")
		}

		fmt.Printf("    %s  %s\n", a.style.Render(fmt.Sprintf("%-8s", a.name)), status)
	}
	fmt.Println()
}
