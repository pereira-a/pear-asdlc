package app

import (
	"context"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
)

// Show builds the view of one phase of a task.
func (a *App) Show(ctx context.Context, phase artifact.Phase, full bool) (gateview.View, error) {
	task, status, err := run.ReadState(ctx, a.runner.Root, a.runner.Dir, "")
	if err != nil {
		return gateview.View{}, err
	}
	if _, err := a.ArtifactPath(phase); err != nil {
		return gateview.View{}, err
	}
	phaseStatus := findPhaseStatus(status, phase)
	in := gateview.Input{Dir: a.runner.Dir, Task: task, Documents: task.Documents}
	if full {
		return gateview.Full(in, phaseStatus), nil
	}
	return gateview.Show(in, phaseStatus), nil
}

// findPhaseStatus returns the status of the phase.
func findPhaseStatus(status pipeline.Status, phase artifact.Phase) pipeline.PhaseStatus {
	for _, phaseStatus := range status.Phases {
		if phaseStatus.Phase == phase {
			return phaseStatus
		}
	}
	return pipeline.PhaseStatus{Phase: phase, State: pipeline.StateNotStarted}
}
