package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	StateDir  = ".devctl"
	StateFile = ".devctl/state.json"
	LogsDir   = ".devctl/logs"
)

// ServiceState holds persisted runtime state for one service.
type ServiceState struct {
	Name            string    `json:"name"`
	Type            string    `json:"type"`
	Status          string    `json:"status"`
	PID             int       `json:"pid,omitempty"`
	ContainerID     string    `json:"container_id,omitempty"`
	StartedAt       time.Time `json:"started_at,omitempty"`
	StartedByDevctl bool      `json:"started_by_devctl"`
	Command         string    `json:"command,omitempty"`
	Ports           []string  `json:"ports,omitempty"`
}

// State is the top-level runtime store.
type State struct {
	mu       sync.Mutex
	Version  int                      `json:"version"`
	Services map[string]*ServiceState `json:"services"`
}

// New loads state from disk, or returns an empty state if none exists.
func New() (*State, error) {
	if err := ensureDirs(); err != nil {
		return nil, err
	}
	s := &State{
		Version:  1,
		Services: make(map[string]*ServiceState),
	}
	data, err := os.ReadFile(StateFile)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("reading state: %w", err)
	}
	if jsonErr := json.Unmarshal(data, s); jsonErr != nil {
		// Corrupted state file — start fresh rather than failing.
		return s, nil
	}
	return s, nil
}

func (s *State) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling state: %w", err)
	}
	return os.WriteFile(StateFile, data, 0644)
}

func (s *State) Set(svc *ServiceState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Services[svc.Name] = svc
}

func (s *State) Get(name string) *ServiceState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Services[name]
}

func (s *State) Remove(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Services, name)
}

// LogFile returns the log file path for the named service.
func LogFile(name string) string {
	return filepath.Join(LogsDir, name+".log")
}

func ensureDirs() error {
	for _, dir := range []string{StateDir, LogsDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	return nil
}
