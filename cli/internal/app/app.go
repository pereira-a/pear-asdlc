// Package app has the actions on one task. It returns data and errors. It never prints and never asks.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
)

// App has the actions on one task.
type App struct{ runner *run.Runner }

// New returns the actions on the task of runner. State, Show and ArtifactPath
// need only Root and Dir.
func New(runner *run.Runner) *App { return &App{runner: runner} }

// Run runs the phases until a gate, a failure or the end of the task.
func (a *App) Run(ctx context.Context) (*run.Gate, error) {
	return a.runner.Run(ctx)
}

// Apply does the choice the user made at a gate.
func (a *App) Apply(ctx context.Context, gate *run.Gate, choice pipeline.Choice) error {
	switch choice.Kind {
	case pipeline.ChoiceApprove:
		if gate.Action.Gate == pipeline.GatePRReview {
			return a.approvePR(gate.Task)
		}
		return a.approvePlan(ctx, gate.Action)
	case pipeline.ChoicePR:
		return a.runner.PreparePR(ctx, gate.Task)
	case pipeline.ChoiceOpen:
		return a.runner.OpenPR(ctx, gate.Task)
	case pipeline.ChoiceVerify:
		return a.runner.VerifyAgain(ctx)
	case pipeline.ChoiceSkip:
		return a.runner.SkipVerification(ctx)
	default:
		return fmt.Errorf("unknown choice %q", choice.Kind)
	}
}

// State reads the state of the task and the status of its spec.
func (a *App) State(ctx context.Context) (artifact.Task, pipeline.Status, string, error) {
	return run.ReadSourceState(ctx, a.runner.Root, a.runner.Dir)
}

// PrepareFeedback checks the phase name, its artifact file and the skills, then reads the state.
func (a *App) PrepareFeedback(ctx context.Context, phase artifact.Phase) (artifact.Task, error) {
	switch phase {
	case artifact.PhaseIngest, artifact.PhaseResearch, artifact.PhasePlan, artifact.PhaseImplement, artifact.PhaseVerify:
	default:
		return artifact.Task{}, fmt.Errorf("unknown feedback phase %q, want ingest, research, plan, implement or verify", phase)
	}
	if _, err := a.ArtifactPath(phase); err != nil {
		return artifact.Task{}, err
	}
	if err := a.runner.CheckSkills(ctx); err != nil {
		return artifact.Task{}, err
	}
	task, _, err := run.ReadState(ctx, a.runner.Root, a.runner.Dir, a.runner.Spec)
	if err != nil {
		return artifact.Task{}, err
	}
	return task, nil
}

// SendFeedback sends the feedback text of the user to one phase.
func (a *App) SendFeedback(ctx context.Context, task artifact.Task, phase artifact.Phase, text string) error {
	return a.runner.SendFeedback(ctx, task, phase, text)
}

// ArtifactPath returns the path of the artifact of one phase.
func (a *App) ArtifactPath(phase artifact.Phase) (string, error) {
	path := filepath.Join(a.runner.Dir, phase.File())
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%s does not exist", path)
	} else if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return path, nil
}

// approvePlan writes the plan approval when the next action did not change.
func (a *App) approvePlan(ctx context.Context, action pipeline.Action) error {
	// Read the state again, because it can change while the user thinks.
	_, status, err := run.ReadState(ctx, a.runner.Root, a.runner.Dir, a.runner.Spec)
	if err != nil {
		return err
	}
	if status.Next != action {
		return nil
	}
	return artifact.SetReview(a.runner.Dir, artifact.ReviewApproved)
}

// approvePR records the user approval of the digest that the gate showed.
func (a *App) approvePR(task artifact.Task) error {
	if task.PR == nil || task.PR.Digest == "" {
		return errors.New("pr: there is no prepared pull request")
	}
	err := artifact.ApprovePR(a.runner.Dir, task.PR.Digest)
	if errors.Is(err, artifact.ErrPRChanged) {
		a.runner.Progress.Notice("pr.md changed. Review it again.")
		return a.runner.Progress.Err()
	}
	return err
}
