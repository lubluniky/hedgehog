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

// parseCodexLine parses a single JSON line from Codex CLI --json output.
//
// Real format (observed):
//
//	{"type":"thread.started","thread_id":"..."}
//	{"type":"turn.started"}
//	{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"4"}}
//	{"type":"turn.completed","usage":{...}}
func parseCodexLine(line string) (Event, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Event{}, false
	}

	raw := json.RawMessage(line)

	var envelope struct {
		Type string `json:"type"`
		Item struct {
			Type string `json:"type"`
			Text string `json:"text"`
			Name string `json:"name"`
		} `json:"item"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Event{}, false
	}

	switch envelope.Type {
	case "item.completed":
		switch envelope.Item.Type {
		case "agent_message":
			if envelope.Item.Text != "" {
				return Event{Type: EventText, Content: envelope.Item.Text, Raw: raw}, true
			}
		case "tool_call", "function_call":
			return Event{Type: EventToolUse, Raw: raw}, true
		}

	case "turn.completed":
		// End of turn — we'll get EventDone from process exit.

	case "error":
		return Event{Type: EventError, Content: envelope.Item.Text, Raw: raw}, true

	case "thread.started", "turn.started":
		// Skip lifecycle events.
	}

	return Event{}, false
}
