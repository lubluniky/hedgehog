package agent

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
)

// CodexAgent runs the OpenAI Codex CLI as a subprocess.
type CodexAgent struct {
	Binary string // path or name of the codex binary (default "codex")
	proc   process
}

func NewCodexAgent() *CodexAgent {
	return &CodexAgent{Binary: "codex"}
}

func (a *CodexAgent) Name() string { return "codex" }

func (a *CodexAgent) IsAvailable() bool {
	_, err := exec.LookPath(a.binary())
	return err == nil
}

func (a *CodexAgent) Run(ctx context.Context, opts RunOpts) (<-chan Event, error) {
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
				if ev, ok := parseCodexLine(line); ok {
					events <- ev
				}
			case <-done:
				for line := range lines {
					if ev, ok := parseCodexLine(line); ok {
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

func (a *CodexAgent) Stop() error {
	return a.proc.stop()
}

func (a *CodexAgent) binary() string {
	if a.Binary != "" {
		return a.Binary
	}
	return "codex"
}

func (a *CodexAgent) buildArgs(opts RunOpts) []string {
	var args []string

	switch opts.Level {
	case LevelSafe:
		args = []string{"exec", "--sandbox", "read-only", "--json", opts.Prompt}
	case LevelWork:
		args = []string{"exec", "--sandbox", "workspace-write", "--json", opts.Prompt}
	case LevelYolo:
		args = []string{"exec", "--full-auto", "--json", opts.Prompt}
	default:
		args = []string{"exec", "--sandbox", "workspace-write", "--json", opts.Prompt}
	}

	args = append(args, opts.ExtraArgs...)
	return args
}

// parseCodexLine parses a single JSON line from Codex CLI output.
func parseCodexLine(line string) (Event, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Event{}, false
	}

	raw := json.RawMessage(line)

	var envelope struct {
		Type    string `json:"type"`
		Content string `json:"content"`
		Text    string `json:"text"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Event{}, false
	}

	switch envelope.Type {
	case "message":
		content := envelope.Content
		if content == "" {
			content = envelope.Message.Content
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
		// Try to extract any text content from unknown types.
		content := envelope.Content
		if content == "" {
			content = envelope.Text
		}
		if content != "" {
			return Event{Type: EventText, Content: content, Raw: raw}, true
		}
	}

	return Event{}, false
}
