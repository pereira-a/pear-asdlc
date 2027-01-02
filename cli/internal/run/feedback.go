package run

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
)

const approvalMessage = "The agent approved plan.md. pear set the review back to pending, because only you approve a plan."

// changedFiles returns the names of the task files that changed after since.
func changedFiles(dir string, since time.Time) ([]string, error) {
	names := []string{"spec.md"}
	for _, phase := range artifact.Phases() {
		names = append(names, phase.File())
	}
	var changed []string
	for _, name := range names {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", path, err)
		}
		if info.ModTime().After(since) {
			changed = append(changed, name)
		}
	}
	return changed, nil
}

// feedbackInput builds the input of the prompt for a feedback session.
func (r *Runner) feedbackInput(ctx context.Context, task artifact.Task, phase artifact.Phase, text string, last pi.SavedSession) (promptInput, error) {
	in := feedbackPrompt(r.TaskID, phase, r.Spec, text, last.ID != "")
	if phase == artifact.PhasePR {
		if err := r.addPRUnverified(ctx, task, &in); err != nil {
			return promptInput{}, err
		}
	}
	if in.Continue {
		changed, err := changedFiles(r.Dir, last.LastRun)
		if err != nil {
			return promptInput{}, err
		}
		in.Changed = changed
	}
	if task.Implement != nil {
		in.Branch = task.Implement.Branch
		tip, err := git.BranchTip(ctx, r.Root, task.Implement.Branch)
		if err != nil {
			return promptInput{}, err
		}
		in.BranchTip = tip
	}
	if phase != artifact.PhaseVerify && task.Verify != nil && task.Verify.Verdict == artifact.VerdictNoGo {
		in.Retry = true
	}
	if err := r.addUserCommits(ctx, task, &in); err != nil {
		return promptInput{}, err
	}
	return in, nil
}

// SendFeedback sends the feedback text to the last session of the phase.
func (r *Runner) SendFeedback(ctx context.Context, phase artifact.Phase, text string) error {
	return r.work(ctx, func(ctx context.Context) error {
		task, _, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
		if err != nil {
			return err
		}
		return r.sendFeedback(ctx, task, phase, text)
	})
}

// sendFeedback sends the feedback text while the caller holds the lock.
func (r *Runner) sendFeedback(ctx context.Context, task artifact.Task, phase artifact.Phase, text string) (err error) {
	planBefore, err := readArtifact(r.Dir, artifact.PhasePlan)
	if err != nil {
		return err
	}
	last, err := pi.LastSession(filepath.Join(r.Dir, "logs"), string(phase))
	if err != nil {
		return err
	}
	if last.ID == "" {
		r.Progress.Notice(fmt.Sprintf("pear has no pi session of %s for this task. Your feedback goes to a new session.", phase))
	}
	result := r.deliverFeedbackSession(ctx, task, phase, text, last)
	if result.err != nil && !result.started {
		return result.err
	}
	if result.active != nil {
		defer func() { r.finishSession(result.active, phase, ctx, err) }()
	}
	rejected, failErr := r.checkFeedbackResult(ctx, planBefore, result.err)
	return r.reportFeedbackResult(phase, result, rejected, failErr)
}

// deliverFeedbackSession runs the feedback session. When the saved session does
// not exist, it runs once more with a new session.
func (r *Runner) deliverFeedbackSession(ctx context.Context, task artifact.Task, phase artifact.Phase, text string, last pi.SavedSession) sessionResult {
	runOnce := func(sessionID string, saved pi.SavedSession) sessionResult {
		if err := r.Progress.Err(); err != nil {
			return sessionResult{err: err}
		}
		in, err := r.feedbackInput(ctx, task, phase, text, saved)
		if err != nil {
			return sessionResult{err: err}
		}
		return r.runSession(ctx, phase, sessionID, prompt(in), "feedback", string(phase), "", text, whyFeedback)
	}
	result := runOnce(last.ID, last)
	if result.err != nil && !result.started {
		return result
	}
	if errors.Is(result.err, pi.ErrSessionNotFound) {
		if result.active != nil {
			r.finishSession(result.active, phase, ctx, result.err)
		}
		r.Progress.Notice(fmt.Sprintf("The pi session of %s does not exist any more. Your feedback goes to a new session.", phase))
		return runOnce("", pi.SavedSession{})
	}
	return result
}

// checkFeedbackResult rejects an agent plan approval and reads the state after
// the feedback session. The first failure wins: session, rejection or state.
func (r *Runner) checkFeedbackResult(ctx context.Context, planBefore []byte, sessionErr error) (bool, error) {
	rejected, rejectErr := artifact.RejectApproval(r.Dir, planBefore)
	var stateErr error
	if sessionErr == nil && rejectErr == nil {
		_, _, stateErr = ReadState(ctx, r.Root, r.Dir, r.Spec)
	}
	switch {
	case sessionErr != nil:
		return rejected, sessionErr
	case rejectErr != nil:
		return rejected, rejectErr
	default:
		return rejected, stateErr
	}
}

// reportFeedbackResult prints the result of a feedback session and returns a
// PhaseError when it failed.
func (r *Runner) reportFeedbackResult(phase artifact.Phase, result sessionResult, rejected bool, failErr error) error {
	if failErr != nil {
		err := r.failPhase(phase, result, failErr)
		if rejected {
			r.Progress.Notice(approvalMessage)
		}
		return err
	}
	r.Progress.PhaseFinished(phase, result.text)
	if rejected {
		r.Progress.Notice(approvalMessage)
	}
	return nil
}
