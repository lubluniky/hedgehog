package council

import (
	"fmt"
	"strings"
)

const noToolsNotice = "IMPORTANT: Do NOT use any tools or make any file changes. This is a discussion — respond with text only."

// Stage1Prompt returns the prompt for independent analysis in council mode.
func Stage1Prompt(topic string) string {
	return fmt.Sprintf(`%s

You are participating in a panel discussion. Provide your independent analysis of the following topic.

Topic: %s

Guidelines:
- Give a structured, thoughtful response (300-500 words)
- State your position clearly
- Support with reasoning and examples
- Be direct and opinionated — avoid hedging`, noToolsNotice, topic)
}

// Stage2ReviewPrompt returns the prompt for peer review. Responses are
// anonymized as "Respondent A", "Respondent B", etc.
func Stage2ReviewPrompt(topic string, responses []Response) string {
	var sb strings.Builder
	sb.WriteString(noToolsNotice)
	sb.WriteString("\n\nYou are a peer reviewer in a panel discussion.\n\n")
	sb.WriteString(fmt.Sprintf("Topic: %s\n\n", topic))
	sb.WriteString("The following responses were submitted by other panelists:\n\n")

	for i, r := range responses {
		label := string(rune('A' + i))
		sb.WriteString(fmt.Sprintf("--- Respondent %s ---\n%s\n\n", label, r.Content))
	}

	sb.WriteString(`Please provide your review:
1. Rank the responses from strongest to weakest, with brief justification
2. Identify the strongest arguments across all responses
3. Point out any errors, gaps, or weak reasoning
4. Note areas of agreement and disagreement
5. Suggest what the final synthesis should emphasize

Keep your review concise and focused (200-400 words).`)

	return sb.String()
}

// Stage3SynthesisPrompt returns the prompt for the chairman's final synthesis.
func Stage3SynthesisPrompt(topic string, responses []Response, reviews []Response) string {
	var sb strings.Builder
	sb.WriteString(noToolsNotice)
	sb.WriteString("\n\nYou are the CHAIRMAN of a panel discussion. Your role is to synthesize a final, authoritative answer.\n\n")
	sb.WriteString(fmt.Sprintf("Topic: %s\n\n", topic))

	sb.WriteString("=== PANELIST RESPONSES ===\n\n")
	for _, r := range responses {
		sb.WriteString(fmt.Sprintf("--- %s ---\n%s\n\n", r.Agent, r.Content))
	}

	sb.WriteString("=== PEER REVIEWS ===\n\n")
	for _, r := range reviews {
		sb.WriteString(fmt.Sprintf("--- Review by %s ---\n%s\n\n", r.Agent, r.Content))
	}

	sb.WriteString(`As chairman, produce the definitive answer:
1. Synthesize the strongest points from all panelists
2. Resolve any disagreements with clear reasoning
3. Correct any errors identified in reviews
4. Deliver a clear, well-structured final answer
5. Note any remaining open questions or caveats

Be thorough but concise.`)

	return sb.String()
}

// DebateRound0Prompt returns the prompt for the initial debate round.
func DebateRound0Prompt(topic string) string {
	return Stage1Prompt(topic)
}

// DebateRoundNPrompt returns the prompt for subsequent debate rounds where
// agents reconsider their positions after seeing others' responses.
func DebateRoundNPrompt(topic string, round int, others []Response, ownPrev string) string {
	var sb strings.Builder
	sb.WriteString(noToolsNotice)
	sb.WriteString(fmt.Sprintf("\n\nDebate round %d. Topic: %s\n\n", round, topic))

	sb.WriteString("Your previous response:\n")
	sb.WriteString(ownPrev)
	sb.WriteString("\n\nOther participants' latest responses:\n\n")

	for _, r := range others {
		sb.WriteString(fmt.Sprintf("--- %s ---\n%s\n\n", r.Agent, r.Content))
	}

	sb.WriteString(`Reconsider your position in light of the other responses:
- Clearly state what you agree with and what you still disagree on
- Update your position if convinced by better arguments
- If you maintain your position, explain why the counterarguments are insufficient
- Be concise (200-400 words)`)

	return sb.String()
}

// DebateConverged checks whether debate responses indicate convergence
// by looking for agreement keywords.
func DebateConverged(responses []Response) bool {
	keywords := []string{"i agree", "i concur", "consensus", "we agree", "fully agree", "in agreement"}
	agreeing := 0
	for _, r := range responses {
		lower := strings.ToLower(r.Content)
		for _, kw := range keywords {
			if strings.Contains(lower, kw) {
				agreeing++
				break
			}
		}
	}
	// Converged when majority of agents express agreement.
	return agreeing > len(responses)/2
}
