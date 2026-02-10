package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/borkiss/hedgehog/internal/config"
	"github.com/borkiss/hedgehog/internal/ui"
	"github.com/spf13/cobra"
)

// exampleConfig is the template written by `hedgehog config init`.
const exampleConfig = `# Hedgehog configuration file
# See https://github.com/borkiss/hedgehog for documentation.

[daemon]
pid_file = "~/.hedgehog/hedgehog.pid"
db_path  = "~/.hedgehog/jobs.db"
# Log level: debug, info, warn, error
log_level = "info"

[telegram]
# Bot token from @BotFather
token = ""
# Telegram user IDs allowed to interact with the bot
allowed_users = []

[defaults]
# Default agent: claude, codex, gemini
agent = "claude"
# Default security level: safe, work, yolo
level = "work"
# Default working directory for agent runs
work_dir = "~/projects"

[agents.claude]
binary  = "claude"
enabled = true

[agents.codex]
binary  = "codex"
enabled = true

[agents.gemini]
binary  = "gemini"
enabled = true

[security]
# Directories where agents are permitted to operate
allowed_dirs = ["~/projects"]

# Commands matching any of these regex patterns will be blocked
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
`

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage hedgehog configuration",
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize a new configuration file",
	RunE: func(cmd *cobra.Command, args []string) error {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("determining home dir: %w", err)
		}

		dir := filepath.Join(home, ".hedgehog")
		path := filepath.Join(dir, "config.toml")

		// Check if file already exists.
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("config file already exists at %s — remove it first or edit it directly", path)
		}

		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating config dir: %w", err)
		}

		if err := os.WriteFile(path, []byte(exampleConfig), 0o644); err != nil {
			return fmt.Errorf("writing config: %w", err)
		}

		fmt.Println(ui.ShortBanner())
		fmt.Println()
		fmt.Printf("  %s Config written to %s\n",
			ui.Success.Render("OK"),
			ui.Accent.Render(path),
		)
		fmt.Println(ui.Muted.Render("  Edit it to configure your Telegram bot token and agent settings."))
		return nil
	},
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
		fmt.Println(ui.RenderKeyValue("    work_dir", cfg.Defaults.WorkDir))
		fmt.Println()

		// Agents section
		fmt.Println(ui.Title.Render("  [agents]"))
		fmt.Println(ui.RenderKeyValue("    claude", fmt.Sprintf("binary=%s enabled=%v", cfg.Agents.Claude.Binary, cfg.Agents.Claude.Enabled)))
		fmt.Println(ui.RenderKeyValue("    codex", fmt.Sprintf("binary=%s enabled=%v", cfg.Agents.Codex.Binary, cfg.Agents.Codex.Enabled)))
		fmt.Println(ui.RenderKeyValue("    gemini", fmt.Sprintf("binary=%s enabled=%v", cfg.Agents.Gemini.Binary, cfg.Agents.Gemini.Enabled)))
		fmt.Println()

		// Security section
		fmt.Println(ui.Title.Render("  [security]"))
		fmt.Println(ui.RenderKeyValue("    allowed_dirs", fmt.Sprintf("%v", cfg.Security.AllowedDirs)))
		fmt.Println(ui.RenderKeyValue("    blocked_patterns", fmt.Sprintf("%d patterns", len(cfg.Security.BlockedPatterns))))

		return nil
	},
}

func init() {
	configCmd.AddCommand(configInitCmd)
	configCmd.AddCommand(configShowCmd)
	rootCmd.AddCommand(configCmd)
}
