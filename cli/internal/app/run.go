package app

import (
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

// startingLabel is the word for a held lock whose session has no phase yet.
const startingLabel = "starting"

// preparingLabel is the word for a held lock while the worktree is prepared.
const preparingLabel = "preparing the worktree"

// RunStatus is what the lock, run.json and the task files say about a run.
type RunStatus struct {
	Running     bool
	Starting    bool
	Preparing   bool
	Phase       artifact.Phase
	HasPhase    bool
	Since       time.Time
	Failed      bool
	Reason      string
	Log         string // relative to the task folder, from run.json
	Interrupted bool
	Spec        string
}

// RunLine returns the text of the running session for pear status. It returns
// false when no agent works on the task.
func (a *App) RunLine() (string, bool, error) {
	held, err := runstate.Held(a.runner.Dir)
	if err != nil {
		held = false
	}
	state, exists, err := runstate.Read(a.runner.Dir)
	if err != nil {
		exists = false
	}
	info := joinRun(a.runner.Dir, held, state, exists, nil)
	if !info.Running {
		return "", false, nil
	}
	text := "unknown phase"
	switch {
	case info.Preparing:
		text = preparingLabel
	case info.Starting:
		text = startingLabel
	case info.HasPhase:
		text = string(info.Phase)
	}
	if text != "unknown phase" && !info.Since.IsZero() {
		text += ", since " + run.FormatTime(info.Since)
	}
	return text, true, nil
}

// joinRun joins the lock, the record in run.json and the file stamps of a task
// into the run state that the screens show.
func joinRun(dir string, held bool, state runstate.State, exists bool, files map[string]fileStamp) RunStatus {
	if !held && exists && state.EndedAt.IsZero() {
		held, state, exists = rereadRun(dir, state, exists)
	}
	info := RunStatus{}
	if exists {
		info.Spec = state.Spec
	}
	if held && (!exists || state.EndedAt.IsZero()) {
		return joinRunningRun(dir, info, state, exists)
	}
	if !held && exists && state.EndedAt.IsZero() {
		info.Interrupted = true
		return info
	}
	if exists && !state.EndedAt.IsZero() {
		joinEndedRun(&info, dir, state, files)
	}
	return info
}

// joinRunningRun fills the status of a run that holds the lock.
func joinRunningRun(dir string, info RunStatus, state runstate.State, exists bool) RunStatus {
	info.Running = true
	info.Since = state.StartedAt
	if !exists {
		if preparingWorktree(dir) {
			info.Preparing = true
		}
		return info
	}
	if state.Phase == "" {
		if preparingWorktree(dir) {
			info.Preparing = true
		} else {
			info.Starting = true
		}
		return info
	}
	if phase, ok := parseRunPhase(state.Phase); ok {
		info.Phase = phase
		info.HasPhase = true
	}
	return info
}

// preparingWorktree reports whether the task has an unfinished worktree record.
func preparingWorktree(dir string) bool {
	info, ok, err := worktree.Read(dir)
	return err == nil && ok && info.ReadyAt.IsZero()
}

// joinEndedRun fills the status of a run that ended and released the lock.
func joinEndedRun(info *RunStatus, dir string, state runstate.State, files map[string]fileStamp) {
	if phase, ok := parseRunPhase(state.Phase); ok {
		info.Phase = phase
		info.HasPhase = true
	}
	if state.Result == runstate.ResultFailed && !changedAfter(dir, state.EndedAt, files) {
		info.Failed = true
		info.Reason = state.Reason
		info.Log = state.Log
	}
}

// rereadRun tests the lock and reads run.json again when the first reads
// looked like an interrupted run. A run can start or end between them.
func rereadRun(dir string, state runstate.State, exists bool) (bool, runstate.State, bool) {
	held, err := runstate.Held(dir)
	if err != nil {
		held = false
	}
	fresh, freshExists, err := runstate.Read(dir)
	if err == nil {
		state, exists = fresh, freshExists
	}
	return held, state, exists
}

// parseRunPhase returns the phase of a run record, or false when it is empty
// or unknown.
func parseRunPhase(text string) (artifact.Phase, bool) {
	if text == "" {
		return "", false
	}
	phase, err := artifact.ParsePhase(text)
	if err != nil {
		return "", false
	}
	return phase, true
}

// changedAfter reports whether spec.md or an artifact is newer than endedAt.
func changedAfter(dir string, endedAt time.Time, files map[string]fileStamp) bool {
	if endedAt.IsZero() || files == nil {
		return false
	}
	for _, path := range taskPaths(dir) {
		if stamp, ok := files[path]; ok && stamp.modTime.After(endedAt) {
			return true
		}
	}
	return false
}
