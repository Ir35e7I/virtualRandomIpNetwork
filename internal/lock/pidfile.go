// Package lock provides process locking via PID files.
package lock

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// PIDFile represents a PID lock file.
type PIDFile struct {
	path string
	file *os.File
}

// NewPIDFile creates or acquires a PID lock file.
// Returns an error if another instance is already running.
func NewPIDFile(path string) (*PIDFile, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("creating PID directory: %w", err)
	}

	// Check if PID file already exists
	if data, err := os.ReadFile(path); err == nil {
		pidStr := strings.TrimSpace(string(data))
		if pid, err := strconv.Atoi(pidStr); err == nil {
			// Check if process is still running
			proc, err := os.FindProcess(pid)
			if err == nil && proc != nil {
				// On Unix, FindProcess always succeeds, so we try to signal the process
				if err := proc.Signal(os.Signal(nil)); err == nil {
					return nil, fmt.Errorf("VRIN is already running (PID: %d)", pid)
				}
			}
		}
		// Stale PID file, remove it
		os.Remove(path)
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return nil, fmt.Errorf("creating PID file: %w", err)
	}

	if _, err := fmt.Fprintf(file, "%d\n", os.Getpid()); err != nil {
		file.Close()
		os.Remove(path)
		return nil, fmt.Errorf("writing PID file: %w", err)
	}

	return &PIDFile{path: path, file: file}, nil
}

// Close releases the PID lock file.
func (pf *PIDFile) Close() error {
	if pf.file != nil {
		pf.file.Close()
		os.Remove(pf.path)
		pf.file = nil
	}
	return nil
}
