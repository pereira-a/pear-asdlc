package run

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// prApprovalRejectedMessage says that pear removed an agent approval or result.
const prApprovalRejectedMessage = "The agent approved or opened the pull request in pr.md. pear removed that, because only you approve a pull request."

// preparePR runs pear-pr to prepare the pull request in pr.md.
func (r *Runner) preparePR(ctx context.Context, task artifact.Task) error {
	in := preparePRPrompt(r.TaskID)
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
	in.Unverified = slices.ContainsFunc(commits, func(c gateview.Commit) bool { return !c.Verified })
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
	if !openPRMatches(task, current) || !openPRNext(status) {
		return nil
	}
	digest := current.PR.Digest
	if err := artifact.ApprovePR(r.Dir, digest); err != nil {
		return err
	}
	in := openPRPrompt(r.TaskID, current.PR.HeadCommit)
	if err := r.addPRUnverified(ctx, current, &in); err != nil {
		return err
	}
	if err := r.runHeadless(ctx, artifact.PhasePR, prompt(in), "open", digest); err != nil {
		return r.openPRFailed(ctx, err)
	}
	return r.reportPROpen(ctx, current)
}

// openPRMatches reports whether the digest of the approved task is still current.
func openPRMatches(task, current artifact.Task) bool {
	return task.PR != nil && current.PR != nil &&
		current.PR.Digest != "" && current.PR.Digest == task.PR.Digest
}

// openPRNext reports whether the next action is to open the pull request or retry it.
func openPRNext(status pipeline.Status) bool {
	return status.Next.Kind == pipeline.ActionOpen ||
		(status.Next.Kind == pipeline.ActionAsk && status.Next.Gate == pipeline.GateOpenFailed)
}

// openPRFailed checks whether the state moved to the open-failed gate after a failed run.
func (r *Runner) openPRFailed(ctx context.Context, err error) error {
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

// reportPROpen prints the pull request URL when the open run finished the task.
func (r *Runner) reportPROpen(ctx context.Context, current artifact.Task) error {
	finalTask, after, err := ReadState(ctx, r.Root, r.Dir, r.Spec)
	if err != nil {
		return err
	}
	if after.Next.Kind != pipeline.ActionDone {
		return nil
	}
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
