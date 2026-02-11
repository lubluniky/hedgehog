package job

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lubluniky/hedgehog/internal/agent"
	"github.com/google/uuid"
)

// AgentProvider looks up an agent by name.
type AgentProvider interface {
	Get(name string) (agent.Agent, bool)
}

// Manager coordinates job submission, execution, and lifecycle.
type Manager struct {
	store    *Store
	agents   AgentProvider
	mu       sync.RWMutex
	buffers  map[string]*bytes.Buffer // live output per running job
	cancels  map[string]context.CancelFunc
}

// NewManager creates a Manager backed by the given store and agent provider.
func NewManager(store *Store, agents AgentProvider) *Manager {
	return &Manager{
		store:   store,
		agents:  agents,
		buffers: make(map[string]*bytes.Buffer),
		cancels: make(map[string]context.CancelFunc),
	}
}

// Submit creates a new job and starts the agent in a background goroutine.
func (m *Manager) Submit(prompt, agentName string, level agent.SecurityLevel, workDir string) (*Job, error) {
	ag, ok := m.agents.Get(agentName)
	if !ok {
		return nil, fmt.Errorf("unknown agent %q", agentName)
	}
	if !ag.IsAvailable() {
		return nil, fmt.Errorf("agent %q is not available (binary not found in PATH)", agentName)
	}

	now := time.Now()
	j := &Job{
		ID:        uuid.NewString(),
		Agent:     agentName,
		Prompt:    prompt,
		Status:    StatusPending,
		Level:     level,
		WorkDir:   workDir,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := m.store.Create(j); err != nil {
		return nil, fmt.Errorf("persisting job: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	m.mu.Lock()
	m.buffers[j.ID] = &bytes.Buffer{}
	m.cancels[j.ID] = cancel
	m.mu.Unlock()

	go m.run(ctx, j, ag)

	return j, nil
}

// run executes the agent and collects output.
func (m *Manager) run(ctx context.Context, j *Job, ag agent.Agent) {
	// Mark running.
	j.Status = StatusRunning
	j.UpdatedAt = time.Now()
	_ = m.store.Update(j)

	events, err := ag.Run(ctx, agent.RunOpts{
		Prompt:    j.Prompt,
		WorkDir:   j.WorkDir,
		Level:     j.Level,
		SessionID: j.SessionID,
	})
	if err != nil {
		j.Status = StatusFailed
		j.Error = err.Error()
		j.UpdatedAt = time.Now()
		_ = m.store.Update(j)
		m.cleanup(j.ID)
		return
	}

	for ev := range events {
		switch ev.Type {
		case agent.EventText, agent.EventToolUse:
			m.mu.RLock()
			buf := m.buffers[j.ID]
			m.mu.RUnlock()
			if buf != nil {
				buf.WriteString(ev.Content)
			}
		case agent.EventError:
			j.Error = ev.Content
		}
	}

	// Determine final status.
	m.mu.RLock()
	buf := m.buffers[j.ID]
	m.mu.RUnlock()

	if buf != nil {
		j.Output = buf.String()
	}

	if ctx.Err() != nil {
		j.Status = StatusCancelled
	} else if j.Error != "" {
		j.Status = StatusFailed
	} else {
		j.Status = StatusCompleted
	}

	j.UpdatedAt = time.Now()
	_ = m.store.Update(j)
	m.cleanup(j.ID)
}

// Cancel stops a running job.
func (m *Manager) Cancel(jobID string) error {
	m.mu.RLock()
	cancel, ok := m.cancels[jobID]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("job %s is not running", jobID)
	}
	cancel()
	return nil
}

// GetOutput returns the current live output buffer for a running job,
// or the persisted output for a completed job.
func (m *Manager) GetOutput(jobID string) (string, error) {
	// Check live buffer first.
	m.mu.RLock()
	buf, ok := m.buffers[jobID]
	m.mu.RUnlock()
	if ok {
		return buf.String(), nil
	}

	// Fall back to persisted output.
	j, err := m.store.Get(jobID)
	if err != nil {
		return "", err
	}
	return j.Output, nil
}

// Get retrieves a job by ID from the store.
func (m *Manager) Get(jobID string) (*Job, error) {
	return m.store.Get(jobID)
}

// List returns recent jobs from the store.
func (m *Manager) List(limit int) ([]*Job, error) {
	return m.store.List(limit)
}

// Cleanup removes old jobs from the store.
func (m *Manager) Cleanup(olderThan time.Duration) (int64, error) {
	return m.store.Cleanup(olderThan)
}

// Close shuts down the manager and its store.
func (m *Manager) Close() error {
	// Cancel all running jobs.
	m.mu.Lock()
	for _, cancel := range m.cancels {
		cancel()
	}
	m.mu.Unlock()
	return m.store.Close()
}

// cleanup removes the output buffer and cancel func for a finished job.
func (m *Manager) cleanup(jobID string) {
	m.mu.Lock()
	delete(m.buffers, jobID)
	delete(m.cancels, jobID)
	m.mu.Unlock()
}
