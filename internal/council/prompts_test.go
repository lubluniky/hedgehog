package council

import (
	"strings"
	"testing"
)

func TestStage1Prompt(t *testing.T) {
	p := Stage1Prompt("tabs vs spaces")

	if !strings.Contains(p, "tabs vs spaces") {
		t.Error("prompt should contain the topic")
	}
	if !strings.Contains(p, "Do NOT use any tools") {
		t.Error("prompt should contain the no-tools notice")
	}
	if !strings.Contains(p, "300-500 words") {
		t.Error("prompt should mention word count guidance")
	}
}

func TestStage2ReviewPrompt(t *testing.T) {
	responses := []Response{
		{Agent: "claude", Content: "I think tabs are better."},
		{Agent: "gemini", Content: "Spaces are clearly superior."},
	}

	p := Stage2ReviewPrompt("tabs vs spaces", responses)

	// Should anonymize agents.
	if !strings.Contains(p, "Respondent A") {
		t.Error("should contain Respondent A")
	}
	if !strings.Contains(p, "Respondent B") {
		t.Error("should contain Respondent B")
	}

	// Should NOT contain agent names (anonymized).
	if strings.Contains(p, "--- claude ---") {
		t.Error("should not reveal agent names in review prompt")
	}

	// Should include response content.
	if !strings.Contains(p, "tabs are better") {
		t.Error("should include response content")
	}
	if !strings.Contains(p, "Spaces are clearly superior") {
		t.Error("should include all response content")
	}

	if !strings.Contains(p, "Do NOT use any tools") {
		t.Error("should contain no-tools notice")
	}
}

func TestStage3SynthesisPrompt(t *testing.T) {
	responses := []Response{
		{Agent: "claude", Content: "Tabs for accessibility."},
		{Agent: "gemini", Content: "Spaces for consistency."},
	}
	reviews := []Response{
		{Agent: "claude", Content: "Both have merit."},
	}

	p := Stage3SynthesisPrompt("tabs vs spaces", responses, reviews)

	if !strings.Contains(p, "CHAIRMAN") {
		t.Error("should mention chairman role")
	}
	if !strings.Contains(p, "claude") {
		t.Error("should include agent names in synthesis prompt")
	}
	if !strings.Contains(p, "Tabs for accessibility") {
		t.Error("should include response content")
	}
	if !strings.Contains(p, "Both have merit") {
		t.Error("should include review content")
	}
}

func TestDebateRoundNPrompt(t *testing.T) {
	others := []Response{
		{Agent: "gemini", Content: "I disagree, spaces are better."},
	}

	p := DebateRoundNPrompt("tabs vs spaces", 2, others, "Tabs are best.")

	if !strings.Contains(p, "round 2") {
		t.Error("should mention round number")
	}
	if !strings.Contains(p, "Tabs are best") {
		t.Error("should include own previous response")
	}
	if !strings.Contains(p, "I disagree") {
		t.Error("should include others' responses")
	}
}

func TestDebateConverged(t *testing.T) {
	tests := []struct {
		name      string
		responses []Response
		want      bool
	}{
		{
			name: "all agree",
			responses: []Response{
				{Content: "I agree with the points above."},
				{Content: "I concur with these arguments."},
				{Content: "I agree completely."},
			},
			want: true,
		},
		{
			name: "no agreement keywords",
			responses: []Response{
				{Content: "Tabs are clearly better."},
				{Content: "No, spaces are the way to go."},
				{Content: "Both have tradeoffs."},
			},
			want: false,
		},
		{
			name: "minority agrees - not converged",
			responses: []Response{
				{Content: "I agree with agent B."},
				{Content: "I still disagree strongly."},
				{Content: "My position is unchanged."},
				{Content: "There is no consensus here."},
			},
			want: false,
		},
		{
			name: "majority agrees - converged",
			responses: []Response{
				{Content: "I agree with the consensus."},
				{Content: "I concur, good points."},
				{Content: "I still disagree."},
			},
			want: true,
		},
		{
			name: "consensus keyword",
			responses: []Response{
				{Content: "We have reached consensus on this."},
				{Content: "The consensus is clear."},
				{Content: "Nope."},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DebateConverged(tt.responses)
			if got != tt.want {
				t.Errorf("DebateConverged() = %v, want %v", got, tt.want)
			}
		})
	}
}
