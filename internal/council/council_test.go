package council

import (
	"context"
	"strings"
	"testing"
	"time"
)

func newTestCouncil(cfg Config, mocks map[string]*mockAgent) *Council {
	c := New(cfg, nil)
	c.agentFactory = mockFactory(mocks)
	return c
}

func collectEvents(ch <-chan CouncilEvent) []CouncilEvent {
	var out []CouncilEvent
	for ev := range ch {
		out = append(out, ev)
	}
	return out
}

func TestCouncilMode_FullPipeline(t *testing.T) {
	mocks := map[string]*mockAgent{
		"alice": newMockAgent("alice", "Alice thinks tabs are better for accessibility."),
		"bob":   newMockAgent("bob", "Bob prefers spaces for consistency."),
	}

	cfg := Config{
		Topic:    "tabs vs spaces",
		Mode:     ModeCouncil,
		Agents:   []string{"alice", "bob"},
		Chairman: "alice",
		WorkDir:  "/tmp",
		Level:    "safe",
	}

	c := newTestCouncil(cfg, mocks)

	var events []CouncilEvent
	done := make(chan struct{})
	go func() {
		defer close(done)
		events = collectEvents(c.Events())
	}()

	transcript, err := c.Run(context.Background())
	<-done

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have 3 stages.
	if len(transcript.Stages) != 3 {
		t.Fatalf("expected 3 stages, got %d", len(transcript.Stages))
	}

	// Stage 1: both agents responded.
	s1 := transcript.Stages[0]
	if len(s1.Responses) != 2 {
		t.Errorf("stage 1: expected 2 responses, got %d", len(s1.Responses))
	}
	for _, r := range s1.Responses {
		if !r.OK() {
			t.Errorf("stage 1: agent %s failed: %s", r.Agent, r.Error)
		}
		if r.Content == "" {
			t.Errorf("stage 1: agent %s has empty content", r.Agent)
		}
	}

	// Stage 2: peer review.
	s2 := transcript.Stages[1]
	if len(s2.Responses) != 2 {
		t.Errorf("stage 2: expected 2 responses, got %d", len(s2.Responses))
	}

	// Stage 3: chairman synthesis.
	s3 := transcript.Stages[2]
	if len(s3.Responses) != 1 {
		t.Errorf("stage 3: expected 1 response (chairman), got %d", len(s3.Responses))
	}
	if !s3.Responses[0].OK() {
		t.Errorf("stage 3: chairman failed: %s", s3.Responses[0].Error)
	}

	// Verify timing.
	if transcript.EndedAt.Before(transcript.StartedAt) {
		t.Error("EndedAt should be after StartedAt")
	}

	// Verify events include expected kinds.
	kindCounts := map[EventKind]int{}
	for _, ev := range events {
		kindCounts[ev.Kind]++
	}
	if kindCounts[StageStart] != 3 {
		t.Errorf("expected 3 StageStart events, got %d", kindCounts[StageStart])
	}
	if kindCounts[StageDone] != 3 {
		t.Errorf("expected 3 StageDone events, got %d", kindCounts[StageDone])
	}
	if kindCounts[CouncilDone] != 1 {
		t.Errorf("expected 1 CouncilDone event, got %d", kindCounts[CouncilDone])
	}
}

func TestCouncilMode_AgentFailure(t *testing.T) {
	failing := newMockAgent("alice", "")
	failing.failWith = "connection refused"

	mocks := map[string]*mockAgent{
		"alice": failing,
		"bob":   newMockAgent("bob", "Bob has a valid answer."),
	}

	cfg := Config{
		Topic:    "test question",
		Mode:     ModeCouncil,
		Agents:   []string{"alice", "bob"},
		Chairman: "bob",
		WorkDir:  "/tmp",
		Level:    "safe",
	}

	c := newTestCouncil(cfg, mocks)
	go func() { collectEvents(c.Events()) }()

	transcript, err := c.Run(context.Background())
	if err != nil {
		t.Fatalf("council should continue with remaining agents, got error: %v", err)
	}

	// Stage 1: alice failed, bob succeeded.
	s1 := transcript.Stages[0]
	valid := filterValid(s1.Responses)
	if len(valid) != 1 {
		t.Errorf("expected 1 valid response in stage 1, got %d", len(valid))
	}
	if valid[0].Agent != "bob" {
		t.Errorf("expected bob's response to survive, got %s", valid[0].Agent)
	}

	// Stage 2: only bob reviews (alice was excluded).
	s2 := transcript.Stages[1]
	if len(s2.Responses) != 1 {
		t.Errorf("expected 1 reviewer in stage 2, got %d", len(s2.Responses))
	}
}

func TestCouncilMode_AllAgentsFail(t *testing.T) {
	a := newMockAgent("alice", "")
	a.failWith = "timeout"
	b := newMockAgent("bob", "")
	b.failWith = "crash"

	mocks := map[string]*mockAgent{
		"alice": a,
		"bob":   b,
	}

	cfg := Config{
		Topic:    "doomed question",
		Mode:     ModeCouncil,
		Agents:   []string{"alice", "bob"},
		Chairman: "alice",
		WorkDir:  "/tmp",
		Level:    "safe",
	}

	c := newTestCouncil(cfg, mocks)
	go func() { collectEvents(c.Events()) }()

	_, err := c.Run(context.Background())
	if err == nil {
		t.Fatal("expected error when all agents fail")
	}
	if !strings.Contains(err.Error(), "all agents failed") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestDebateMode_FullPipeline(t *testing.T) {
	mocks := map[string]*mockAgent{
		"alice": newMockAgent("alice", "Alice's position on the topic."),
		"bob":   newMockAgent("bob", "Bob's position on the topic."),
	}

	cfg := Config{
		Topic:     "best language",
		Mode:      ModeDebate,
		Agents:    []string{"alice", "bob"},
		MaxRounds: 2,
		WorkDir:   "/tmp",
		Level:     "safe",
	}

	c := newTestCouncil(cfg, mocks)

	done := make(chan struct{})
	go func() {
		defer close(done)
		collectEvents(c.Events())
	}()

	transcript, err := c.Run(context.Background())
	<-done

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Round 0 + 2 debate rounds = 3 stages.
	if len(transcript.Stages) != 3 {
		t.Fatalf("expected 3 stages (round 0 + 2 debate rounds), got %d", len(transcript.Stages))
	}

	// Each stage should have 2 responses.
	for i, s := range transcript.Stages {
		if len(s.Responses) != 2 {
			t.Errorf("stage %d (%s): expected 2 responses, got %d", i, s.Name, len(s.Responses))
		}
	}

	// Verify stage names.
	if !strings.Contains(transcript.Stages[0].Name, "Round 0") {
		t.Errorf("first stage should be Round 0, got %q", transcript.Stages[0].Name)
	}
	if !strings.Contains(transcript.Stages[2].Name, "Round 2") {
		t.Errorf("last stage should be Round 2, got %q", transcript.Stages[2].Name)
	}
}

func TestDebateMode_EarlyConvergence(t *testing.T) {
	// Agents express agreement after round 0, so no further rounds happen.
	mocks := map[string]*mockAgent{
		"alice": newMockAgent("alice", "I agree with the consensus, this is the best approach."),
		"bob":   newMockAgent("bob", "I concur with everything said."),
	}

	cfg := Config{
		Topic:     "easy question",
		Mode:      ModeDebate,
		Agents:    []string{"alice", "bob"},
		MaxRounds: 5,
		WorkDir:   "/tmp",
		Level:     "safe",
	}

	c := newTestCouncil(cfg, mocks)
	go func() { collectEvents(c.Events()) }()

	transcript, err := c.Run(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should stop after round 0 since responses converge.
	if len(transcript.Stages) != 1 {
		t.Errorf("expected 1 stage (early convergence), got %d", len(transcript.Stages))
	}
}

func TestCouncilMode_ChairmanStreaming(t *testing.T) {
	mocks := map[string]*mockAgent{
		"alice": newMockAgent("alice", "Short answer from Alice."),
		"bob":   newMockAgent("bob", "Short answer from Bob."),
	}

	cfg := Config{
		Topic:    "streaming test",
		Mode:     ModeCouncil,
		Agents:   []string{"alice", "bob"},
		Chairman: "alice",
		WorkDir:  "/tmp",
		Level:    "safe",
	}

	c := newTestCouncil(cfg, mocks)

	var textEvents []CouncilEvent
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range c.Events() {
			if ev.Kind == AgentText {
				textEvents = append(textEvents, ev)
			}
		}
	}()

	transcript, err := c.Run(context.Background())
	<-done

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = transcript

	// All stages should produce AgentText events (streaming is enabled everywhere).
	if len(textEvents) == 0 {
		t.Error("expected AgentText events from streaming")
	}
	// Chairman synthesis events should be present.
	hasSynthesis := false
	for _, ev := range textEvents {
		if ev.Stage == "Stage 3: Chairman Synthesis" {
			hasSynthesis = true
		}
	}
	if !hasSynthesis {
		t.Error("expected AgentText events from chairman synthesis stage")
	}
}

func TestCouncilMode_ContextCancellation(t *testing.T) {
	slow := newMockAgent("alice", "This should not complete.")
	slow.delay = 5 * time.Second

	mocks := map[string]*mockAgent{
		"alice": slow,
		"bob":   newMockAgent("bob", "Bob is fast."),
	}

	cfg := Config{
		Topic:    "cancel test",
		Mode:     ModeCouncil,
		Agents:   []string{"alice", "bob"},
		Chairman: "alice",
		WorkDir:  "/tmp",
		Level:    "safe",
	}

	c := newTestCouncil(cfg, mocks)
	go func() { collectEvents(c.Events()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, _ = c.Run(ctx)
	elapsed := time.Since(start)

	// Should complete quickly due to cancellation, not wait 5 seconds.
	if elapsed > 2*time.Second {
		t.Errorf("council should have been cancelled quickly, took %v", elapsed)
	}
}

func TestUnknownMode(t *testing.T) {
	cfg := Config{
		Topic:  "test",
		Mode:   Mode("invalid"),
		Agents: []string{"alice"},
	}
	c := newTestCouncil(cfg, map[string]*mockAgent{})
	go func() { collectEvents(c.Events()) }()

	_, err := c.Run(context.Background())
	if err == nil {
		t.Fatal("expected error for unknown mode")
	}
	if !strings.Contains(err.Error(), "unknown council mode") {
		t.Errorf("unexpected error: %v", err)
	}
}
