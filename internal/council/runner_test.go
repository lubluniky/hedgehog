package council

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRunAgent_Success(t *testing.T) {
	ag := newMockAgent("alice", "Hello, this is Alice. I have thoughts.")

	var chunks []string
	resp := RunAgent(context.Background(), ag, "test prompt", "/tmp", "safe", func(name, text string) {
		chunks = append(chunks, text)
	})

	if !resp.OK() {
		t.Fatalf("expected success, got error: %s", resp.Error)
	}
	if resp.Agent != "alice" {
		t.Errorf("expected agent alice, got %s", resp.Agent)
	}
	if !strings.Contains(resp.Content, "Hello") {
		t.Errorf("response should contain text, got: %q", resp.Content)
	}
	if len(chunks) == 0 {
		t.Error("onText callback should have been called")
	}
	if resp.Duration == 0 {
		t.Error("duration should be non-zero")
	}
}

func TestRunAgent_Failure(t *testing.T) {
	ag := newMockAgent("bob", "")
	ag.failWith = "connection refused"

	resp := RunAgent(context.Background(), ag, "test", "/tmp", "safe", nil)

	if resp.OK() {
		t.Fatal("expected failure")
	}
	if resp.Error != "connection refused" {
		t.Errorf("unexpected error: %s", resp.Error)
	}
}

func TestRunAgent_ContextCancellation(t *testing.T) {
	ag := newMockAgent("slow", "This should be interrupted.")
	ag.delay = 5 * time.Second

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	resp := RunAgent(ctx, ag, "test", "/tmp", "safe", nil)
	elapsed := time.Since(start)

	// Should return quickly, not wait 5 seconds.
	if elapsed > 2*time.Second {
		t.Errorf("should have been cancelled quickly, took %v", elapsed)
	}
	// Content may be empty since agent was interrupted.
	_ = resp
}

func TestRunAgent_NilOnText(t *testing.T) {
	ag := newMockAgent("alice", "No callback.")

	// Should not panic with nil onText.
	resp := RunAgent(context.Background(), ag, "test", "/tmp", "safe", nil)
	if !resp.OK() {
		t.Fatalf("expected success, got error: %s", resp.Error)
	}
}
