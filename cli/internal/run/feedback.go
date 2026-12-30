package run

import (
	"bufio"
	"bytes"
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
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

const approvalMessage = "The agent approved plan.md. pear set the review back to pending, because only you approve a plan."

// feedbackResult is the result of taking feedback for a phase.
type feedbackResult string

const (
	feedbackChanged   feedbackResult = "changed"
	feedbackUnchanged feedbackResult = "unchanged"
	feedbackCancelled feedbackResult = "cancelled"
)

// readFeedback reads the feedback text of the user.
func (r *Runner) readFeedback(in *bufio.Reader, phase artifact.Phase) (string, bool, error) {
	if err := r.UI.Info(fmt.Sprintf("Write your feedback for pear-%s.", phase)); err != nil {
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
		if infoErr := r.UI.Info("The feedback is empty. Nothing was sent."); infoErr != nil {
			return "", false, infoErr
		}
		return "", false, nil
	}
	return text, true, nil
}

// changedFiles returns the names of the task files that changed after since.
func changedFiles(dir string, since time.Time) ([]string, error) {
	names := []string{
		"spec.md", "ingest.md", "research.md",
		"plan.md", "implement.md", "verify.md", "pr.md",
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
	in := promptInput{
		TaskID:   r.TaskID,
		Phase:    phase,
		Headless: true,
		Feedback: text,
		Continue: last.ID != "",
	}
	if phase == artifact.PhaseIngest {
		in.SpecPath = r.Spec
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
func (r *Runner) deliverFeedback(ctx context.Context, task artifact.Task, phase artifact.Phase, text string) (bool, error) {
	before, err := readArtifact(r.Dir, phase)
	if err != nil {
		return false, err
	}
	planBefore, err := readArtifact(r.Dir, artifact.PhasePlan)
	if err != nil {
		return false, err
	}
	last, err := pi.LastSession(filepath.Join(r.Dir, "logs"), string(phase))
	if err != nil {
		return false, err
	}
	if last.ID == "" {
		if infoErr := r.UI.Info(fmt.Sprintf("pear has no pi session of %s for this task. Your feedback goes to a new session.", phase)); infoErr != nil {
			return false, infoErr
		}
	}
	runOnce := func(sessionID string, saved pi.SavedSession) (string, string, *ui.Phase, error) {
		in, err := r.feedbackInput(ctx, task, phase, text, saved)
		if err != nil {
			return "", "", nil, err
		}
		ph, err := r.UI.StartPhase(string(phase), r.Config.Model(phase), "feedback")
		if err != nil {
			return "", "", nil, fmt.Errorf("%s: %w", phase, err)
		}
		logPath := r.logPath(phase)
		finalText, runErr := pi.Run(ctx, pi.Session{
			Dir:       r.Root,
			Model:     r.Config.Model(phase),
			SessionID: sessionID,
			Prompt:    prompt(in),
			LogPath:   logPath,
			Activity:  ph.Activity,
		})
		ph.Stop()
		return finalText, logPath, ph, runErr
	}
	finalText, logPath, ph, runErr := runOnce(last.ID, last)
	if runErr != nil && ph == nil {
		return false, runErr
	}
	if errors.Is(runErr, pi.ErrSessionNotFound) {
		if infoErr := r.UI.Info(fmt.Sprintf("The pi session of %s does not exist any more. Your feedback goes to a new session.", phase)); infoErr != nil {
			return false, infoErr
		}
		finalText, logPath, ph, runErr = runOnce("", pi.SavedSession{})
		if runErr != nil && ph == nil {
			return false, runErr
		}
	}
	rejected, rejectErr := artifact.RejectApproval(r.Dir, planBefore)
	var stateErr error
	if runErr == nil && rejectErr == nil {
		_, _, stateErr = ReadState(ctx, r.Root, r.Dir, r.Spec)
	}
	var failErr error
	switch {
	case runErr != nil:
		failErr = runErr
	case rejectErr != nil:
		failErr = rejectErr
	case stateErr != nil:
		failErr = stateErr
	}
	if failErr != nil {
		if fail := ph.Fail(failErr.Error(), existingLogPath(logPath), finalText); fail != nil {
			return false, fail
		}
		if rejected {
			if infoErr := r.UI.Info(approvalMessage); infoErr != nil {
				return false, infoErr
			}
		}
		return false, shownError{fmt.Errorf("%s: %w", phase, failErr)}
	}
	if err := ph.Done(finalText); err != nil {
		return false, err
	}
	if rejected {
		if infoErr := r.UI.Info(approvalMessage); infoErr != nil {
			return false, infoErr
		}
	}
	after, err := readArtifact(r.Dir, phase)
	if err != nil {
		return false, err
	}
	return !bytes.Equal(before, after), nil
}

// giveFeedback reads feedback text, delivers it and offers to send it again on a failure.
func (r *Runner) giveFeedback(ctx context.Context, in *bufio.Reader, task artifact.Task, phase artifact.Phase) (feedbackResult, error) {
	text, sent, err := r.readFeedback(in, phase)
	if err != nil {
		return "", err
	}
	if !sent {
		return feedbackCancelled, nil
	}
	for {
		changed, err := r.deliverFeedback(ctx, task, phase, text)
		if err == nil {
			if changed {
				return feedbackChanged, nil
			}
			return feedbackUnchanged, nil
		}
		var shown shownError
		if !errors.As(err, &shown) {
			if fail := r.UI.Failure(err.Error()); fail != nil {
				return "", fail
			}
		}
	choices:
		for {
			if infoErr := r.UI.Info(
				"1) send the same text again",
				"2) go back without this text",
				"q) quit",
			); infoErr != nil {
				return "", infoErr
			}
			line, readErr := readLine(in)
			if readErr != nil {
				return "", errStopped
			}
			switch strings.TrimSpace(line) {
			case "1":
				break choices
			case "2":
				return feedbackCancelled, nil
			case "q":
				return "", errStopped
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
	if err := checkArtifact(filepath.Join(r.Dir, string(phase)+".md")); err != nil {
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
	_, err = r.deliverFeedback(ctx, task, phase, text)
	return err
}

// feedbackFrom takes feedback for the From phase before the loop.
func (r *Runner) feedbackFrom(ctx context.Context, in *bufio.Reader) error {
	phase := r.From
	switch phase {
	case artifact.PhaseIngest, artifact.PhaseResearch, artifact.PhasePlan, artifact.PhaseImplement:
	default:
		return fmt.Errorf("--from: unknown phase %q, want ingest, research, plan or implement", phase)
	}
	before, err := readArtifact(r.Dir, phase)
	if err != nil {
		return err
	}
	if before == nil {
		return fmt.Errorf("--from %s: %s.md does not exist", phase, phase)
	}
	for {
		task, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
		if err != nil {
			return err
		}
		if err := r.showSpecChange(task, status); err != nil {
			return err
		}
		result, err := r.giveFeedback(ctx, in, task, phase)
		if err != nil {
			return err
		}
		if result == feedbackChanged {
			return nil
		}
		_, status, err = ReadState(ctx, r.Root, r.Dir, r.Spec)
		if err != nil {
			return err
		}
		if status.Next.Kind != pipeline.ActionRun {
			return nil
		}
		if result == feedbackCancelled {
			return errStopped
		}
	}
}
