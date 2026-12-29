package run

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/editor"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// Show builds the view of one phase of a task.
func Show(ctx context.Context, root, dir string, phase artifact.Phase, full bool) (gateview.View, error) {
	task, status, err := ReadState(ctx, root, dir, "")
	if err != nil {
		return gateview.View{}, err
	}
	path := filepath.Join(dir, string(phase)+".md")
	if err := checkArtifact(path); err != nil {
		return gateview.View{}, err
	}
	docs, err := artifact.ReadDocuments(dir)
	if err != nil {
		return gateview.View{}, err
	}
	phaseStatus := findPhaseStatus(status, phase)
	in := gateview.Input{Dir: dir, Task: task, Documents: docs}
	if full {
		return gateview.Full(in, phaseStatus), nil
	}
	return gateview.Show(in, phaseStatus), nil
}

// OpenArtifact opens the artifact of one phase in the editor.
func OpenArtifact(ctx context.Context, dir string, phase artifact.Phase) error {
	path := filepath.Join(dir, string(phase)+".md")
	if err := checkArtifact(path); err != nil {
		return err
	}
	return editor.Open(ctx, path)
}

// checkArtifact checks that the artifact file exists.
func checkArtifact(path string) error {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s does not exist", path)
	} else if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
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
