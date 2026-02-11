package agent

import (
	"fmt"
	"sync"
)

// Registry holds a map of agent name to Agent implementation.
// It is safe for concurrent use.
type Registry struct {
	mu     sync.RWMutex
	agents map[string]Agent
}

// NewRegistry creates a Registry pre-populated with all known agents.
func NewRegistry() *Registry {
	r := &Registry{agents: make(map[string]Agent)}
	r.Register(NewClaudeAgent())
	r.Register(NewCodexAgent())
	r.Register(NewGeminiAgent())
	return r
}

// Register adds an agent to the registry, keyed by its Name().
func (r *Registry) Register(a Agent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents[a.Name()] = a
}

// Get returns the agent with the given name, or an error if not found.
func (r *Registry) Get(name string) (Agent, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	a, ok := r.agents[name]
	if !ok {
		return nil, fmt.Errorf("unknown agent: %q", name)
	}
	return a, nil
}

// Available returns all registered agents whose binary is found in PATH.
func (r *Registry) Available() []Agent {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var out []Agent
	for _, a := range r.agents {
		if a.IsAvailable() {
			out = append(out, a)
		}
	}
	return out
}

// NewAgentByName creates a fresh Agent instance by name.
// Unlike Registry.Get(), this always returns a new instance safe for
// concurrent use (important for parallel council invocations).
func NewAgentByName(name string) (Agent, error) {
	switch name {
	case "claude":
		return NewClaudeAgent(), nil
	case "codex":
		return NewCodexAgent(), nil
	case "gemini":
		return NewGeminiAgent(), nil
	default:
		return nil, fmt.Errorf("unknown agent: %q", name)
	}
}

// All returns every registered agent regardless of availability.
func (r *Registry) All() []Agent {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Agent, 0, len(r.agents))
	for _, a := range r.agents {
		out = append(out, a)
	}
	return out
}
