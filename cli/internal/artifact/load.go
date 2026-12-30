package artifact

import (
	"errors"
	"fmt"
	"path/filepath"
)

// Load reads and validates the artifacts in a task folder.
// It uses the folder name as the task ID and returns an empty Task on a problem.
func Load(dir string) (Task, error) {
	taskID := filepath.Base(filepath.Clean(dir))
	docs, readErr := ReadDocuments(dir)
	task := Task{ID: taskID, Documents: docs}
	var errs []error
	if readErr != nil {
		errs = append(errs, readErr)
	}

	if v, err := parseDocument(docs[PhaseIngest], parseIngest); err != nil {
		errs = append(errs, err)
	} else {
		task.Ingest = v
	}
	if v, err := parseDocument(docs[PhaseResearch], parseResearch); err != nil {
		errs = append(errs, err)
	} else {
		task.Research = v
	}
	if v, err := parseDocument(docs[PhasePlan], parsePlan); err != nil {
		errs = append(errs, err)
	} else {
		task.Plan = v
	}
	if v, err := parseDocument(docs[PhaseImplement], parseImplement); err != nil {
		errs = append(errs, err)
	} else {
		task.Implement = v
	}
	if v, err := parseDocument(docs[PhaseVerify], parseVerify); err != nil {
		errs = append(errs, err)
	} else {
		task.Verify = v
	}
	if v, err := parseDocument(docs[PhasePR], parsePR); err != nil {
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

// parseDocument builds the typed artifact from a document that was already read.
// A missing file gives a nil artifact.
func parseDocument[T any](doc *Document, parse func(*fields) (*T, []error)) (*T, error) {
	if doc == nil || !doc.exists || doc.fields == nil {
		return nil, nil
	}
	value, errs := parse(doc.fields)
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
