// Package run holds the loop that runs the phases of a task and stops at each gate.
package run

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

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
	return evaluate(ctx, root, task)
}

// ReadSourceState loads the artifacts of a task, compares spec.md with the file
// at the source field of ingest.md, and evaluates the next action. The returned
// text says why the spec was not compared, or is empty when it was compared or
// there is no ingest.md.
func ReadSourceState(ctx context.Context, root, dir string) (artifact.Task, pipeline.Status, string, error) {
	task, err := artifact.Load(dir)
	if err != nil {
		return artifact.Task{}, pipeline.Status{}, "", err
	}
	notCompared := CompareSource(dir, root, &task)
	task, status, err := evaluate(ctx, root, task)
	if err != nil {
		return artifact.Task{}, pipeline.Status{}, "", err
	}
	return task, status, notCompared, nil
}

// SourceFile returns the path of the task spec named by ingest.md, or the text
// that says why the source is not a file path.
func SourceFile(root string, ingest *artifact.Ingest) (path, problem string) {
	if ingest == nil {
		return "", ""
	}
	source := ingest.Source
	if source == "" {
		return "", "ingest.md has no source"
	}
	path, ok := strings.CutPrefix(source, "file:")
	if !ok || path == "" {
		return "", fmt.Sprintf("the source %q is not a file", source)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return path, ""
}

// CompareSource compares spec.md with the file at the source of ingest.md.
// It returns the text that says why the spec was not compared.
func CompareSource(dir, root string, task *artifact.Task) string {
	if task.Ingest == nil {
		return ""
	}
	path, problem := SourceFile(root, task.Ingest)
	if problem != "" {
		return problem
	}
	changed, err := artifact.SpecChanged(dir, path)
	if err != nil {
		return err.Error()
	}
	task.SpecChanged = changed
	return ""
}

// PrepareFeedback checks the skills and reads the state while holding the lock
// and the record, as for a gate. When nothing fails, the old record comes back.
func (r *Runner) PrepareFeedback(ctx context.Context) (artifact.Task, error) {
	var task artifact.Task
	err := r.work(ctx, func(ctx context.Context) error {
		if err := r.CheckSkills(ctx); err != nil {
			return err
		}
		var err error
		task, _, err = ReadState(ctx, r.Root, r.Dir, r.Spec)
		return err
	})
	if err != nil {
		return artifact.Task{}, err
	}
	return task, nil
}

// Evaluate returns the status of task with the tip of its task branch.
func Evaluate(ctx context.Context, root string, task artifact.Task) (pipeline.Status, error) {
	_, status, err := evaluate(ctx, root, task)
	return status, err
}

// evaluate looks up the branch tip and evaluates the next action of a task.
func evaluate(ctx context.Context, root string, task artifact.Task) (artifact.Task, pipeline.Status, error) {
	branchTip := ""
	var err error
	if task.Implement != nil {
		branchTip, err = git.BranchTip(ctx, root, task.Implement.Branch)
		if err != nil {
			return artifact.Task{}, pipeline.Status{}, err
		}
	}
	return task, pipeline.Evaluate(task, branchTip), nil
}
