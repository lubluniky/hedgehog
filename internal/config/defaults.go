package config

import "github.com/spf13/viper"

// setDefaults configures sensible default values for all configuration fields.
func setDefaults(v *viper.Viper) {
	// Daemon
	v.SetDefault("daemon.pid_file", "~/.hedgehog/hedgehog.pid")
	v.SetDefault("daemon.db_path", "~/.hedgehog/jobs.db")
	v.SetDefault("daemon.log_level", "info")

	// Telegram — no token by default; must be configured.
	v.SetDefault("telegram.token", "")
	v.SetDefault("telegram.allowed_users", []int64{})

	// Defaults
	v.SetDefault("defaults.agent", "claude")
	v.SetDefault("defaults.level", "work")
	v.SetDefault("defaults.work_dir", "~/projects")

	// Agents
	v.SetDefault("agents.claude.binary", "claude")
	v.SetDefault("agents.claude.enabled", true)
	v.SetDefault("agents.codex.binary", "codex")
	v.SetDefault("agents.codex.enabled", true)
	v.SetDefault("agents.gemini.binary", "gemini")
	v.SetDefault("agents.gemini.enabled", true)

	// Security
	v.SetDefault("security.allowed_dirs", []string{"~/projects"})
	v.SetDefault("security.blocked_patterns", []string{
		`rm -rf /`,
		`rm -rf ~`,
		`push --force.*main`,
		`push --force.*master`,
		`> /dev/`,
		`chmod 777`,
		`curl.*\| bash`,
		`wget.*\| sh`,
	})
}
