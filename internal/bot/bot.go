package bot

import (
	"context"
	"fmt"
	"sync"

	"github.com/lubluniky/hedgehog/internal/config"
	"github.com/lubluniky/hedgehog/internal/job"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Bot wraps the Telegram bot with hedgehog-specific state.
type Bot struct {
	tg     *bot.Bot
	cfg    *config.Config
	jobMgr *job.Manager

	defaultAgent string
	defaultLevel string
	workDir      string

	// messageJobs maps Telegram message IDs to job IDs for reply-to-continue.
	mu          sync.RWMutex
	messageJobs map[int]string
}

// New creates a new Telegram bot wired to the given config and job manager.
// workDir is the directory where the daemon was launched (CWD).
func New(cfg *config.Config, jobMgr *job.Manager, workDir string) (*Bot, error) {
	if cfg.Telegram.Token == "" {
		return nil, fmt.Errorf("telegram.token is not configured")
	}

	hb := &Bot{
		cfg:          cfg,
		jobMgr:       jobMgr,
		defaultAgent: cfg.Defaults.Agent,
		defaultLevel: cfg.Defaults.Level,
		workDir:      workDir,
		messageJobs:  make(map[int]string),
	}

	// Build the allowed-users set for the auth middleware.
	allowedUsers := make(map[int64]struct{}, len(cfg.Telegram.AllowedUsers))
	for _, uid := range cfg.Telegram.AllowedUsers {
		allowedUsers[uid] = struct{}{}
	}

	opts := []bot.Option{
		bot.WithDefaultHandler(hb.handleDefault),
	}

	// Only add auth middleware if there are allowed users configured.
	if len(allowedUsers) > 0 {
		opts = append(opts, bot.WithMiddlewares(authMiddleware(allowedUsers)))
	}

	tg, err := bot.New(cfg.Telegram.Token, opts...)
	if err != nil {
		return nil, fmt.Errorf("creating telegram bot: %w", err)
	}

	hb.tg = tg
	hb.registerHandlers(tg)

	return hb, nil
}

// Start registers commands in the Telegram menu and begins polling for updates.
// It blocks until ctx is cancelled.
func (hb *Bot) Start(ctx context.Context) {
	// Register commands in the Telegram menu.
	hb.tg.SetMyCommands(ctx, &bot.SetMyCommandsParams{
		Commands: []models.BotCommand{
			{Command: "run", Description: "Run a task with an AI agent"},
			{Command: "status", Description: "List recent jobs"},
			{Command: "output", Description: "View job output"},
			{Command: "stop", Description: "Cancel a running job"},
			{Command: "limits", Description: "Show agent status and limits"},
			{Command: "config", Description: "Show or change defaults"},
			{Command: "help", Description: "Show help"},
		},
	})

	hb.tg.Start(ctx)
}

// handleDefault is called for messages that don't match any registered handler.
// It checks for reply-to-continue: if the user replies to a bot message
// associated with a job, treat it as a follow-up /run.
func (hb *Bot) handleDefault(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.Message == nil {
		return
	}

	// Check if this is a reply to a message we track.
	if update.Message.ReplyToMessage != nil && update.Message.Text != "" {
		hb.mu.RLock()
		_, isTracked := hb.messageJobs[update.Message.ReplyToMessage.ID]
		hb.mu.RUnlock()

		if isTracked {
			// Treat as a /run with the reply text.
			fakeText := "/run " + update.Message.Text
			update.Message.Text = fakeText
			hb.handleRun(ctx, b, update)
			return
		}
	}
}
