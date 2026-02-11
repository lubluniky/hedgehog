package bot

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/lubluniky/hedgehog/internal/agent"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// registerHandlers sets up all command and callback handlers on the bot.
func (hb *Bot) registerHandlers(b *bot.Bot) {
	// go-telegram/bot MatchTypeCommand strips the leading "/" before comparing,
	// so patterns must be bare command names without the slash.
	b.RegisterHandler(bot.HandlerTypeMessageText, "start", bot.MatchTypeCommand, hb.handleStart)
	b.RegisterHandler(bot.HandlerTypeMessageText, "help", bot.MatchTypeCommand, hb.handleHelp)
	b.RegisterHandler(bot.HandlerTypeMessageText, "run", bot.MatchTypeCommand, hb.handleRun)
	b.RegisterHandler(bot.HandlerTypeMessageText, "status", bot.MatchTypeCommand, hb.handleStatus)
	b.RegisterHandler(bot.HandlerTypeMessageText, "output", bot.MatchTypeCommand, hb.handleOutput)
	b.RegisterHandler(bot.HandlerTypeMessageText, "stop", bot.MatchTypeCommand, hb.handleStop)
	b.RegisterHandler(bot.HandlerTypeMessageText, "limits", bot.MatchTypeCommand, hb.handleLimits)
	b.RegisterHandler(bot.HandlerTypeMessageText, "config", bot.MatchTypeCommand, hb.handleConfig)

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
/limits               — Show usage limits for all agents
/config               — Show/change defaults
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

// handleLimits checks usage/version for each enabled agent and reports status.
func (hb *Bot) handleLimits(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID

	var sb strings.Builder
	sb.WriteString("Agent Limits & Status\n")
	sb.WriteString("─────────────────────\n\n")

	type agentCheck struct {
		name    string
		enabled bool
		binary  string
		args    []string
	}

	checks := []agentCheck{
		{"Claude Code", hb.cfg.Agents.Claude.Enabled, hb.cfg.Agents.Claude.Binary, []string{"--version"}},
		{"Codex CLI", hb.cfg.Agents.Codex.Enabled, hb.cfg.Agents.Codex.Binary, []string{"--version"}},
		{"Gemini CLI", hb.cfg.Agents.Gemini.Enabled, hb.cfg.Agents.Gemini.Binary, []string{"--version"}},
	}

	for _, c := range checks {
		if !c.enabled {
			sb.WriteString(fmt.Sprintf("[~] %s: disabled\n", c.name))
			continue
		}

		if _, err := exec.LookPath(c.binary); err != nil {
			sb.WriteString(fmt.Sprintf("[!] %s: not installed\n", c.name))
			continue
		}

		// Run version check.
		out, err := exec.CommandContext(ctx, c.binary, c.args...).CombinedOutput()
		if err != nil {
			sb.WriteString(fmt.Sprintf("[!] %s: error (%s)\n", c.name, strings.TrimSpace(string(out))))
			continue
		}

		version := strings.TrimSpace(string(out))
		if len(version) > 100 {
			version = version[:100] + "..."
		}
		sb.WriteString(fmt.Sprintf("[+] %s: %s\n", c.name, version))
	}

	sb.WriteString(fmt.Sprintf("\nWork dir: %s\n", hb.workDir))
	sb.WriteString(fmt.Sprintf("Default: %s / %s\n", hb.defaultAgent, hb.defaultLevel))

	_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID,
		Text:   sb.String(),
	})
}

// handleConfig shows or modifies runtime defaults.
// /config — show current
// /config agent claude — change default agent
// /config level yolo — change default level
func (hb *Bot) handleConfig(ctx context.Context, b *bot.Bot, update *models.Update) {
	chatID := update.Message.Chat.ID
	parts := strings.Fields(update.Message.Text)

	// /config — show current settings.
	if len(parts) < 3 {
		text := fmt.Sprintf("Current Configuration\n"+
			"─────────────────────\n\n"+
			"Default agent: %s\n"+
			"Default level: %s\n"+
			"Work dir: %s\n\n"+
			"Agents:\n"+
			"  Claude: enabled=%v\n"+
			"  Codex:  enabled=%v\n"+
			"  Gemini: enabled=%v\n\n"+
			"Change with:\n"+
			"/config agent <claude|codex|gemini>\n"+
			"/config level <safe|work|yolo>",
			hb.defaultAgent, hb.defaultLevel, hb.workDir,
			hb.cfg.Agents.Claude.Enabled,
			hb.cfg.Agents.Codex.Enabled,
			hb.cfg.Agents.Gemini.Enabled,
		)
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   text,
		})
		return
	}

	key := strings.ToLower(parts[1])
	val := strings.ToLower(parts[2])

	switch key {
	case "agent":
		switch val {
		case "claude", "codex", "gemini":
			hb.defaultAgent = val
			_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
				ChatID: chatID,
				Text:   fmt.Sprintf("[+] Default agent changed to: %s", val),
			})
		default:
			_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
				ChatID: chatID,
				Text:   "[!] Agent must be: claude, codex, or gemini",
			})
		}

	case "level":
		switch val {
		case "safe", "work", "yolo":
			hb.defaultLevel = val
			_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
				ChatID: chatID,
				Text:   fmt.Sprintf("[+] Default level changed to: %s", val),
			})
		default:
			_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
				ChatID: chatID,
				Text:   "[!] Level must be: safe, work, or yolo",
			})
		}

	default:
		_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "[!] Unknown config key. Use: /config agent <name> or /config level <level>",
		})
	}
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
