package bot

import (
	"context"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// authMiddleware returns a Middleware that only allows messages from users
// whose Telegram user ID is in the allowedUsers set.
func authMiddleware(allowedUsers map[int64]struct{}) bot.Middleware {
	return func(next bot.HandlerFunc) bot.HandlerFunc {
		return func(ctx context.Context, b *bot.Bot, update *models.Update) {
			userID := extractUserID(update)
			if userID == 0 {
				// No user context (e.g. channel post) — skip.
				return
			}

			if _, ok := allowedUsers[userID]; !ok {
				// Unauthorized user — send a rejection and stop.
				chatID := extractChatID(update)
				if chatID != 0 {
					_, _ = b.SendMessage(ctx, &bot.SendMessageParams{
						ChatID: chatID,
						Text:   "Unauthorized. Your user ID is not in the allowed list.",
					})
				}
				return
			}

			next(ctx, b, update)
		}
	}
}

// extractUserID returns the Telegram user ID from an update, or 0.
func extractUserID(update *models.Update) int64 {
	if update.Message != nil && update.Message.From != nil {
		return update.Message.From.ID
	}
	if update.CallbackQuery != nil && update.CallbackQuery.From.ID != 0 {
		return update.CallbackQuery.From.ID
	}
	return 0
}

// extractChatID returns the chat ID from an update, or 0.
func extractChatID(update *models.Update) int64 {
	if update.Message != nil {
		return update.Message.Chat.ID
	}
	if update.CallbackQuery != nil && update.CallbackQuery.Message.Message != nil {
		return update.CallbackQuery.Message.Message.Chat.ID
	}
	return 0
}
