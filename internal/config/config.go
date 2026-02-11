// Package config provides configuration loading and validation for hedgehog.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

// Config holds all hedgehog configuration.
type Config struct {
	Daemon   DaemonConfig   `mapstructure:"daemon"`
	Telegram TelegramConfig `mapstructure:"telegram"`
	Defaults DefaultsConfig `mapstructure:"defaults"`
	Agents   AgentsConfig   `mapstructure:"agents"`
	Security SecurityConfig `mapstructure:"security"`
}

// DaemonConfig controls the background daemon process.
type DaemonConfig struct {
	PidFile  string `mapstructure:"pid_file"`
	DbPath   string `mapstructure:"db_path"`
	LogLevel string `mapstructure:"log_level"`
}

// TelegramConfig holds Telegram bot credentials and access control.
type TelegramConfig struct {
	Token        string  `mapstructure:"token"`
	AllowedUsers []int64 `mapstructure:"allowed_users"`
}

// DefaultsConfig provides default values for job submission.
type DefaultsConfig struct {
	Agent string `mapstructure:"agent"`
	Level string `mapstructure:"level"`
}

// AgentsConfig holds per-agent binary configuration.
type AgentsConfig struct {
	Claude AgentEntry `mapstructure:"claude"`
	Codex  AgentEntry `mapstructure:"codex"`
	Gemini AgentEntry `mapstructure:"gemini"`
}

// AgentEntry configures a single agent binary.
type AgentEntry struct {
	Binary  string `mapstructure:"binary"`
	Enabled bool   `mapstructure:"enabled"`
}

// SecurityConfig defines security constraints for agent execution.
type SecurityConfig struct {
	BlockedPatterns []string `mapstructure:"blocked_patterns"`
}

// FilePath returns the path to the config file. If cfgFile is provided it's
// used directly; otherwise falls back to ~/.hedgehog/config.toml.
func FilePath(cfgFile string) (string, error) {
	if cfgFile != "" {
		return expandPath(cfgFile)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".hedgehog", "config.toml"), nil
}

// Load reads configuration from the given path (or the default location)
// and returns a validated Config.
func Load(cfgFile string) (*Config, error) {
	v := viper.New()
	v.SetConfigType("toml")

	setDefaults(v)

	if cfgFile != "" {
		expanded, err := expandPath(cfgFile)
		if err != nil {
			return nil, fmt.Errorf("expanding config path: %w", err)
		}
		v.SetConfigFile(expanded)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("determining home directory: %w", err)
		}
		v.AddConfigPath(filepath.Join(home, ".hedgehog"))
		v.SetConfigName("config")
	}

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("reading config: %w", err)
		}
		// Config file not found — proceed with defaults.
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}

	if err := expandPaths(&cfg); err != nil {
		return nil, fmt.Errorf("expanding paths: %w", err)
	}

	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("validating config: %w", err)
	}

	return &cfg, nil
}

// expandPaths resolves ~ in all path fields.
func expandPaths(cfg *Config) error {
	var err error
	cfg.Daemon.PidFile, err = expandPath(cfg.Daemon.PidFile)
	if err != nil {
		return err
	}
	cfg.Daemon.DbPath, err = expandPath(cfg.Daemon.DbPath)
	if err != nil {
		return err
	}
	return nil
}

// expandPath replaces a leading ~ with the user's home directory.
func expandPath(p string) (string, error) {
	if p == "" {
		return p, nil
	}
	if strings.HasPrefix(p, "~/") || p == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, p[1:]), nil
	}
	return p, nil
}

// validate checks required fields and value constraints.
func validate(cfg *Config) error {
	switch cfg.Defaults.Level {
	case "safe", "work", "yolo":
		// ok
	default:
		return fmt.Errorf("defaults.level must be one of: safe, work, yolo (got %q)", cfg.Defaults.Level)
	}

	switch cfg.Daemon.LogLevel {
	case "debug", "info", "warn", "error":
		// ok
	default:
		return fmt.Errorf("daemon.log_level must be one of: debug, info, warn, error (got %q)", cfg.Daemon.LogLevel)
	}

	switch cfg.Defaults.Agent {
	case "claude", "codex", "gemini":
		// ok
	default:
		return fmt.Errorf("defaults.agent must be one of: claude, codex, gemini (got %q)", cfg.Defaults.Agent)
	}

	return nil
}
