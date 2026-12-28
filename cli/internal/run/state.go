// Package run holds the loop that runs the phases of a task and stops at each gate.
package run

import (
	"context"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// ReadState loads the artifacts of a task and evaluates its next action.
// When spec is not empty, it compares spec.md with the file at spec.
func ReadState(ctx context.Context, root, dir, spec string) (artifact.Task, pipeline.Status, error) {
	task, err := artifact.Load(dir)
	if err != nil {
		return artifact.Task{}, pipeline.Status{}, err
	}
	if spec != "" {
		changed, err := artifact.SpecChanged(dir, spec)
		if err != nil {
			return artifact.Task{}, pipeline.Status{}, err
		}
		task.SpecChanged = changed
	}
	branchTip := ""
	if task.Implement != nil {
		branchTip, err = git.BranchTip(ctx, root, task.Implement.Branch)
		if err != nil {
			return artifact.Task{}, pipeline.Status{}, err
		}
	}
	return task, pipeline.Evaluate(task, branchTip), nil
}
