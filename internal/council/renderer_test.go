package council

import (
	"strings"
	"testing"
	"time"
)

func TestRenderCouncilHeader_CouncilMode(t *testing.T) {
	cfg := Config{
		Topic:    "tabs vs spaces",
		Mode:     ModeCouncil,
		Agents:   []string{"claude", "gemini"},
		Chairman: "claude",
	}
	out := RenderCouncilHeader(cfg)

	if !strings.Contains(out, "council") {
		t.Error("should contain mode")
	}
	if !strings.Contains(out, "claude") {
		t.Error("should contain chairman name")
	}
	if !strings.Contains(out, "tabs vs spaces") {
		t.Error("should contain topic")
	}
}

func TestRenderCouncilHeader_DebateMode(t *testing.T) {
	cfg := Config{
		Topic:     "best language",
		Mode:      ModeDebate,
		Agents:    []string{"claude", "codex", "gemini"},
		MaxRounds: 3,
	}
	out := RenderCouncilHeader(cfg)

	if !strings.Contains(out, "debate") {
		t.Error("should contain mode")
	}
	if !strings.Contains(out, "3") {
		t.Error("should contain max rounds")
	}
}

func TestRenderStageHeader(t *testing.T) {
	out := RenderStageHeader("Stage 1: Independent Analysis")
	if !strings.Contains(out, "Stage 1") {
		t.Error("should contain stage name")
	}
}

func TestRenderAgentResponse_Success(t *testing.T) {
	resp := Response{
		Agent:    "claude",
		Content:  "This is my thoughtful response.",
		Duration: 2 * time.Second,
	}
	out := RenderAgentResponse(resp)

	if !strings.Contains(out, "claude") {
		t.Error("should contain agent name")
	}
	if !strings.Contains(out, "thoughtful response") {
		t.Error("should contain response content")
	}
	if !strings.Contains(out, "2.0s") {
		t.Error("should contain duration")
	}
}

func TestRenderAgentResponse_Error(t *testing.T) {
	resp := Response{
		Agent:    "codex",
		Error:    "connection timeout",
		Duration: 500 * time.Millisecond,
	}
	out := RenderAgentResponse(resp)

	if !strings.Contains(out, "codex") {
		t.Error("should contain agent name")
	}
	if !strings.Contains(out, "connection timeout") {
		t.Error("should contain error message")
	}
}

func TestRenderSynthesis(t *testing.T) {
	resp := Response{
		Agent:    "gemini",
		Content:  "The final synthesis of all arguments.",
		Duration: 5 * time.Second,
	}
	out := RenderSynthesis(resp)

	if !strings.Contains(out, "CHAIRMAN") {
		t.Error("should contain CHAIRMAN label")
	}
	if !strings.Contains(out, "gemini") {
		t.Error("should contain agent name")
	}
	if !strings.Contains(out, "final synthesis") {
		t.Error("should contain synthesis content")
	}
}

func TestRenderCouncilSummary(t *testing.T) {
	start := time.Now()
	tr := &Transcript{
		StartedAt: start,
		EndedAt:   start.Add(10 * time.Second),
		Stages: []Stage{
			{Name: "s1", Responses: []Response{{}, {}}},
			{Name: "s2", Responses: []Response{{}, {}}},
			{Name: "s3", Responses: []Response{{}}},
		},
	}
	out := RenderCouncilSummary(tr)

	if !strings.Contains(out, "10.0s") {
		t.Error("should contain total duration")
	}
	if !strings.Contains(out, "3") {
		t.Error("should contain stage count")
	}
	if !strings.Contains(out, "5") {
		t.Error("should contain response count")
	}
	if !strings.Contains(out, "Council complete") {
		t.Error("should contain completion message")
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{500 * time.Millisecond, "500ms"},
		{2500 * time.Millisecond, "2.5s"},
		{90 * time.Second, "1m30s"},
	}
	for _, tt := range tests {
		got := formatDuration(tt.d)
		if got != tt.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}
