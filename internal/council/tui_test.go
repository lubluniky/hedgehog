package council

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func testConfig() Config {
	return Config{
		Topic:     "tabs vs spaces",
		Mode:      ModeCouncil,
		Agents:    []string{"claude", "codex"},
		Chairman:  "claude",
		MaxRounds: 2,
		WorkDir:   "/tmp",
		Level:     "safe",
	}
}

func testModel() Model {
	ch := make(chan CouncilEvent) // never used directly in tests
	cfg := testConfig()
	m := NewModel(cfg, ch)
	m.width = 80
	m.height = 40
	m.ready = true
	return m
}

func TestNewModel(t *testing.T) {
	t.Run("council mode has 3 total stages", func(t *testing.T) {
		cfg := testConfig()
		cfg.Mode = ModeCouncil
		m := NewModel(cfg, nil)
		if m.totalStages != 3 {
			t.Errorf("expected 3 total stages for council mode, got %d", m.totalStages)
		}
	})

	t.Run("debate mode has maxRounds+1 total stages", func(t *testing.T) {
		cfg := testConfig()
		cfg.Mode = ModeDebate
		cfg.MaxRounds = 4
		m := NewModel(cfg, nil)
		if m.totalStages != 5 {
			t.Errorf("expected 5 total stages for debate mode with maxRounds=4, got %d", m.totalStages)
		}
	})

	t.Run("initial state is phaseRunning", func(t *testing.T) {
		m := NewModel(testConfig(), nil)
		if m.phase != phaseRunning {
			t.Errorf("expected phaseRunning, got %d", m.phase)
		}
	})
}

func TestHandleEvent_StageStart(t *testing.T) {
	m := testModel()

	m.handleCouncilEvent(CouncilEvent{
		Kind:  StageStart,
		Stage: "Stage 1: Independent Analysis",
	})

	if m.currentStage != "Stage 1: Independent Analysis" {
		t.Errorf("expected currentStage to be set, got %q", m.currentStage)
	}
	if m.stageIndex != 1 {
		t.Errorf("expected stageIndex=1, got %d", m.stageIndex)
	}
	if len(m.agents) != 0 {
		t.Errorf("expected empty agents map, got %d", len(m.agents))
	}
}

func TestHandleEvent_AgentStart(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1"})

	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})

	ai, ok := m.agents["claude"]
	if !ok {
		t.Fatal("expected claude in agents map")
	}
	if ai.state != agentThinking {
		t.Errorf("expected agentThinking, got %d", ai.state)
	}
	if ai.name != "claude" {
		t.Errorf("expected name=claude, got %q", ai.name)
	}
	if ai.startedAt.IsZero() {
		t.Error("expected startedAt to be set")
	}
}

func TestHandleEvent_AgentText(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 3"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})

	m.handleCouncilEvent(CouncilEvent{Kind: AgentText, Agent: "claude", Text: "Hello "})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentText, Agent: "claude", Text: "world"})

	buf, ok := m.streamBufs["claude"]
	if !ok {
		t.Fatal("expected streamBufs to have claude entry")
	}
	if buf.String() != "Hello world" {
		t.Errorf("expected streamBuf='Hello world', got %q", buf.String())
	}
}

func TestHandleEvent_AgentDone_Success(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})

	m.handleCouncilEvent(CouncilEvent{
		Kind:  AgentDone,
		Agent: "claude",
		Response: &Response{
			Agent:    "claude",
			Content:  "Tabs are superior.",
			Duration: 12300 * time.Millisecond,
		},
	})

	ai := m.agents["claude"]
	if ai.state != agentDone {
		t.Errorf("expected agentDone, got %d", ai.state)
	}
	if ai.response != "Tabs are superior." {
		t.Errorf("unexpected response: %q", ai.response)
	}
	if ai.duration == 0 {
		t.Error("expected duration to be frozen (non-zero) on AgentDone")
	}
}

func TestAgentDone_TimerFreezes(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	time.Sleep(10 * time.Millisecond)
	m.handleCouncilEvent(CouncilEvent{
		Kind:     AgentDone,
		Agent:    "claude",
		Response: &Response{Agent: "claude", Content: "done"},
	})

	d1 := m.agents["claude"].duration
	time.Sleep(50 * time.Millisecond)
	d2 := m.agents["claude"].duration

	if d1 != d2 {
		t.Errorf("timer should be frozen after AgentDone, but d1=%v d2=%v", d1, d2)
	}
}

func TestRenderAgentStatusRows_WithStreamingPreview(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentText, Agent: "claude", Text: "I think tabs are better\nbecause of accessibility"})

	rows := m.renderAgentStatusRows()

	if !strings.Contains(rows, "thinking") {
		t.Error("expected 'thinking' for claude")
	}
	if !strings.Contains(rows, "tabs are better") {
		t.Error("expected streaming text preview in status rows")
	}
}

func TestHandleEvent_AgentDone_Failure(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "codex"})

	m.handleCouncilEvent(CouncilEvent{
		Kind:  AgentDone,
		Agent: "codex",
		Response: &Response{
			Agent: "codex",
			Error: "connection refused",
		},
	})

	ai := m.agents["codex"]
	if ai.state != agentFailed {
		t.Errorf("expected agentFailed, got %d", ai.state)
	}
}

func TestHandleEvent_StageDone(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	m.handleCouncilEvent(CouncilEvent{
		Kind:  AgentDone,
		Agent: "claude",
		Response: &Response{Agent: "claude", Content: "Tabs rule."},
	})

	m.handleCouncilEvent(CouncilEvent{Kind: StageDone, Stage: "Stage 1"})

	if len(m.completedStages) != 1 {
		t.Fatalf("expected 1 completed stage, got %d", len(m.completedStages))
	}
	if m.completedStages[0].name != "Stage 1" {
		t.Errorf("expected archived stage name 'Stage 1', got %q", m.completedStages[0].name)
	}
	if len(m.completedStages[0].responses) != 1 {
		t.Errorf("expected 1 response in archived stage, got %d", len(m.completedStages[0].responses))
	}
}

func TestHandleEvent_CouncilDone(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: CouncilDone})

	if m.phase != phaseFinished {
		t.Errorf("expected phaseFinished, got %d", m.phase)
	}
}

func TestHandleEvent_CouncilDone_WithError(t *testing.T) {
	m := testModel()
	err := fmt.Errorf("all agents failed")
	m.handleCouncilEvent(CouncilEvent{Kind: CouncilDone, Error: err})

	if m.phase != phaseFinished {
		t.Errorf("expected phaseFinished, got %d", m.phase)
	}
	if m.err == nil || m.err.Error() != "all agents failed" {
		t.Errorf("expected error 'all agents failed', got %v", m.err)
	}
}

func TestHandleEvent_FullCouncilSequence(t *testing.T) {
	m := testModel()

	// Stage 1: Independent Analysis
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1: Independent Analysis"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "codex"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "claude", Response: &Response{Agent: "claude", Content: "Tabs."}})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "codex", Response: &Response{Agent: "codex", Content: "Spaces."}})
	m.handleCouncilEvent(CouncilEvent{Kind: StageDone, Stage: "Stage 1: Independent Analysis"})

	// Stage 2: Peer Review
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 2: Peer Review"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "codex"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "claude", Response: &Response{Agent: "claude", Content: "Review of codex."}})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "codex", Response: &Response{Agent: "codex", Content: "Review of claude."}})
	m.handleCouncilEvent(CouncilEvent{Kind: StageDone, Stage: "Stage 2: Peer Review"})

	// Stage 3: Chairman Synthesis
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 3: Chairman Synthesis"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentText, Agent: "claude", Text: "Final synthesis."})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "claude", Response: &Response{Agent: "claude", Content: "Final synthesis."}})
	m.handleCouncilEvent(CouncilEvent{Kind: StageDone, Stage: "Stage 3: Chairman Synthesis"})

	m.handleCouncilEvent(CouncilEvent{Kind: CouncilDone})

	if len(m.completedStages) != 3 {
		t.Fatalf("expected 3 completed stages, got %d", len(m.completedStages))
	}
	if m.completedStages[0].name != "Stage 1: Independent Analysis" {
		t.Errorf("stage 0: unexpected name %q", m.completedStages[0].name)
	}
	if m.completedStages[1].name != "Stage 2: Peer Review" {
		t.Errorf("stage 1: unexpected name %q", m.completedStages[1].name)
	}
	if m.completedStages[2].name != "Stage 3: Chairman Synthesis" {
		t.Errorf("stage 2: unexpected name %q", m.completedStages[2].name)
	}
	if m.phase != phaseFinished {
		t.Errorf("expected phaseFinished, got %d", m.phase)
	}
	if m.stageIndex != 3 {
		t.Errorf("expected stageIndex=3, got %d", m.stageIndex)
	}
}

func TestHandleEvent_FullDebateSequence(t *testing.T) {
	cfg := testConfig()
	cfg.Mode = ModeDebate
	cfg.MaxRounds = 2
	m := NewModel(cfg, nil)
	m.width = 80
	m.height = 40
	m.ready = true

	rounds := []string{"Round 0: Opening Statements", "Round 1: Rebuttal", "Round 2: Final Arguments"}
	for _, round := range rounds {
		m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: round})
		m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
		m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "codex"})
		m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "claude", Response: &Response{Agent: "claude", Content: "Position."}})
		m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "codex", Response: &Response{Agent: "codex", Content: "Counter."}})
		m.handleCouncilEvent(CouncilEvent{Kind: StageDone, Stage: round})
	}

	m.handleCouncilEvent(CouncilEvent{Kind: CouncilDone})

	if len(m.completedStages) != 3 {
		t.Fatalf("expected 3 completed stages, got %d", len(m.completedStages))
	}
	for i, round := range rounds {
		if m.completedStages[i].name != round {
			t.Errorf("stage %d: expected %q, got %q", i, round, m.completedStages[i].name)
		}
	}
}

func TestRenderBody_CompletedStages(t *testing.T) {
	m := testModel()

	// Complete a stage.
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1: Independent Analysis"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "claude", Response: &Response{Agent: "claude", Content: "Tabs are great."}})
	m.handleCouncilEvent(CouncilEvent{Kind: StageDone, Stage: "Stage 1: Independent Analysis"})

	body := m.renderBody()

	if !strings.Contains(body, "Independent Analysis") {
		t.Error("expected body to contain stage header")
	}
	if !strings.Contains(body, "Tabs are great") {
		t.Error("expected body to contain response content")
	}
}

func TestRenderBody_StreamingBox(t *testing.T) {
	m := testModel()

	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 3: Chairman Synthesis"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentText, Agent: "claude", Text: "Streaming synthesis text..."})

	body := m.renderBody()

	if !strings.Contains(body, "CHAIRMAN") {
		t.Error("expected body to contain CHAIRMAN badge")
	}
	if !strings.Contains(body, "Streaming synthesis text...") {
		t.Error("expected body to contain streaming text")
	}
}

func TestRenderBody_Summary(t *testing.T) {
	m := testModel()
	m.phase = phaseFinished
	m.transcript = &Transcript{
		Config:    m.cfg,
		StartedAt: time.Now().Add(-30 * time.Second),
		EndedAt:   time.Now(),
		Stages: []Stage{
			{Name: "Stage 1", Responses: []Response{{Agent: "claude", Content: "done"}}},
		},
	}

	body := m.renderBody()

	if !strings.Contains(body, "Council complete") {
		t.Error("expected body to contain 'Council complete' when finished")
	}
}

func TestRenderAgentStatusRows(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 2"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "claude"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "codex"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "codex", Response: &Response{Agent: "codex", Content: "done"}})

	// Fail gemini.
	m.handleCouncilEvent(CouncilEvent{Kind: AgentStart, Agent: "gemini"})
	m.handleCouncilEvent(CouncilEvent{Kind: AgentDone, Agent: "gemini", Response: &Response{Agent: "gemini", Error: "timeout"}})

	rows := m.renderAgentStatusRows()

	if !strings.Contains(rows, "thinking") {
		t.Error("expected 'thinking' for claude")
	}
	if !strings.Contains(rows, "done") {
		t.Error("expected 'done' for codex")
	}
	if !strings.Contains(rows, "failed") {
		t.Error("expected 'failed' for gemini")
	}
}

func TestRenderHeader(t *testing.T) {
	m := testModel()
	m.handleCouncilEvent(CouncilEvent{Kind: StageStart, Stage: "Stage 1"})

	header := m.renderHeader()

	if !strings.Contains(header, "council") {
		t.Error("expected header to contain mode")
	}
	if !strings.Contains(header, "claude") {
		t.Error("expected header to contain agent name")
	}
	if !strings.Contains(header, "codex") {
		t.Error("expected header to contain agent name")
	}
	if !strings.Contains(header, "tabs vs spaces") {
		t.Error("expected header to contain topic")
	}
	if !strings.Contains(header, "Stage 1") {
		t.Error("expected header to contain current stage")
	}
}
