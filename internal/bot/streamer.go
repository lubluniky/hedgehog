package bot

import (
	"context"
	"strings"
	"time"

	"github.com/lubluniky/hedgehog/internal/job"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const (
	streamInterval = 3 * time.Second
)

// StreamToChat polls a running job's output and continuously edits a Telegram
// message with the latest content. It blocks until the job finishes or the
// context is cancelled.
func StreamToChat(
	ctx context.Context,
	b *bot.Bot,
	chatID int64,
	messageID int,
	jobMgr *job.Manager,
	jobID string,
) {
	ticker := time.NewTicker(streamInterval)
	defer ticker.Stop()

	var lastText string

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			j, err := jobMgr.Get(jobID)
			if err != nil {
				return
			}

			output, err := jobMgr.GetOutput(jobID)
			if err != nil {
				output = ""
			}

			header := FormatStreamHeader(j)
			body := TruncateForTelegram(output, streamMaxLength-len(header))
			text := header + body

			if text == lastText {
				if isTerminal(j.Status) {
					// Job is done and we already sent the final text.
					sendFinalOutput(ctx, b, chatID, j, output)
					return
				}
				continue
			}

			// Telegram rejects edits that don't change the text.
			lastText = text

			var markup models.ReplyMarkup
			if !isTerminal(j.Status) {
				markup = StopKeyboard(jobID)
			}

			_, _ = b.EditMessageText(ctx, &bot.EditMessageTextParams{
				ChatID:      chatID,
				MessageID:   messageID,
				Text:        text,
				ReplyMarkup: markup,
			})

			if isTerminal(j.Status) {
				sendFinalOutput(ctx, b, chatID, j, output)
				return
			}
		}
	}
}

// sendFinalOutput sends the complete output. If it's too long for a message,
// it sends it as a text file attachment.
func sendFinalOutput(ctx context.Context, b *bot.Bot, chatID int64, j *job.Job, output string) {
	if output == "" {
		return
	}

	// If the output fits in a single message, no need for a file.
	if len(output) <= telegramMaxLength-200 {
		return
	}

	// Send full output as a document.
	shortID := j.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}

	_, _ = b.SendDocument(ctx, &bot.SendDocumentParams{
		ChatID: chatID,
		Document: &models.InputFileUpload{
			Filename: "output-" + shortID + ".txt",
			Data:     strings.NewReader(output),
		},
		Caption: "Full output for job " + shortID,
	})
}

func isTerminal(s job.Status) bool {
	switch s {
	case job.StatusCompleted, job.StatusFailed, job.StatusCancelled:
		return true
	}
	return false
}
