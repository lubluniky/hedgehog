package council

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lubluniky/hedgehog/internal/agent"
)

// EventKind classifies council lifecycle events.
type EventKind int

const (
	StageStart  EventKind = iota // a new stage is beginning
	AgentStart                   // an agent started working
	AgentText                    // streaming text from an agent
	AgentDone                    // an agent finished
	StageDone                    // a stage completed
	CouncilDone                  // the entire council finished
)

// CouncilEvent carries live progress information to the renderer.
type CouncilEvent struct {
	Kind     EventKind
	Stage    string
	Agent    string
	Text     string    // for AgentText
	Response *Response // for AgentDone
	Error    error     // for CouncilDone on failure
}

// AgentFactory creates a fresh Agent instance by name.
type AgentFactory func(name string) (agent.Agent, error)

// Council orchestrates a multi-agent discussion.
type Council struct {
	cfg          Config
	registry     *agent.Registry
	agentFactory AgentFactory
	events       chan CouncilEvent
}

// New creates a Council ready to run.
func New(cfg Config, registry *agent.Registry) *Council {
	return &Council{
		cfg:          cfg,
		registry:     registry,
		agentFactory: agent.NewAgentByName,
		events:       make(chan CouncilEvent, 128),
	}
}

// Events returns the channel of live council events. Read from this channel
// in a separate goroutine while Run() executes.
func (c *Council) Events() <-chan CouncilEvent {
	return c.events
}

// Run executes the council discussion and returns the full transcript.
func (c *Council) Run(ctx context.Context) (*Transcript, error) {
	defer close(c.events)

	switch c.cfg.Mode {
	case ModeCouncil:
		return c.runCouncil(ctx)
	case ModeDebate:
		return c.runDebate(ctx)
	default:
		return nil, fmt.Errorf("unknown council mode: %q", c.cfg.Mode)
	}
}

// runCouncil implements the 3-stage Karpathy-style council pipeline.
func (c *Council) runCouncil(ctx context.Context) (*Transcript, error) {
	t := &Transcript{Config: c.cfg, StartedAt: time.Now()}

	// Stage 1: Independent responses (parallel).
	c.events <- CouncilEvent{Kind: StageStart, Stage: "Stage 1: Independent Analysis"}
	s1 := c.runParallel(ctx, "Stage 1: Independent Analysis", c.cfg.Agents, func(name string) string {
		return Stage1Prompt(c.cfg.Topic)
	})
	t.Stages = append(t.Stages, s1)
	c.events <- CouncilEvent{Kind: StageDone, Stage: s1.Name}

	valid := filterValid(s1.Responses)
	if len(valid) == 0 {
		t.EndedAt = time.Now()
		err := fmt.Errorf("all agents failed in stage 1")
		c.events <- CouncilEvent{Kind: CouncilDone, Error: err}
		return t, err
	}

	// Stage 2: Peer review (parallel). Each agent reviews the *other* agents' responses.
	c.events <- CouncilEvent{Kind: StageStart, Stage: "Stage 2: Peer Review"}
	reviewAgents := validAgentNames(valid)
	s2 := c.runParallel(ctx, "Stage 2: Peer Review", reviewAgents, func(name string) string {
		others := excludeAgent(valid, name)
		return Stage2ReviewPrompt(c.cfg.Topic, others)
	})
	t.Stages = append(t.Stages, s2)
	c.events <- CouncilEvent{Kind: StageDone, Stage: s2.Name}

	// Stage 3: Chairman synthesis (sequential, streamed).
	c.events <- CouncilEvent{Kind: StageStart, Stage: "Stage 3: Chairman Synthesis"}
	c.events <- CouncilEvent{Kind: AgentStart, Stage: "Stage 3: Chairman Synthesis", Agent: c.cfg.Chairman}

	chairAg, err := c.agentFactory(c.cfg.Chairman)
	if err != nil {
		t.EndedAt = time.Now()
		c.events <- CouncilEvent{Kind: CouncilDone, Error: err}
		return t, fmt.Errorf("creating chairman agent: %w", err)
	}

	prompt := Stage3SynthesisPrompt(c.cfg.Topic, valid, filterValid(s2.Responses))
	resp := RunAgent(ctx, chairAg, prompt, c.cfg.WorkDir, c.cfg.Level, func(agentName, text string) {
		c.events <- CouncilEvent{Kind: AgentText, Stage: "Stage 3: Chairman Synthesis", Agent: agentName, Text: text}
	})
	resp.Stage = "synthesis"
	c.events <- CouncilEvent{Kind: AgentDone, Stage: "Stage 3: Chairman Synthesis", Agent: resp.Agent, Response: &resp}

	s3 := Stage{Name: "Stage 3: Chairman Synthesis", Responses: []Response{resp}}
	t.Stages = append(t.Stages, s3)
	c.events <- CouncilEvent{Kind: StageDone, Stage: s3.Name}

	if !resp.OK() {
		t.EndedAt = time.Now()
		err := fmt.Errorf("chairman %s failed: %s", c.cfg.Chairman, resp.Error)
		c.events <- CouncilEvent{Kind: CouncilDone, Error: err}
		return t, err
	}

	t.EndedAt = time.Now()
	c.events <- CouncilEvent{Kind: CouncilDone}
	return t, nil
}

// runDebate implements the Du et al. iterative debate protocol.
func (c *Council) runDebate(ctx context.Context) (*Transcript, error) {
	t := &Transcript{Config: c.cfg, StartedAt: time.Now()}

	// Round 0: Independent responses.
	stageName := "Round 0: Initial Positions"
	c.events <- CouncilEvent{Kind: StageStart, Stage: stageName}
	s := c.runParallel(ctx, stageName, c.cfg.Agents, func(name string) string {
		return DebateRound0Prompt(c.cfg.Topic)
	})
	t.Stages = append(t.Stages, s)
	c.events <- CouncilEvent{Kind: StageDone, Stage: stageName}

	lastResponses := filterValid(s.Responses)
	if len(lastResponses) == 0 {
		t.EndedAt = time.Now()
		err := fmt.Errorf("all agents failed in round 0")
		c.events <- CouncilEvent{Kind: CouncilDone, Error: err}
		return t, err
	}

	// Rounds 1..N.
	for round := 1; round <= c.cfg.MaxRounds; round++ {
		if DebateConverged(lastResponses) {
			break
		}

		stageName = fmt.Sprintf("Round %d: Debate", round)
		c.events <- CouncilEvent{Kind: StageStart, Stage: stageName}

		agents := validAgentNames(lastResponses)
		prev := lastResponses // capture for closure
		s = c.runParallel(ctx, stageName, agents, func(name string) string {
			own := findResponse(prev, name)
			others := excludeAgent(prev, name)
			return DebateRoundNPrompt(c.cfg.Topic, round, others, own)
		})
		t.Stages = append(t.Stages, s)
		c.events <- CouncilEvent{Kind: StageDone, Stage: stageName}

		lastResponses = filterValid(s.Responses)
		if len(lastResponses) == 0 {
			break
		}
	}

	t.EndedAt = time.Now()
	c.events <- CouncilEvent{Kind: CouncilDone}
	return t, nil
}

// runParallel runs agents concurrently using fresh instances. promptFn is
// called per agent to produce the prompt (allowing per-agent customization).
func (c *Council) runParallel(ctx context.Context, stageName string, agents []string, promptFn func(name string) string) Stage {
	responses := make([]Response, len(agents))
	var wg sync.WaitGroup

	for i, name := range agents {
		wg.Add(1)
		go func(idx int, agentName string) {
			defer wg.Done()

			c.events <- CouncilEvent{Kind: AgentStart, Stage: stageName, Agent: agentName}

			ag, err := c.agentFactory(agentName)
			if err != nil {
				responses[idx] = Response{Agent: agentName, Error: err.Error()}
				c.events <- CouncilEvent{Kind: AgentDone, Stage: stageName, Agent: agentName, Response: &responses[idx]}
				return
			}

			prompt := promptFn(agentName)
			resp := RunAgent(ctx, ag, prompt, c.cfg.WorkDir, c.cfg.Level, func(name, text string) {
				c.events <- CouncilEvent{Kind: AgentText, Stage: stageName, Agent: name, Text: text}
			})
			resp.Agent = agentName
			responses[idx] = resp
			c.events <- CouncilEvent{Kind: AgentDone, Stage: stageName, Agent: agentName, Response: &responses[idx]}
		}(i, name)
	}

	wg.Wait()
	return Stage{Name: stageName, Responses: responses}
}

// filterValid returns only responses that completed without error.
func filterValid(responses []Response) []Response {
	var out []Response
	for _, r := range responses {
		if r.OK() {
			out = append(out, r)
		}
	}
	return out
}

// validAgentNames extracts agent names from valid responses.
func validAgentNames(responses []Response) []string {
	names := make([]string, len(responses))
	for i, r := range responses {
		names[i] = r.Agent
	}
	return names
}

// excludeAgent returns all responses except those from the named agent.
func excludeAgent(responses []Response, name string) []Response {
	var out []Response
	for _, r := range responses {
		if r.Agent != name {
			out = append(out, r)
		}
	}
	return out
}

// findResponse returns the content from the named agent, or empty string.
func findResponse(responses []Response, name string) string {
	for _, r := range responses {
		if r.Agent == name {
			return r.Content
		}
	}
	return ""
}
