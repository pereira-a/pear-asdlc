package run

import (
	"context"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// Gate is a stop of the task that needs the user.
type Gate struct {
	Task   artifact.Task   // the state that the gate shows
	Action pipeline.Action // Action.Choices gives the choices
	View   gateview.View
}

// newGate builds the view of the gate without printing it.
func (r *Runner) newGate(ctx context.Context, task artifact.Task, action pipeline.Action) (*Gate, error) {
	var commits []gateview.Commit
	if action.Gate == pipeline.GateFinalReview {
		var err error
		commits, err = TaskCommits(ctx, r.Root, task)
		if err != nil {
			return nil, err
		}
	}
	view := gateview.Build(gateview.Input{
		Dir: r.Dir, Task: task, Action: action, Documents: task.Documents, Commits: commits,
	})
	return &Gate{Task: task, Action: action, View: view}, nil
}

// VerifyAgain runs verify again after the user asks for it.
func (r *Runner) VerifyAgain(ctx context.Context, action pipeline.Action) error {
	return r.verifyChoice(ctx, action, verifyAgainPrompt(r.TaskID))
}

// SkipVerification runs verify with a skip after the user asks for it.
func (r *Runner) SkipVerification(ctx context.Context, action pipeline.Action) error {
	return r.verifyChoice(ctx, action, skipVerifyPrompt(r.TaskID))
}

// verifyChoice runs one verify choice when the next action did not change.
func (r *Runner) verifyChoice(ctx context.Context, action pipeline.Action, in promptInput) error {
	return r.work(ctx, func(ctx context.Context) error {
		_, ok, err := r.currentAction(ctx, action)
		if err != nil || !ok {
			return err
		}
		return r.runVerifyChoice(ctx, in)
	})
}

// runVerifyChoice runs a headless verify for the choices verify again and skip.
func (r *Runner) runVerifyChoice(ctx context.Context, in promptInput) error {
	note := "verify again"
	why := whyVerifyAgain
	if in.SkipVerify {
		note = "skip verification"
		why = whySkipVerify
	}
	return r.runHeadless(ctx, artifact.PhaseVerify, prompt(in), note, "", why)
}
