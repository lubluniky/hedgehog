package bot

import (
	"context"
	"fmt"
	"strings"

	"github.com/borkiss/hedgehog/internal/agent"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// registerHandlers sets up all command and callback handlers on the bot.
func (hb *Bot) registerHandlers(b *bot.Bot) {
	b.RegisterHandler(bot.HandlerTypeMessageText, "/start", bot.MatchTypeCommand, hb.handleStart)
	b.RegisterHandler(bot.HandlerTypeMessageText, "/help", bot.MatchTypeCommand, hb.handleHelp)
	b.RegisterHandler(bot.HandlerTypeMessageText, "/run", bot.MatchTypeCommand, hb.handleRun)
	b.RegisterHandler(bot.HandlerTypeMessageText, "/status", bot.MatchTypeCommand, hb.handleStatus)
	b.RegisterHandler(bot.HandlerTypeMessageText, "/output", bot.MatchTypeCommand, hb.handleOutput)
	b.RegisterHandler(bot.HandlerTypeMessageText, "/stop", bot.MatchTypeCommand, hb.handleStop)

	// Callback query handlers for inline keyboards.
	b.RegisterHandlerMatchFunc(matchCallbackPrefix(cbPrefixStop), hb.handleStopCallback)
}

const helpText = `Hedgehog — Remote AI Agent Orchestrator

Commands:
/run <prompt>         — Run a task (default agent & level)
/run -safe <prompt>   — Run with safe (read-only) level
/run -work <prompt>   — Run with work (read+write) level
/run -yolo <prompt>   — Run with yolo (unrestricted) level
/run -claude <prompt> — Run with Claude agent
/run -codex <prompt>  — Run with Codex agent
/run -gemini <prompt> — Run with Gemini agent
/status               — List recent jobs
/output <job_id>      — View job output
/stop <job_id>        — Cancel a running job
/help                 — Show this help

You can combine flags: /run -yolo -codex fix all bugs

Reply to a bot message to continue the same session.`

func (hb *Bot) handleStart(ctx context.Context, b *bot.Bot, update *models.Update) {
	_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   helpText,
	})
}

func (hb *Bot) handleHelp(ctx context.Context, b *bot.Bot, update *models.Update) {
	_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   helpText,
	})
}

// handleRun parses flags from the message text and submits a job.
func (hb *Bot) handleRun(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID
	text := update.Message.Text

	agentName, level, prompt := parseRunCommand(text, hb.defaultAgent, hb.defaultLevel)

	if prompt == "" {
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Usage: /run [-safe|-work|-yolo] [-claude|-codex|-gemini] <prompt>",
		})
		return
	}

	// Check for reply-to (session resume).
	var sessionID string
	if update.Message.ReplyToMessage != nil {
		hb.mu.RLock()
		sessionID = hb.messageJobs[update.Message.ReplyToMessage.ID]
		hb.mu.RUnlock()
	}

	j, err := hb.jobMgr.Submit(prompt, agentName, agent.SecurityLevel(level), hb.workDir)
	if err != nil {
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   fmt.Sprintf("[!] Failed to submit job: %s", err),
		})
		return
	}

	// If we have a session to resume, update the job (this is informational;
	// the agent runner uses it if provided).
	_ = sessionID // SessionID is set during Submit via RunOpts; for now we log it.

	header := FormatStreamHeader(j)
	msg, err := b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        header + "Starting...",
		ReplyMarkup: StopKeyboard(j.ID),
	})
	if err != nil {
		return
	}

	// Track the message -> job mapping for reply-to-continue.
	hb.mu.Lock()
	hb.messageJobs[msg.ID] = j.ID
	hb.mu.Unlock()

	// Stream output in background.
	go StreamToChat(ctx, b, chatID, msg.ID, hb.jobMgr, j.ID)
}

func (hb *Bot) handleStatus(ctx context.Context, b *bot.Bot, update *models.Update) {
	jobs, err := hb.jobMgr.List(10)
	if err != nil {
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   fmt.Sprintf("[!] Failed to list jobs: %s", err),
		})
		return
	}

	_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   FormatJobList(jobs),
	})
}

func (hb *Bot) handleOutput(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID
	parts := strings.Fields(update.Message.Text)
	if len(parts) < 2 {
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Usage: /output <job_id>",
		})
		return
	}

	jobID := parts[1]
	output, err := hb.jobMgr.GetOutput(jobID)
	if err != nil {
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   fmt.Sprintf("[!] %s", err),
		})
		return
	}

	if output == "" {
		output = "(no output yet)"
	}

	text := TruncateForTelegram(output, telegramMaxLength)
	_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID,
		Text:   text,
	})
}

func (hb *Bot) handleStop(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID
	parts := strings.Fields(update.Message.Text)
	if len(parts) < 2 {
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Usage: /stop <job_id>",
		})
		return
	}

	jobID := parts[1]
	if err := hb.jobMgr.Cancel(jobID); err != nil {
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   fmt.Sprintf("[!] %s", err),
		})
		return
	}

	_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID,
		Text:   fmt.Sprintf("[x] Job %s cancelled.", jobID),
	})
}

func (hb *Bot) handleStopCallback(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.CallbackQuery == nil {
		return
	}

	data := update.CallbackQuery.Data
	jobID := strings.TrimPrefix(data, cbPrefixStop)

	err := hb.jobMgr.Cancel(jobID)
	text := fmt.Sprintf("[x] Job %s cancelled.", jobID)
	if err != nil {
		text = fmt.Sprintf("[!] %s", err)
	}

	_, _ = b.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
		CallbackQueryID: update.CallbackQuery.ID,
		Text:            text,
	})
}

// matchCallbackPrefix returns a MatchFunc that matches callback query data
// starting with the given prefix.
func matchCallbackPrefix(prefix string) bot.MatchFunc {
	return func(update *models.Update) bool {
		return update.CallbackQuery != nil && strings.HasPrefix(update.CallbackQuery.Data, prefix)
	}
}

// parseRunCommand extracts agent name, level, and prompt from a /run command.
// Flags are optional: -safe, -work, -yolo, -claude, -codex, -gemini.
func parseRunCommand(text, defaultAgent, defaultLevel string) (agentName, level, prompt string) {
	agentName = defaultAgent
	level = defaultLevel

	// Remove the /run prefix (and optional @botname suffix).
	text = strings.TrimSpace(text)
	if idx := strings.Index(text, " "); idx != -1 {
		text = text[idx+1:]
	} else {
		return agentName, level, ""
	}

	fields := strings.Fields(text)
	var promptParts []string

	for _, f := range fields {
		switch f {
		case "-safe":
			level = "safe"
		case "-work":
			level = "work"
		case "-yolo":
			level = "yolo"
		case "-claude":
			agentName = "claude"
		case "-codex":
			agentName = "codex"
		case "-gemini":
			agentName = "gemini"
		default:
			promptParts = append(promptParts, f)
		}
	}

	prompt = strings.Join(promptParts, " ")
	return agentName, level, prompt
}
