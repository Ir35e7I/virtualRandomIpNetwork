// Package history tracks IP rotation history using JSON file storage.
package history

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// RotationEvent represents a single IP rotation event.
type RotationEvent struct {
	Timestamp string `json:"timestamp"`
	OldIP     string `json:"old_ip"`
	NewIP     string `json:"new_ip"`
	Server    string `json:"server"`
	Success   bool   `json:"success"`
	Duration  string `json:"duration,omitempty"`
}

// Stats provides aggregated rotation statistics.
type Stats struct {
	TotalRotations   int            `json:"total_rotations"`
	Successful       int            `json:"successful"`
	Failed           int            `json:"failed"`
	CurrentIP        string         `json:"current_ip"`
	CurrentServer    string         `json:"current_server"`
	FirstRotation    string         `json:"first_rotation,omitempty"`
	LastRotation     string         `json:"last_rotation,omitempty"`
	MostUsedServer   string         `json:"most_used_server,omitempty"`
	ServerCounts     map[string]int `json:"server_counts,omitempty"`
	AverageDuration  string         `json:"average_duration,omitempty"`
	RotationsByHour  map[int]int    `json:"rotations_by_hour,omitempty"`
}

// Store manages rotation history.
type Store struct {
	mu       sync.Mutex
	filePath string
	events   []RotationEvent
	maxSize  int
}

// New creates a new history store. If dir is empty, defaults to ~/.vrin.
// maxEvents is the maximum number of events to keep (0 = unlimited).
func New(dir string, maxEvents int) *Store {
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".vrin")
	}
	return &Store{
		filePath: filepath.Join(dir, "history.json"),
		events:   nil,
		maxSize:  maxEvents,
	}
}

// Record adds a rotation event to the history and persists to disk.
func (s *Store) Record(event RotationEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Append event
	s.events = append(s.events, event)

	// Trim to max size
	if s.maxSize > 0 && len(s.events) > s.maxSize {
		s.events = s.events[len(s.events)-s.maxSize:]
	}

	return s.save()
}

// RecordRotation is a convenience method to record a successful rotation.
func (s *Store) RecordRotation(oldIP, newIP, server string, duration time.Duration) error {
	return s.Record(RotationEvent{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		OldIP:     oldIP,
		NewIP:     newIP,
		Server:    server,
		Success:   true,
		Duration:  duration.Round(time.Millisecond).String(),
	})
}

// RecordFailure records a failed rotation attempt.
func (s *Store) RecordFailure(oldIP, server string) error {
	return s.Record(RotationEvent{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		OldIP:     oldIP,
		Server:    server,
		Success:   false,
	})
}

// Events returns all recorded events.
func (s *Store) Events() []RotationEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	events := make([]RotationEvent, len(s.events))
	copy(events, s.events)
	return events
}

// RecentEvents returns the most recent N events.
func (s *Store) RecentEvents(n int) []RotationEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n > len(s.events) {
		n = len(s.events)
	}
	start := len(s.events) - n
	if start < 0 {
		start = 0
	}
	events := make([]RotationEvent, n)
	copy(events, s.events[start:])
	return events
}

// GetStats computes aggregated statistics from the history.
func (s *Store) GetStats(currentIP, currentServer string) *Stats {
	s.mu.Lock()
	defer s.mu.Unlock()

	stats := &Stats{
		TotalRotations: len(s.events),
		CurrentIP:      currentIP,
		CurrentServer:  currentServer,
		ServerCounts:   make(map[string]int),
		RotationsByHour: make(map[int]int),
	}

	if len(s.events) == 0 {
		return stats
	}

	var totalDuration time.Duration
	var durationCount int

	for _, e := range s.events {
		if e.Success {
			stats.Successful++
		} else {
			stats.Failed++
		}

		if e.Server != "" {
			stats.ServerCounts[e.Server]++
		}

		if e.Duration != "" {
			if d, err := time.ParseDuration(e.Duration); err == nil {
				totalDuration += d
				durationCount++
			}
		}

		if t, err := time.Parse(time.RFC3339, e.Timestamp); err == nil {
			stats.RotationsByHour[t.Hour()]++
		}
	}

	stats.FirstRotation = s.events[0].Timestamp
	stats.LastRotation = s.events[len(s.events)-1].Timestamp

	// Find most used server
	maxCount := 0
	for server, count := range stats.ServerCounts {
		if count > maxCount {
			maxCount = count
			stats.MostUsedServer = server
		}
	}

	if durationCount > 0 {
		stats.AverageDuration = (totalDuration / time.Duration(durationCount)).Round(time.Millisecond).String()
	}

	return stats
}

// Load reads the history from disk.
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			s.events = nil
			return nil
		}
		return fmt.Errorf("reading history file: %w", err)
	}

	var events []RotationEvent
	if err := json.Unmarshal(data, &events); err != nil {
		// Corrupted file, start fresh
		slog.Warn("Corrupted history file, starting fresh", "path", s.filePath)
		s.events = nil
		return nil
	}

	s.events = events
	return nil
}

func (s *Store) save() error {
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating history directory: %w", err)
	}

	data, err := json.MarshalIndent(s.events, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling history: %w", err)
	}

	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("writing history file: %w", err)
	}
	// Atomic rename
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		return fmt.Errorf("renaming history file: %w", err)
	}

	return nil
}
