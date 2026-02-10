package daemon

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// SetupSignalHandler returns a context that is cancelled when the process
// receives SIGINT or SIGTERM.
func SetupSignalHandler() context.Context {
	ctx, cancel := context.WithCancel(context.Background())

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		cancel()
	}()

	return ctx
}

// WritePID writes the current process ID to path, creating parent
// directories as needed.
func WritePID(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating pid directory: %w", err)
	}
	pid := strconv.Itoa(os.Getpid())
	if err := os.WriteFile(path, []byte(pid), 0o644); err != nil {
		return fmt.Errorf("writing pid file: %w", err)
	}
	return nil
}

// RemovePID deletes the PID file at path. It is a no-op if the file does
// not exist.
func RemovePID(path string) {
	_ = os.Remove(path)
}

// CheckPID checks whether another daemon is already running by reading the
// PID file at path. It returns an error if a process with that PID exists.
func CheckPID(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No PID file — nothing running.
		}
		return fmt.Errorf("reading pid file: %w", err)
	}

	pidStr := strings.TrimSpace(string(data))
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		// Corrupt PID file — safe to overwrite.
		return nil
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		return nil
	}

	// Signal 0 checks whether the process exists without actually sending
	// a signal.
	if err := proc.Signal(syscall.Signal(0)); err != nil {
		// Process does not exist — stale PID file.
		return nil
	}

	return fmt.Errorf("hedgehog daemon already running (pid %d)", pid)
}
