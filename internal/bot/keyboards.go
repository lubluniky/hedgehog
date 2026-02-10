package bot

import (
	"fmt"

	"github.com/go-telegram/bot/models"
)

// Callback data prefixes for inline keyboard buttons.
const (
	cbPrefixLevel = "level:"
	cbPrefixAgent = "agent:"
	cbPrefixStop  = "stop:"
)

// LevelKeyboard returns an inline keyboard for selecting a security level.
func LevelKeyboard() *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{Text: "Safe (read-only)", CallbackData: cbPrefixLevel + "safe"},
				{Text: "Work (read+write)", CallbackData: cbPrefixLevel + "work"},
				{Text: "YOLO (unrestricted)", CallbackData: cbPrefixLevel + "yolo"},
			},
		},
	}
}

// AgentKeyboard returns an inline keyboard for selecting an agent.
func AgentKeyboard() *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{Text: "Claude", CallbackData: cbPrefixAgent + "claude"},
				{Text: "Codex", CallbackData: cbPrefixAgent + "codex"},
				{Text: "Gemini", CallbackData: cbPrefixAgent + "gemini"},
			},
		},
	}
}

// StopKeyboard returns an inline keyboard with a stop button for a job.
func StopKeyboard(jobID string) *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{Text: "Stop", CallbackData: fmt.Sprintf("%s%s", cbPrefixStop, jobID)},
			},
		},
	}
}
