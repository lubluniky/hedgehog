package council

import (
	"context"
	"strings"
	"time"

	"github.com/lubluniky/hedgehog/internal/agent"
)

// OnTextFunc is called with each text chunk as it arrives from an agent.
type OnTextFunc func(agentName, text string)

// RunAgent invokes a single agent with the given prompt, collects all text
// output into a Response, and calls onText for each chunk if non-nil.
func RunAgent(ctx context.Context, ag agent.Agent, prompt, workDir, level string, onText OnTextFunc) Response {
	start := time.Now()
	name := ag.Name()

	events, err := ag.Run(ctx, agent.RunOpts{
		Prompt:  prompt,
		WorkDir: workDir,
		Level:   agent.SecurityLevel(level),
	})
	if err != nil {
		return Response{
			Agent:    name,
			Error:    err.Error(),
			Duration: time.Since(start),
		}
	}

	var output strings.Builder
	var lastErr string

	for ev := range events {
		switch ev.Type {
		case agent.EventText:
			output.WriteString(ev.Content)
			if onText != nil {
				onText(name, ev.Content)
			}
		case agent.EventError:
			lastErr = ev.Content
		case agent.EventDone:
			// stream finished
		}
	}

	resp := Response{
		Agent:    name,
		Content:  output.String(),
		Duration: time.Since(start),
	}
	if lastErr != "" && resp.Content == "" {
		resp.Error = lastErr
	}
	return resp
}
