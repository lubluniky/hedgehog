package agent

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
)

// Allowed-tool sets per security level for Claude Code.
var claudeAllowedTools = map[SecurityLevel]string{
	LevelSafe: "Read,Glob,Grep,WebSearch,WebFetch",
	LevelWork: strings.Join([]string{
		"Read", "Edit", "Write", "Glob", "Grep",
		"Bash(npm *)", "Bash(python *)", "Bash(node *)", "Bash(go *)",
		"Bash(git diff *)", "Bash(git status *)", "Bash(git log *)",
		"Bash(git add *)", "Bash(git commit *)",
	}, ","),
}

// ClaudeAgent runs Claude Code CLI as a subprocess.
type ClaudeAgent struct {
	Binary string // path or name of the claude binary (default "claude")
	proc   process
}

func NewClaudeAgent() *ClaudeAgent {
	return &ClaudeAgent{Binary: "claude"}
}

func (a *ClaudeAgent) Name() string { return "claude" }

func (a *ClaudeAgent) IsAvailable() bool {
	_, err := exec.LookPath(a.binary())
	return err == nil
}

func (a *ClaudeAgent) Run(ctx context.Context, opts RunOpts) (<-chan Event, error) {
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
					// Lines channel closed; wait for process exit.
					<-done
					if msg := stderrBuf.String(); msg != "" {
						events <- Event{Type: EventError, Content: strings.TrimSpace(msg)}
					}
					events <- Event{Type: EventDone}
					return
				}
				if ev, ok := parseClaudeLine(line); ok {
					events <- ev
				}
			case <-done:
				// Drain remaining lines.
				for line := range lines {
					if ev, ok := parseClaudeLine(line); ok {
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

func (a *ClaudeAgent) Stop() error {
	return a.proc.stop()
}

func (a *ClaudeAgent) binary() string {
	if a.Binary != "" {
		return a.Binary
	}
	return "claude"
}

func (a *ClaudeAgent) buildArgs(opts RunOpts) []string {
	args := []string{"-p", opts.Prompt, "--output-format", "stream-json"}

	if opts.SessionID != "" {
		args = append(args, "--resume", opts.SessionID)
	}

	if opts.Level == LevelYolo {
		args = append(args, "--dangerously-skip-permissions")
	} else {
		if tools, ok := claudeAllowedTools[opts.Level]; ok {
			args = append(args, "--allowedTools", tools)
		}
	}

	args = append(args, opts.ExtraArgs...)
	return args
}

// parseClaudeLine attempts to parse a single JSON line from Claude's
// stream-json output and converts it into an Event.
func parseClaudeLine(line string) (Event, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Event{}, false
	}

	raw := json.RawMessage(line)

	// Try to determine the event type from the JSON structure.
	var envelope struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
		Result struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Event{}, false
	}

	switch envelope.Type {
	case "assistant":
		// Complete assistant message with content blocks.
		var texts []string
		for _, c := range envelope.Content {
			switch c.Type {
			case "text":
				texts = append(texts, c.Text)
			case "tool_use":
				return Event{Type: EventToolUse, Raw: raw}, true
			}
		}
		if len(texts) > 0 {
			return Event{Type: EventText, Content: strings.Join(texts, "\n"), Raw: raw}, true
		}

	case "content_block_delta":
		if envelope.Delta.Type == "text_delta" && envelope.Delta.Text != "" {
			return Event{Type: EventText, Content: envelope.Delta.Text, Raw: raw}, true
		}
		if envelope.Delta.Type == "input_json_delta" {
			return Event{Type: EventToolUse, Raw: raw}, true
		}

	case "result":
		// Final result message.
		var texts []string
		for _, c := range envelope.Result.Content {
			if c.Type == "text" {
				texts = append(texts, c.Text)
			}
		}
		if len(texts) > 0 {
			return Event{Type: EventText, Content: strings.Join(texts, "\n"), Raw: raw}, true
		}

	case "error":
		return Event{Type: EventError, Raw: raw}, true
	}

	return Event{}, false
}
