package run

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

const approvalMessage = "The agent approved plan.md. pear set the review back to pending, because only you approve a plan."

// readFeedback reads the feedback text of the user.
func (r *Runner) readFeedback(in *bufio.Reader, phase artifact.Phase) (string, bool, error) {
	r.UI.Info(fmt.Sprintf("Write your feedback for pear-%s.", phase))
	if err := r.UI.Err(); err != nil {
		return "", false, err
	}
	text, err := r.UI.ReadText(in, r.In)
	return r.checkFeedback(text, err)
}

// checkFeedback checks the result of the input.
func (r *Runner) checkFeedback(text string, err error) (string, bool, error) {
	switch {
	case errors.Is(err, ui.ErrCancelled):
		return "", false, nil
	case errors.Is(err, ui.ErrInterrupted):
		return "", false, errStopped
	case err != nil:
		return "", false, err
	}
	if strings.TrimSpace(text) == "" {
		r.UI.Info("The feedback is empty. Nothing was sent.")
		return "", false, nil
	}
	return text, true, nil
}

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

// deliverFeedback sends the feedback text to the last session of the phase.
func (r *Runner) deliverFeedback(ctx context.Context, task artifact.Task, phase artifact.Phase, text string) error {
	planBefore, err := readArtifact(r.Dir, artifact.PhasePlan)
	if err != nil {
		return err
	}
	last, err := pi.LastSession(filepath.Join(r.Dir, "logs"), string(phase))
	if err != nil {
		return err
	}
	if last.ID == "" {
		r.UI.Info(fmt.Sprintf("pear has no pi session of %s for this task. Your feedback goes to a new session.", phase))
	}
	result := r.deliverFeedbackSession(ctx, task, phase, text, last)
	if result.err != nil && result.display == nil {
		return result.err
	}
	rejected, failErr := r.checkFeedbackResult(ctx, planBefore, result.err)
	return r.reportFeedbackResult(phase, result, rejected, failErr)
}

// deliverFeedbackSession runs the feedback session. When the saved session does
// not exist, it runs once more with a new session.
func (r *Runner) deliverFeedbackSession(ctx context.Context, task artifact.Task, phase artifact.Phase, text string, last pi.SavedSession) sessionResult {
	runOnce := func(sessionID string, saved pi.SavedSession) sessionResult {
		if err := r.UI.Err(); err != nil {
			return sessionResult{err: err}
		}
		in, err := r.feedbackInput(ctx, task, phase, text, saved)
		if err != nil {
			return sessionResult{err: err}
		}
		return r.runSession(ctx, phase, sessionID, prompt(in), "feedback", string(phase), "")
	}
	result := runOnce(last.ID, last)
	if result.err != nil && result.display == nil {
		return result
	}
	if errors.Is(result.err, pi.ErrSessionNotFound) {
		r.UI.Info(fmt.Sprintf("The pi session of %s does not exist any more. Your feedback goes to a new session.", phase))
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
		phaseErr := &PhaseError{
			Phase: phase, Cause: failErr, LogPath: result.logPath,
			LastMessage: result.text, display: result.display,
		}
		if rejected {
			r.printPhaseError(phaseErr)
			r.UI.Info(approvalMessage)
		}
		return phaseErr
	}
	result.display.Done(result.text)
	if rejected {
		r.UI.Info(approvalMessage)
	}
	return nil
}

// giveFeedback reads feedback text, delivers it and offers to send it again on a failure.
func (r *Runner) giveFeedback(ctx context.Context, in *bufio.Reader, task artifact.Task, phase artifact.Phase) error {
	text, sent, err := r.readFeedback(in, phase)
	if err != nil {
		return err
	}
	if !sent {
		return nil
	}
	for {
		err := r.deliverFeedback(ctx, task, phase, text)
		if err == nil {
			return nil
		}
		if !r.showPhaseError(err) {
			r.UI.Failure(err.Error())
		}
	choices:
		for {
			r.UI.Info(
				"1) send the same text again",
				"2) go back without this text",
				"q) quit",
			)
			if writeErr := r.UI.Err(); writeErr != nil {
				return joinError(err, writeErr)
			}
			line, readErr := readLine(in)
			if readErr != nil {
				return errStopped
			}
			switch strings.TrimSpace(line) {
			case "1":
				break choices
			case "2":
				return nil
			case "q":
				return errStopped
			}
		}
	}
}

// Feedback sends feedback to one phase and starts no other phase.
// When ask is true, it reads the text from the user and ignores text.
func (r *Runner) Feedback(ctx context.Context, phase artifact.Phase, text string, ask bool) error {
	return r.report(r.feedback(ctx, phase, text, ask))
}

// feedback sends feedback to one phase and starts no other phase.
func (r *Runner) feedback(ctx context.Context, phase artifact.Phase, text string, ask bool) error {
	switch phase {
	case artifact.PhaseIngest, artifact.PhaseResearch, artifact.PhasePlan, artifact.PhaseImplement, artifact.PhaseVerify:
	default:
		return fmt.Errorf("unknown feedback phase %q, want ingest, research, plan, implement or verify", phase)
	}
	if err := checkArtifact(filepath.Join(r.Dir, phase.File())); err != nil {
		return err
	}
	if err := r.checkSkills(ctx); err != nil {
		return err
	}
	task, _, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return err
	}
	var sent bool
	if ask {
		text, sent, err = r.readFeedback(bufio.NewReader(r.In), phase)
	} else {
		text, sent, err = r.checkFeedback(text, nil)
	}
	if err != nil {
		return err
	}
	if !sent {
		return errNotSent
	}
	return r.deliverFeedback(ctx, task, phase, text)
}
