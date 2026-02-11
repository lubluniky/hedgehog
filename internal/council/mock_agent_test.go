package council

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lubluniky/hedgehog/internal/agent"
)

// mockAgent implements agent.Agent for testing without real subprocesses.
type mockAgent struct {
	name     string
	response string
	delay    time.Duration
	failWith string
}

func newMockAgent(name, response string) *mockAgent {
	return &mockAgent{name: name, response: response}
}

func (m *mockAgent) Name() string        { return m.name }
func (m *mockAgent) IsAvailable() bool    { return true }
func (m *mockAgent) Stop() error          { return nil }

func (m *mockAgent) Run(ctx context.Context, opts agent.RunOpts) (<-chan agent.Event, error) {
	ch := make(chan agent.Event, 8)
	go func() {
		defer close(ch)

		if m.delay > 0 {
			select {
			case <-time.After(m.delay):
			case <-ctx.Done():
				return
			}
		}

		if m.failWith != "" {
			ch <- agent.Event{Type: agent.EventError, Content: m.failWith}
			ch <- agent.Event{Type: agent.EventDone}
			return
		}

		// Send response in chunks to simulate streaming.
		parts := strings.SplitAfter(m.response, ". ")
		for _, part := range parts {
			select {
			case ch <- agent.Event{Type: agent.EventText, Content: part}:
			case <-ctx.Done():
				return
			}
		}
		ch <- agent.Event{Type: agent.EventDone}
	}()
	return ch, nil
}

// mockFactory returns an AgentFactory backed by a map of mock agents.
func mockFactory(mocks map[string]*mockAgent) AgentFactory {
	return func(name string) (agent.Agent, error) {
		if m, ok := mocks[name]; ok {
			// Return a fresh copy so parallel calls each get their own instance.
			cp := *m
			return &cp, nil
		}
		return nil, fmt.Errorf("mock agent %q not configured", name)
	}
}
