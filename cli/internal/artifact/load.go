package artifact

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Load reads and validates the artifacts in a task folder.
// It uses the folder name as the task ID and returns an empty Task on a problem.
func Load(dir string) (Task, error) {
	taskID := filepath.Base(filepath.Clean(dir))
	task := Task{ID: taskID}
	var errs []error

	if v, err := loadArtifact(dir, taskID, "ingest", parseIngest); err != nil {
		errs = append(errs, err)
	} else {
		task.Ingest = v
	}
	if v, err := loadArtifact(dir, taskID, "research", parseResearch); err != nil {
		errs = append(errs, err)
	} else {
		task.Research = v
	}
	if v, err := loadArtifact(dir, taskID, "plan", parsePlan); err != nil {
		errs = append(errs, err)
	} else {
		task.Plan = v
	}
	if v, err := loadArtifact(dir, taskID, "implement", parseImplement); err != nil {
		errs = append(errs, err)
	} else {
		task.Implement = v
	}
	if v, err := loadArtifact(dir, taskID, "verify", parseVerify); err != nil {
		errs = append(errs, err)
	} else {
		task.Verify = v
	}
	if v, err := loadArtifact(dir, taskID, "pr", parsePR); err != nil {
		errs = append(errs, err)
	} else {
		task.PR = v
	}

	if len(errs) > 0 {
		return Task{}, errors.Join(errs...)
	}
	if errs := compareVersions(&task); len(errs) > 0 {
		return Task{}, errors.Join(errs...)
	}
	return task, nil
}

// loadArtifact reads and parses one artifact file. A missing file gives a nil artifact.
func loadArtifact[T any](dir, taskID, phase string, parse func(*fields) (*T, []error)) (*T, error) {
	file := phase + ".md"
	path := filepath.Join(dir, file)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	f, err := newFields(file, taskID, phase, data)
	if err != nil {
		return nil, err
	}
	value, errs := parse(f)
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return value, nil
}

// compareVersions checks that no artifact is based on a newer version of its input.
func compareVersions(task *Task) []error {
	var errs []error
	check := func(file, field string, value, current int, inputFile string) {
		if value > current {
			errs = append(errs, fmt.Errorf("%s: field %q: value %d is newer than version %d of %s", file, field, value, current, inputFile))
		}
	}
	if task.Research != nil && task.Ingest != nil {
		check("research.md", "based_on_ingest_version", task.Research.BasedOnIngest, task.Ingest.Version, "ingest.md")
	}
	if task.Plan != nil {
		if task.Ingest != nil {
			check("plan.md", "based_on_ingest_version", task.Plan.BasedOnIngest, task.Ingest.Version, "ingest.md")
		}
		if task.Research != nil {
			check("plan.md", "based_on_research_version", task.Plan.BasedOnResearch, task.Research.Version, "research.md")
		}
	}
	if task.Implement != nil && task.Plan != nil {
		check("implement.md", "based_on_plan_version", task.Implement.BasedOnPlan, task.Plan.Version, "plan.md")
	}
	if task.Verify != nil {
		if task.Plan != nil {
			check("verify.md", "based_on_plan_version", task.Verify.BasedOnPlan, task.Plan.Version, "plan.md")
		}
		if task.Implement != nil {
			check("verify.md", "based_on_implement_version", task.Verify.BasedOnImplement, task.Implement.Version, "implement.md")
		}
	}
	if task.PR != nil && task.Verify != nil {
		check("pr.md", "based_on_verify_version", task.PR.BasedOnVerify, task.Verify.Version, "verify.md")
	}
	if task.PR != nil && task.PR.HeadCommit != "" && task.Implement != nil && task.PR.Head != task.Implement.Branch {
		errs = append(errs, fmt.Errorf("%s: field %q: value %q, want %q", "pr.md", "head", task.PR.Head, task.Implement.Branch))
	}
	return errs
}
