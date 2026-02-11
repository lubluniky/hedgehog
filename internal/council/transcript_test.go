package council

import (
	"testing"
	"time"
)

func TestResponse_OK(t *testing.T) {
	ok := Response{Agent: "claude", Content: "hello"}
	if !ok.OK() {
		t.Error("response without error should be OK")
	}

	fail := Response{Agent: "claude", Error: "timeout"}
	if fail.OK() {
		t.Error("response with error should not be OK")
	}
}

func TestFilterValid(t *testing.T) {
	responses := []Response{
		{Agent: "alice", Content: "good"},
		{Agent: "bob", Error: "failed"},
		{Agent: "charlie", Content: "also good"},
	}

	valid := filterValid(responses)
	if len(valid) != 2 {
		t.Fatalf("expected 2 valid responses, got %d", len(valid))
	}
	if valid[0].Agent != "alice" {
		t.Errorf("first valid should be alice, got %s", valid[0].Agent)
	}
	if valid[1].Agent != "charlie" {
		t.Errorf("second valid should be charlie, got %s", valid[1].Agent)
	}
}

func TestValidAgentNames(t *testing.T) {
	responses := []Response{
		{Agent: "alice"},
		{Agent: "bob"},
	}
	names := validAgentNames(responses)
	if len(names) != 2 || names[0] != "alice" || names[1] != "bob" {
		t.Errorf("unexpected names: %v", names)
	}
}

func TestExcludeAgent(t *testing.T) {
	responses := []Response{
		{Agent: "alice", Content: "a"},
		{Agent: "bob", Content: "b"},
		{Agent: "charlie", Content: "c"},
	}

	excluded := excludeAgent(responses, "bob")
	if len(excluded) != 2 {
		t.Fatalf("expected 2 after exclusion, got %d", len(excluded))
	}
	for _, r := range excluded {
		if r.Agent == "bob" {
			t.Error("bob should have been excluded")
		}
	}
}

func TestFindResponse(t *testing.T) {
	responses := []Response{
		{Agent: "alice", Content: "alice's content"},
		{Agent: "bob", Content: "bob's content"},
	}

	if got := findResponse(responses, "alice"); got != "alice's content" {
		t.Errorf("expected alice's content, got %q", got)
	}
	if got := findResponse(responses, "nobody"); got != "" {
		t.Errorf("expected empty for missing agent, got %q", got)
	}
}

func TestTranscriptTiming(t *testing.T) {
	start := time.Now()
	tr := Transcript{
		StartedAt: start,
		EndedAt:   start.Add(5 * time.Second),
	}
	dur := tr.EndedAt.Sub(tr.StartedAt)
	if dur != 5*time.Second {
		t.Errorf("expected 5s duration, got %v", dur)
	}
}
