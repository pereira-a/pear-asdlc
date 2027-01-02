package run

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

// HeldError says that another process runs the task.
type HeldError struct {
	TaskID string
	Phase  string
	Since  time.Time
}

func (e *HeldError) Error() string {
	if e.Phase == "" {
		return e.TaskID + " already runs."
	}
	if e.Since.IsZero() {
		return fmt.Sprintf("%s already runs: %s.", e.TaskID, e.Phase)
	}
	return fmt.Sprintf("%s already runs: %s, since %s.", e.TaskID, e.Phase, FormatTime(e.Since))
}

// FormatTime returns the local time as 15:04, with the date in front when it is
// not today.
func FormatTime(t time.Time) string {
	return formatTime(t, time.Now())
}

// formatTime returns the local time of t relative to now.
func formatTime(t, now time.Time) string {
	local := t.Local()
	today := now.Local()
	if local.Year() == today.Year() && local.YearDay() == today.YearDay() {
		return local.Format("15:04")
	}
	return local.Format("2006-01-02 15:04")
}

// activeRun is the record of the operation that holds the lock now.
type activeRun struct {
	state   runstate.State
	session bool
}

// WithLock takes the lock of the task, runs fn and frees the lock. It does not
// touch run.json.
func (r *Runner) WithLock(ctx context.Context, fn func() error) error {
	lock, err := runstate.Acquire(ctx, r.Dir)
	if err != nil {
		if errors.Is(err, runstate.ErrHeld) {
			return r.heldError()
		}
		return err
	}
	previous := r.lock
	r.lock = lock
	defer func() {
		r.lock = previous
		_ = lock.Release()
	}()
	return fn()
}

// heldError builds the error for a lock that another process holds.
func (r *Runner) heldError() error {
	state, ok, err := runstate.Read(r.Dir)
	if err != nil {
		ok = false
	}
	e := &HeldError{TaskID: r.TaskID}
	if ok && state.EndedAt.IsZero() && state.Phase != "" {
		e.Phase = state.Phase
		e.Since = state.StartedAt
	}
	return e
}

// currentAction reads the state of the task and reports whether its next
// action is still action.
func (r *Runner) currentAction(ctx context.Context, action pipeline.Action) (artifact.Task, bool, error) {
	task, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return artifact.Task{}, false, err
	}
	return task, status.Next == action, nil
}

// work takes the lock, records the run in run.json and runs fn with a context
// that stops on SIGINT, SIGTERM or SIGHUP.
func (r *Runner) work(ctx context.Context, fn func(context.Context) error) error {
	return r.WithLock(ctx, func() error {
		_ = CompleteInterrupted(ctx, worktree.Folder(r.Root, r.Dir), r.Dir)
		previous, hadPrevious, err := runstate.Read(r.Dir)
		if err != nil {
			previous, hadPrevious = runstate.State{}, false
		}
		spec := r.Spec
		if spec == "" && hadPrevious {
			spec = previous.Spec
		}
		rec := &activeRun{state: runstate.State{
			PID:       os.Getpid(),
			PIDStart:  runstate.ProcessStart(os.Getpid()),
			StartedAt: time.Now().UTC(),
			Spec:      spec,
		}}
		if err := runstate.Write(r.Dir, rec.state); err != nil {
			return err
		}
		previousRecord := r.record
		r.record = rec
		defer func() { r.record = previousRecord }()
		sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		runErr := fn(sigCtx)
		return r.finishRun(rec, previous, hadPrevious, sigCtx.Err() != nil, runErr)
	})
}

// finishRun writes the end of the run before the lock is freed.
func (r *Runner) finishRun(rec *activeRun, previous runstate.State, hadPrevious, stopped bool, runErr error) error {
	if !rec.session && (stopped || runErr == nil) {
		if err := r.restoreRecord(previous, hadPrevious); err != nil {
			return err
		}
		return runErr
	}
	state := rec.state
	state.EndedAt = time.Now().UTC()
	switch {
	case stopped:
		state.Result = runstate.ResultStopped
		state.Reason = ""
	case runErr != nil:
		state.Result = runstate.ResultFailed
		state.Reason = failureReason(runErr)
	default:
		state.Result = runstate.ResultEnded
		state.Reason = ""
	}
	if err := runstate.Write(r.Dir, state); err != nil {
		if runErr != nil {
			return runErr
		}
		return err
	}
	return runErr
}

// restoreRecord writes the record of before back, or removes run.json when
// there was none.
func (r *Runner) restoreRecord(previous runstate.State, hadPrevious bool) error {
	if hadPrevious {
		return runstate.Write(r.Dir, previous)
	}
	path := runstate.StatePath(r.Dir)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

// failureReason returns the reason of an error in one line, without a phase
// prefix or a log path.
func failureReason(err error) string {
	text := err.Error()
	if phaseErr, ok := errors.AsType[*PhaseError](err); ok {
		if phaseErr.Cause != nil {
			text = phaseErr.Cause.Error()
		}
		text = strings.TrimPrefix(text, string(phaseErr.Phase)+": ")
	}
	return strings.Join(strings.Fields(text), " ")
}

// startSessionRecord writes run.json for a new session before pi starts.
func (r *Runner) startSessionRecord(phase artifact.Phase, logPath string, started time.Time) error {
	if r.record == nil {
		return nil
	}
	logRel, err := filepath.Rel(r.Dir, logPath)
	if err != nil {
		return fmt.Errorf("relative log path: %w", err)
	}
	state := runstate.State{
		Phase:     string(phase),
		PID:       os.Getpid(),
		PIDStart:  runstate.ProcessStart(os.Getpid()),
		StartedAt: started,
		Log:       filepath.ToSlash(logRel),
		Spec:      r.record.state.Spec,
	}
	r.record.state = state
	r.record.session = true
	return runstate.Write(r.Dir, state)
}

// agentStarted writes the number and start time of the agent process.
func (r *Runner) agentStarted(pid int) {
	if r.record == nil {
		return
	}
	r.record.state.AgentPID = pid
	r.record.state.AgentPIDStart = runstate.ProcessStart(pid)
	_ = runstate.Write(r.Dir, r.record.state)
}

// lockFile returns the open lock file for the agent, or nil.
func (r *Runner) lockFile() *os.File {
	if r.lock == nil {
		return nil
	}
	return r.lock.File()
}
