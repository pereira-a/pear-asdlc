package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// prApprovalRejectedMessage says that pear removed an agent approval or result.
const prApprovalRejectedMessage = "The agent approved or opened the pull request in pr.md. pear removed that, because only you approve a pull request."

// preparePR runs pear-pr to prepare the pull request in pr.md.
func (r *Runner) preparePR(ctx context.Context, task artifact.Task) error {
	in := promptInput{
		TaskID: r.TaskID, Phase: artifact.PhasePR, Headless: true, PR: true,
	}
	if err := r.addPRUnverified(ctx, task, &in); err != nil {
		return err
	}
	return r.runHeadless(ctx, artifact.PhasePR, prompt(in), "", "")
}

// addPRUnverified sets Unverified when verify gave GO and the branch has a
// commit without verification.
func (r *Runner) addPRUnverified(ctx context.Context, task artifact.Task, in *promptInput) error {
	if task.Verify == nil || task.Verify.Verdict != artifact.VerdictGo {
		return nil
	}
	commits, err := taskCommits(ctx, r.Root, task)
	if err != nil {
		return err
	}
	in.Unverified = hasUnverifiedCommit(commits)
	return nil
}

// approvePR records the user approval of the digest that the gate showed.
func (r *Runner) approvePR(task artifact.Task) error {
	if task.PR == nil || task.PR.Digest == "" {
		return errors.New("pr: there is no prepared pull request")
	}
	err := artifact.ApprovePR(r.Dir, task.PR.Digest)
	if errors.Is(err, artifact.ErrPRChanged) {
		r.UI.Info("pr.md changed. Review it again.")
		return r.UI.Err()
	}
	return err
}

// openPR pushes the branch and opens the pull request in a headless run.
func (r *Runner) openPR(ctx context.Context, task artifact.Task) error {
	current, status, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return err
	}
	if task.PR == nil || current.PR == nil ||
		current.PR.Digest == "" || current.PR.Digest != task.PR.Digest {
		return nil
	}
	openAction := status.Next.Kind == pipeline.ActionOpen
	openFailed := status.Next.Kind == pipeline.ActionAsk && status.Next.Gate == pipeline.GateOpenFailed
	if !openAction && !openFailed {
		return nil
	}
	digest := current.PR.Digest
	if err := artifact.ApprovePR(r.Dir, digest); err != nil {
		return err
	}
	in := promptInput{
		TaskID: r.TaskID, Phase: artifact.PhasePR, Headless: true, PR: true,
		Open: true, Commit: current.PR.HeadCommit,
	}
	if err := r.addPRUnverified(ctx, current, &in); err != nil {
		return err
	}
	err = r.runHeadless(ctx, artifact.PhasePR, prompt(in), "open", digest)
	if err != nil {
		_, after, stateErr := ReadState(ctx, r.Root, r.Dir, r.Spec)
		if stateErr != nil {
			r.showPhaseError(err)
			return stateErr
		}
		if after.Next.Kind == pipeline.ActionAsk && after.Next.Gate == pipeline.GateOpenFailed {
			r.showPhaseError(err)
			return nil
		}
		return err
	}
	finalTask, after, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return err
	}
	if after.Next.Kind == pipeline.ActionDone {
		url := ""
		if finalTask.PR != nil {
			url = finalTask.PR.URL
		}
		if url == "" && current.PR != nil {
			url = current.PR.URL
		}
		r.UI.Info(fmt.Sprintf("The pull request is open: %s", url))
		return r.UI.Err()
	}
	return nil
}
