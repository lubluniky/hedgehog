package agent

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
)

// GeminiAgent runs the Google Gemini CLI as a subprocess.
type GeminiAgent struct {
	Binary string // path or name of the gemini binary (default "gemini")
	proc   process
}

func NewGeminiAgent() *GeminiAgent {
	return &GeminiAgent{Binary: "gemini"}
}

func (a *GeminiAgent) Name() string { return "gemini" }

func (a *GeminiAgent) IsAvailable() bool {
	_, err := exec.LookPath(a.binary())
	return err == nil
}

func (a *GeminiAgent) Run(ctx context.Context, opts RunOpts) (<-chan Event, error) {
	args := a.buildArgs(opts)

	lines, stderrBuf, done, err := a.proc.start(ctx, a.binary(), args, opts.WorkDir)
	if err != nil {
		return nil, err
	}

	events := make(chan Event, 64)
	go func() {
		defer close(events)
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					<-done
					if msg := stderrBuf.String(); msg != "" {
						events <- Event{Type: EventError, Content: strings.TrimSpace(msg)}
					}
					events <- Event{Type: EventDone}
					return
				}
				if ev, ok := parseGeminiLine(line); ok {
					events <- ev
				}
			case <-done:
				for line := range lines {
					if ev, ok := parseGeminiLine(line); ok {
						events <- ev
					}
				}
				if msg := stderrBuf.String(); msg != "" {
					events <- Event{Type: EventError, Content: strings.TrimSpace(msg)}
				}
				events <- Event{Type: EventDone}
				return
			}
		}
	}()

	return events, nil
}

func (a *GeminiAgent) Stop() error {
	return a.proc.stop()
}

func (a *GeminiAgent) binary() string {
	if a.Binary != "" {
		return a.Binary
	}
	return "gemini"
}

func (a *GeminiAgent) buildArgs(opts RunOpts) []string {
	args := []string{"--non-interactive", "--output-format", "ndjson"}

	if opts.Level == LevelWork || opts.Level == LevelYolo {
		args = append(args, "--yolo")
	}

	args = append(args, opts.Prompt)
	args = append(args, opts.ExtraArgs...)
	return args
}

// parseGeminiLine parses a single NDJSON line from Gemini CLI output.
func parseGeminiLine(line string) (Event, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Event{}, false
	}

	raw := json.RawMessage(line)

	var envelope struct {
		Type    string `json:"type"`
		Content string `json:"content"`
		Text    string `json:"text"`
		Parts   []struct {
			Text string `json:"text"`
		} `json:"parts"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Event{}, false
	}

	switch envelope.Type {
	case "text", "response":
		content := envelope.Content
		if content == "" {
			content = envelope.Text
		}
		if content == "" {
			var parts []string
			for _, p := range envelope.Parts {
				if p.Text != "" {
					parts = append(parts, p.Text)
				}
			}
			content = strings.Join(parts, "\n")
		}
		if content != "" {
			return Event{Type: EventText, Content: content, Raw: raw}, true
		}

	case "tool_use", "function_call":
		return Event{Type: EventToolUse, Raw: raw}, true

	case "error":
		content := envelope.Content
		if content == "" {
			content = envelope.Text
		}
		return Event{Type: EventError, Content: content, Raw: raw}, true

	default:
		// Best-effort extraction for unknown types.
		content := envelope.Content
		if content == "" {
			content = envelope.Text
		}
		if content == "" {
			var parts []string
			for _, p := range envelope.Parts {
				if p.Text != "" {
					parts = append(parts, p.Text)
				}
			}
			content = strings.Join(parts, "\n")
		}
		if content != "" {
			return Event{Type: EventText, Content: content, Raw: raw}, true
		}
	}

	return Event{}, false
}
