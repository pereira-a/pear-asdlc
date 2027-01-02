package run

import (
	"context"
	"fmt"
	"slices"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// prApprovalRejectedMessage says that pear removed an agent approval or result.
const prApprovalRejectedMessage = "The agent approved or opened the pull request in pr.md. pear removed that, because only you approve a pull request."

// PreparePR runs pear-pr to prepare the pull request in pr.md.
func (r *Runner) PreparePR(ctx context.Context, action pipeline.Action) error {
	return r.work(ctx, func(ctx context.Context) error {
		task, ok, err := r.currentAction(ctx, action)
		if err != nil || !ok {
			return err
		}
		return r.preparePR(ctx, task)
	})
}

// preparePR runs pear-pr to prepare the pull request while the caller holds the lock.
func (r *Runner) preparePR(ctx context.Context, task artifact.Task) error {
	in := preparePRPrompt(r.TaskID)
	if err := r.addPRUnverified(ctx, task, &in); err != nil {
		return err
	}
	return r.runHeadless(ctx, artifact.PhasePR, prompt(in), "", "", "")
}

// addPRUnverified sets Unverified when verify gave GO and the branch has a
// commit without verification.
func (r *Runner) addPRUnverified(ctx context.Context, task artifact.Task, in *promptInput) error {
	if task.Verify == nil || task.Verify.Verdict != artifact.VerdictGo {
		return nil
	}
	commits, err := TaskCommits(ctx, r.Root, task)
	if err != nil {
		return err
	}
	in.Unverified = slices.ContainsFunc(commits, func(c gateview.Commit) bool { return !c.Verified })
	return nil
}

// OpenPR pushes the branch and opens the pull request in a headless run.
func (r *Runner) OpenPR(ctx context.Context, task artifact.Task, action pipeline.Action) error {
	return r.work(ctx, func(ctx context.Context) error {
		current, ok, err := r.currentAction(ctx, action)
		if err != nil || !ok {
			return err
		}
		if !openPRMatches(task, current) {
			return nil
		}
		return r.openPR(ctx, current)
	})
}

// openPR pushes the branch and opens the pull request while the caller holds the lock.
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
	if err := r.runHeadless(ctx, artifact.PhasePR, prompt(in), "open", digest, whyOpenPR); err != nil {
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
	_, after, stateErr := ReadState(context.WithoutCancel(ctx), r.Root, r.Dir, r.Spec)
	if stateErr != nil {
		return stateErr
	}
	if after.Next.Kind == pipeline.ActionAsk && after.Next.Gate == pipeline.GateOpenFailed {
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
	r.Progress.Notice(fmt.Sprintf("The pull request is open: %s", url))
	return r.Progress.Err()
}
