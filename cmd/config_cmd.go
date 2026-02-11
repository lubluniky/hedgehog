package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lubluniky/hedgehog/internal/config"
	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage hedgehog configuration",
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Interactive configuration wizard",
	RunE:  runConfigInit,
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Display current configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		fmt.Println(ui.ShortBanner())
		fmt.Println()
		fmt.Println(ui.Title.Render("  Current Configuration"))
		fmt.Println()

		// Daemon section
		fmt.Println(ui.Title.Render("  [daemon]"))
		fmt.Println(ui.RenderKeyValue("    pid_file", cfg.Daemon.PidFile))
		fmt.Println(ui.RenderKeyValue("    db_path", cfg.Daemon.DbPath))
		fmt.Println(ui.RenderKeyValue("    log_level", cfg.Daemon.LogLevel))
		fmt.Println()

		// Telegram section
		fmt.Println(ui.Title.Render("  [telegram]"))
		tokenDisplay := cfg.Telegram.Token
		if len(tokenDisplay) > 8 {
			tokenDisplay = tokenDisplay[:4] + "..." + tokenDisplay[len(tokenDisplay)-4:]
		}
		if tokenDisplay == "" {
			tokenDisplay = "(not set)"
		}
		fmt.Println(ui.RenderKeyValue("    token", tokenDisplay))
		fmt.Println(ui.RenderKeyValue("    allowed_users", fmt.Sprintf("%v", cfg.Telegram.AllowedUsers)))
		fmt.Println()

		// Defaults section
		fmt.Println(ui.Title.Render("  [defaults]"))
		fmt.Println(ui.RenderKeyValue("    agent", cfg.Defaults.Agent))
		fmt.Println(ui.RenderKeyValue("    level", cfg.Defaults.Level))
		fmt.Println()

		// Agents section
		fmt.Println(ui.Title.Render("  [agents]"))
		fmt.Println(ui.RenderKeyValue("    claude", fmt.Sprintf("binary=%s enabled=%v", cfg.Agents.Claude.Binary, cfg.Agents.Claude.Enabled)))
		fmt.Println(ui.RenderKeyValue("    codex", fmt.Sprintf("binary=%s enabled=%v", cfg.Agents.Codex.Binary, cfg.Agents.Codex.Enabled)))
		fmt.Println(ui.RenderKeyValue("    gemini", fmt.Sprintf("binary=%s enabled=%v", cfg.Agents.Gemini.Binary, cfg.Agents.Gemini.Enabled)))
		fmt.Println()

		// Security section
		fmt.Println(ui.Title.Render("  [security]"))
		fmt.Println(ui.RenderKeyValue("    blocked_patterns", fmt.Sprintf("%d patterns", len(cfg.Security.BlockedPatterns))))

		return nil
	},
}

func runConfigInit(cmd *cobra.Command, args []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("determining home dir: %w", err)
	}

	dir := filepath.Join(home, ".hedgehog")
	path := filepath.Join(dir, "config.toml")

	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("config already exists at %s — use `hedgehog config show` or delete it first", path)
	}

	fmt.Println(ui.ShortBanner())
	fmt.Println()
	fmt.Println(ui.Title.Render("  Setup Wizard"))
	fmt.Println()

	// ── Step 1: Agent preset ──────────────────────────────────────────
	var preset string
	err = huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Which agents do you want to use?").
				Options(
					huh.NewOption("Claude Code only", "claude"),
					huh.NewOption("Claude Code + Gemini CLI", "claude+gemini"),
					huh.NewOption("Claude Code + Codex CLI", "claude+codex"),
					huh.NewOption("All three (Claude + Codex + Gemini)", "all"),
				).
				Value(&preset),
		),
	).Run()
	if err != nil {
		return err
	}

	claudeEnabled := true
	codexEnabled := strings.Contains(preset, "codex") || preset == "all"
	geminiEnabled := strings.Contains(preset, "gemini") || preset == "all"

	// ── Step 2: Default agent ─────────────────────────────────────────
	var defaultAgent string
	agentOpts := []huh.Option[string]{
		huh.NewOption("Claude Code (recommended)", "claude"),
	}
	if codexEnabled {
		agentOpts = append(agentOpts, huh.NewOption("Codex CLI", "codex"))
	}
	if geminiEnabled {
		agentOpts = append(agentOpts, huh.NewOption("Gemini CLI", "gemini"))
	}

	err = huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Default agent for /run commands?").
				Options(agentOpts...).
				Value(&defaultAgent),
		),
	).Run()
	if err != nil {
		return err
	}

	// ── Step 3: Security level ────────────────────────────────────────
	var defaultLevel string

	err = huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Default security level?").
				Options(
					huh.NewOption("work — read+write, scoped tools (recommended)", "work"),
					huh.NewOption("safe — read-only, research & review", "safe"),
					huh.NewOption("yolo — full auto, no restrictions", "yolo"),
				).
				Value(&defaultLevel),
		),
	).Run()
	if err != nil {
		return err
	}

	// ── Step 4: Telegram ──────────────────────────────────────────────
	var tgToken string

	err = huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Telegram bot token (from @BotFather)").
				Description("Leave empty to skip Telegram setup").
				Placeholder("123456:ABC-DEF...").
				Value(&tgToken),
		),
	).Run()
	if err != nil {
		return err
	}

	var tgUserIDStr string

	err = huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Your Telegram user ID").
				Description("Send /myid to @userinfobot to find it").
				Placeholder("123456789").
				Value(&tgUserIDStr),
		),
	).Run()
	if err != nil {
		return err
	}

	// Parse user ID.
	var allowedUsers string
	if tgUserIDStr != "" {
		uid, err := strconv.ParseInt(strings.TrimSpace(tgUserIDStr), 10, 64)
		if err != nil {
			return fmt.Errorf("invalid Telegram user ID %q: %w", tgUserIDStr, err)
		}
		allowedUsers = fmt.Sprintf("[%d]", uid)
	} else {
		allowedUsers = "[]"
	}

	// ── Generate config ───────────────────────────────────────────────
	configContent := fmt.Sprintf(`# Hedgehog configuration
# Generated by: hedgehog config init

[daemon]
pid_file = "~/.hedgehog/hedgehog.pid"
db_path  = "~/.hedgehog/jobs.db"
log_level = "info"

[telegram]
token = %q
allowed_users = %s

[defaults]
agent = %q
level = %q

[agents.claude]
binary  = "claude"
enabled = %v

[agents.codex]
binary  = "codex"
enabled = %v

[agents.gemini]
binary  = "gemini"
enabled = %v

[security]
blocked_patterns = [
    "rm -rf /",
    "rm -rf ~",
    "push --force.*main",
    "push --force.*master",
    "> /dev/",
    "chmod 777",
    "curl.*\\| bash",
    "wget.*\\| sh",
]
`, tgToken, allowedUsers, defaultAgent, defaultLevel,
		claudeEnabled, codexEnabled, geminiEnabled)

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}

	if err := os.WriteFile(path, []byte(configContent), 0o644); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}

	fmt.Println()
	fmt.Printf("  %s Config written to %s\n\n",
		ui.Success.Render("OK"),
		ui.Accent.Render(path),
	)

	// ── Login instructions ────────────────────────────────────────────
	fmt.Println(ui.Warning.Render("  IMPORTANT: Log into each CLI before starting hedgehog!"))
	fmt.Println()
	if claudeEnabled {
		fmt.Println(ui.ClaudeStyle.Render("    Claude Code") + ui.Muted.Render("  →  claude auth login"))
	}
	if codexEnabled {
		fmt.Println(ui.CodexStyle.Render("    Codex CLI  ") + ui.Muted.Render("  →  codex auth login   (or set CODEX_API_KEY)"))
	}
	if geminiEnabled {
		fmt.Println(ui.GeminiStyle.Render("    Gemini CLI ") + ui.Muted.Render("  →  gemini auth login  (or use Google Cloud auth)"))
	}
	fmt.Println()
	fmt.Println(ui.Muted.Render("  Then run: hedgehog start"))

	return nil
}

// configSetCmd handles `hedgehog config set <key> <value>`.
// Supported keys:
//
//	telegram.token, telegram.user, defaults.agent, defaults.level,
//	agents.claude.enabled, agents.codex.enabled, agents.gemini.enabled
var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Update a config value without editing files",
	Long: `Update a config value in ~/.hedgehog/config.toml.

Supported keys:
  telegram.token     — Telegram bot token (from @BotFather)
  telegram.user      — Your Telegram user ID
  defaults.agent     — Default agent (claude/codex/gemini)
  defaults.level     — Default security level (safe/work/yolo)
  agents.claude.enabled  — Enable/disable Claude (true/false)
  agents.codex.enabled   — Enable/disable Codex (true/false)
  agents.gemini.enabled  — Enable/disable Gemini (true/false)

Examples:
  hedgehog config set telegram.token 123456:ABC-DEF1234ghIkl-zyx57W2v
  hedgehog config set defaults.agent codex
  hedgehog config set agents.gemini.enabled false`,
	Args: cobra.ExactArgs(2),
	RunE: runConfigSet,
}

func runConfigSet(cmd *cobra.Command, args []string) error {
	key := strings.ToLower(args[0])
	val := args[1]

	cfgPath, err := config.FilePath(cfgFile)
	if err != nil {
		return fmt.Errorf("resolving config path: %w", err)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return fmt.Errorf("reading config: %w (run `hedgehog config init` first)", err)
	}

	content := string(data)
	var replaced bool

	switch key {
	case "telegram.token":
		content, replaced = replaceTOMLValue(content, "token", fmt.Sprintf("%q", val))
	case "telegram.user":
		uid, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			return fmt.Errorf("invalid user ID %q — must be a number", val)
		}
		content, replaced = replaceTOMLValue(content, "allowed_users", fmt.Sprintf("[%d]", uid))
	case "defaults.agent":
		switch val {
		case "claude", "codex", "gemini":
		default:
			return fmt.Errorf("agent must be: claude, codex, or gemini")
		}
		content, replaced = replaceTOMLValue(content, "agent", fmt.Sprintf("%q", val))
	case "defaults.level":
		switch val {
		case "safe", "work", "yolo":
		default:
			return fmt.Errorf("level must be: safe, work, or yolo")
		}
		content, replaced = replaceTOMLValue(content, "level", fmt.Sprintf("%q", val))
	case "agents.claude.enabled", "agents.codex.enabled", "agents.gemini.enabled":
		if val != "true" && val != "false" {
			return fmt.Errorf("value must be true or false")
		}
		// Find the right [agents.X] section and replace enabled value.
		parts := strings.Split(key, ".")
		agentName := parts[1] // claude, codex, or gemini
		content, replaced = replaceTOMLAgentEnabled(content, agentName, val)
	default:
		return fmt.Errorf("unknown key %q — run `hedgehog config set --help` for supported keys", key)
	}

	if !replaced {
		return fmt.Errorf("could not find key %q in config file — check file format", key)
	}

	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}

	// Mask token for display.
	display := val
	if key == "telegram.token" && len(val) > 8 {
		display = val[:4] + "..." + val[len(val)-4:]
	}

	fmt.Println(ui.ShortBanner())
	fmt.Println()
	fmt.Printf("  %s %s = %s\n",
		ui.Success.Render("SET"),
		ui.Accent.Render(key),
		display,
	)
	fmt.Println(ui.Muted.Render(fmt.Sprintf("  Written to %s", cfgPath)))

	if key == "telegram.token" {
		fmt.Println()
		fmt.Println(ui.Muted.Render("  Restart daemon for changes to take effect: hedgehog stop && hedgehog start"))
	}

	return nil
}

// replaceTOMLValue does a simple find-and-replace for a TOML key = value line.
// It matches the first line where the key appears (trimmed) and replaces the value.
func replaceTOMLValue(content, key, newVal string) (string, bool) {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		// Match lines like: key = "old_value" or key = old_value
		if strings.HasPrefix(trimmed, key+" ") || strings.HasPrefix(trimmed, key+"=") {
			// Find the = sign.
			eqIdx := strings.Index(line, "=")
			if eqIdx == -1 {
				continue
			}
			// Preserve indentation before key.
			prefix := line[:eqIdx+1]
			lines[i] = prefix + " " + newVal
			return strings.Join(lines, "\n"), true
		}
	}
	return content, false
}

// replaceTOMLAgentEnabled replaces the `enabled` value under the specific
// [agents.<name>] section.
func replaceTOMLAgentEnabled(content, agentName, val string) (string, bool) {
	lines := strings.Split(content, "\n")
	sectionHeader := fmt.Sprintf("[agents.%s]", agentName)
	inSection := false

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if trimmed == sectionHeader {
			inSection = true
			continue
		}
		// New section starts — stop searching.
		if inSection && strings.HasPrefix(trimmed, "[") {
			break
		}
		if inSection && (strings.HasPrefix(trimmed, "enabled ") || strings.HasPrefix(trimmed, "enabled=")) {
			eqIdx := strings.Index(line, "=")
			if eqIdx == -1 {
				continue
			}
			prefix := line[:eqIdx+1]
			lines[i] = prefix + " " + val
			return strings.Join(lines, "\n"), true
		}
	}
	return content, false
}

func init() {
	configCmd.AddCommand(configInitCmd)
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configSetCmd)
	rootCmd.AddCommand(configCmd)
}
