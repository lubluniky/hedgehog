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
	args := []string{"-p", opts.Prompt, "--output-format", "stream-json"}

	if opts.Level == LevelWork || opts.Level == LevelYolo {
		args = append(args, "--yolo")
	}

	args = append(args, opts.ExtraArgs...)
	return args
}

// parseGeminiLine parses a single JSON line from Gemini CLI --output-format stream-json.
//
// Real format (observed):
//
//	{"type":"init","session_id":"...","model":"auto-gemini-3"}
//	{"type":"message","role":"user","content":"2+2"}
//	{"type":"message","role":"assistant","content":"4","delta":true}
//	{"type":"result","status":"success","stats":{...}}
func parseGeminiLine(line string) (Event, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Event{}, false
	}

	raw := json.RawMessage(line)

	var envelope struct {
		Type    string `json:"type"`
		Role    string `json:"role"`
		Content string `json:"content"`
		Status  string `json:"status"`
		Delta   bool   `json:"delta"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Event{}, false
	}

	switch envelope.Type {
	case "message":
		if envelope.Role == "assistant" && envelope.Content != "" {
			return Event{Type: EventText, Content: envelope.Content, Raw: raw}, true
		}

	case "result":
		// End of execution — we'll get EventDone from process exit.

	case "error":
		return Event{Type: EventError, Content: envelope.Content, Raw: raw}, true

	case "init":
		// Session init — skip silently.
	}

	return Event{}, false
}
