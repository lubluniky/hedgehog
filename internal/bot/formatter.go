// Package bot implements the Telegram bot interface for hedgehog, including
// command handling, authentication, live output streaming, and inline keyboards.
package bot

import (
	"fmt"
	"strings"
	"time"

	"github.com/lubluniky/hedgehog/internal/job"
)

const (
	// Telegram message length limit.
	telegramMaxLength = 4096
	// We reserve some space for the status header and truncation notice.
	streamMaxLength = 3500
)

// TruncateForTelegram ensures text fits within Telegram's message limit.
// If the text is too long, it keeps the last lines that fit and prepends
// a truncation notice.
func TruncateForTelegram(text string, maxLen int) string {
	if len(text) <= maxLen {
		return text
	}
	notice := "... (truncated) ...\n"
	remaining := maxLen - len(notice)
	if remaining <= 0 {
		return text[:maxLen]
	}
	// Keep the tail (most recent output).
	return notice + text[len(text)-remaining:]
}

// FormatJobStatus formats a single job for Telegram display.
func FormatJobStatus(j *job.Job) string {
	status := statusEmoji(j.Status) + " " + string(j.Status)
	shortID := j.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Job %s\n", shortID)
	fmt.Fprintf(&b, "Agent: %s | Level: %s\n", j.Agent, string(j.Level))
	fmt.Fprintf(&b, "Status: %s\n", status)

	prompt := j.Prompt
	if len(prompt) > 100 {
		prompt = prompt[:97] + "..."
	}
	fmt.Fprintf(&b, "Prompt: %s\n", prompt)
	fmt.Fprintf(&b, "Created: %s", j.CreatedAt.Format(time.RFC822))

	if j.Error != "" {
		errMsg := j.Error
		if len(errMsg) > 200 {
			errMsg = errMsg[:197] + "..."
		}
		fmt.Fprintf(&b, "\nError: %s", errMsg)
	}

	return b.String()
}

// FormatJobList formats a slice of jobs as a Telegram-friendly list.
func FormatJobList(jobs []*job.Job) string {
	if len(jobs) == 0 {
		return "No jobs found."
	}

	var b strings.Builder
	b.WriteString("Recent jobs:\n\n")
	for i, j := range jobs {
		shortID := j.ID
		if len(shortID) > 8 {
			shortID = shortID[:8]
		}
		emoji := statusEmoji(j.Status)
		prompt := j.Prompt
		if len(prompt) > 50 {
			prompt = prompt[:47] + "..."
		}
		fmt.Fprintf(&b, "%s %s [%s/%s] %s\n", emoji, shortID, j.Agent, string(j.Level), prompt)
		if i < len(jobs)-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// FormatStreamHeader builds the header shown above streaming output.
func FormatStreamHeader(j *job.Job) string {
	shortID := j.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	emoji := statusEmoji(j.Status)
	return fmt.Sprintf("%s Job %s [%s/%s]\n---\n", emoji, shortID, j.Agent, string(j.Level))
}

func statusEmoji(s job.Status) string {
	switch s {
	case job.StatusPending:
		return "[ ]"
	case job.StatusRunning:
		return "[~]"
	case job.StatusCompleted:
		return "[+]"
	case job.StatusFailed:
		return "[!]"
	case job.StatusCancelled:
		return "[x]"
	default:
		return "[?]"
	}
}
