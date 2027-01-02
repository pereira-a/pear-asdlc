// Package runstate holds the lock and the record of the last run of a task.
package runstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/atomicfile"
)

// The names of the two files in a task folder.
const (
	StateFile = "run.json"
	LockFile  = "run.lock"
)

// The values of State.Result.
const (
	ResultEnded   = "ended"
	ResultStopped = "stopped"
	ResultFailed  = "failed"
)

// State is the content of run.json, the record of one session of a task.
type State struct {
	Phase         string    `json:"phase"`
	PID           int       `json:"pid,omitempty"`
	PIDStart      string    `json:"pid_start,omitempty"`
	AgentPID      int       `json:"agent_pid,omitempty"`
	AgentPIDStart string    `json:"agent_pid_start,omitempty"`
	StartedAt     time.Time `json:"started_at,omitzero"`
	Log           string    `json:"log,omitempty"`
	Spec          string    `json:"spec,omitempty"`
	EndedAt       time.Time `json:"ended_at,omitzero"`
	Result        string    `json:"result,omitempty"`
	Reason        string    `json:"reason,omitempty"`
}

// StatePath returns the path of run.json in dir.
func StatePath(dir string) string { return filepath.Join(dir, StateFile) }

// LockPath returns the path of run.lock in dir.
func LockPath(dir string) string { return filepath.Join(dir, LockFile) }

// Read returns the record in dir. A missing or unreadable record gives false
// and no error, so that a task can go on without its last run state.
func Read(dir string) (State, bool, error) {
	path := StatePath(dir)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, false, nil
	}
	return state, true, nil
}

// Write writes state to run.json in dir through a temporary file and a rename.
func Write(dir string, state State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("write %s: %w", StateFile, err)
	}
	data = append(data, '\n')
	if err := atomicfile.Write(StatePath(dir), data); err != nil {
		return fmt.Errorf("write %s: %w", StateFile, err)
	}
	return nil
}
