package agent

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
)

// process wraps an os/exec.Cmd with goroutine-safe lifecycle management.
// It is the shared implementation used by all agent runners to launch CLI
// subprocesses, stream stdout line-by-line, capture stderr, and clean up
// the process group on cancellation.
type process struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	cancel context.CancelFunc
}

// start launches the command and returns channels for stdout lines and
// a completion signal. The caller receives each stdout line on the lines
// channel. When the process exits (or the context is cancelled) the done
// channel is closed and stderrOut contains captured stderr.
func (p *process) start(
	ctx context.Context,
	name string,
	args []string,
	dir string,
) (lines <-chan string, stderrOut *strings.Builder, done <-chan struct{}, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	childCtx, cancel := context.WithCancel(ctx)
	p.cancel = cancel

	cmd := exec.CommandContext(childCtx, name, args...)
	cmd.Dir = dir
	// Create a new process group so we can kill the entire tree.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Cancel via signal rather than Process.Kill so the pgid kill works.
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			// Kill the entire process group (negative PID).
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("start %s: %w", name, err)
	}

	p.cmd = cmd

	linesCh := make(chan string, 64)
	doneCh := make(chan struct{})
	var stderrBuf strings.Builder

	// Capture stderr in background.
	go func() {
		_, _ = io.Copy(&stderrBuf, stderr)
	}()

	// Stream stdout lines, then wait for exit.
	go func() {
		defer close(doneCh)
		defer close(linesCh)

		scanner := bufio.NewScanner(stdout)
		// Allow lines up to 1 MB (agent JSON can be large).
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			select {
			case linesCh <- scanner.Text():
			case <-childCtx.Done():
				return
			}
		}

		// Wait for process to finish.
		_ = cmd.Wait()
	}()

	return linesCh, &stderrBuf, doneCh, nil
}

// stop kills the process group if the process is still running.
func (p *process) stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.cancel != nil {
		p.cancel()
	}
	if p.cmd != nil && p.cmd.Process != nil {
		// Best-effort kill of the process group.
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
	}
	return nil
}
