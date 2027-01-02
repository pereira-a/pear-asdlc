package artifact

import (
	"errors"
	"fmt"
	"path/filepath"
)

// FileError is an artifact error with the file it is about.
type FileError struct {
	File string
	Err  error
}

// Error returns the text of the wrapped error.
func (e *FileError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error.
func (e *FileError) Unwrap() error { return e.Err }

// FileErrors returns every FileError that err contains.
func FileErrors(err error) []*FileError {
	var out []*FileError
	var walk func(error)
	walk = func(e error) {
		if e == nil {
			return
		}
		if fileErr, ok := e.(*FileError); ok {
			out = append(out, fileErr)
			return
		}
		switch joined := e.(type) {
		case interface{ Unwrap() []error }:
			for _, child := range joined.Unwrap() {
				walk(child)
			}
		case interface{ Unwrap() error }:
			walk(joined.Unwrap())
		}
	}
	walk(err)
	return out
}

// Load reads and validates the artifacts in a task folder.
// It uses the folder name as the task ID and returns an empty Task on a problem.
func Load(dir string) (Task, error) {
	docs, readErr := ReadDocuments(dir)
	ingest, ingestErr := parseDocument(docs[PhaseIngest], parseIngest)
	research, researchErr := parseDocument(docs[PhaseResearch], parseResearch)
	plan, planErr := parseDocument(docs[PhasePlan], parsePlan)
	implement, implementErr := parseDocument(docs[PhaseImplement], parseImplement)
	verify, verifyErr := parseDocument(docs[PhaseVerify], parseVerify)
	pr, prErr := parseDocument(docs[PhasePR], parsePR)
	if err := errors.Join(readErr, ingestErr, researchErr, planErr, implementErr, verifyErr, prErr); err != nil {
		return Task{}, err
	}
	task := Task{
		ID: filepath.Base(filepath.Clean(dir)), Documents: docs,
		Ingest: ingest, Research: research, Plan: plan,
		Implement: implement, Verify: verify, PR: pr,
	}
	if err := errors.Join(compareVersions(&task)...); err != nil {
		return Task{}, err
	}
	return task, nil
}

// LoadPartial reads the artifacts in a task folder and leaves out the files
// that have an error, so that a running task can still show the rest.
func LoadPartial(dir string) Task {
	task, err := Load(dir)
	if err == nil {
		return task
	}
	broken := map[string]bool{}
	for _, fileErr := range FileErrors(err) {
		broken[fileErr.File] = true
	}
	docs, _ := ReadDocuments(dir)
	for _, phase := range Phases() {
		if broken[phase.File()] {
			docs[phase] = &Document{phase: phase, file: phase.File()}
		}
	}
	task = Task{ID: filepath.Base(filepath.Clean(dir)), Documents: docs}
	if ingest, err := parseDocument(docs[PhaseIngest], parseIngest); err == nil {
		task.Ingest = ingest
	}
	if research, err := parseDocument(docs[PhaseResearch], parseResearch); err == nil {
		task.Research = research
	}
	if plan, err := parseDocument(docs[PhasePlan], parsePlan); err == nil {
		task.Plan = plan
	}
	if implement, err := parseDocument(docs[PhaseImplement], parseImplement); err == nil {
		task.Implement = implement
	}
	if verify, err := parseDocument(docs[PhaseVerify], parseVerify); err == nil {
		task.Verify = verify
	}
	if pr, err := parseDocument(docs[PhasePR], parsePR); err == nil {
		task.PR = pr
	}
	return task
}

// parseDocument builds the typed artifact from a document that was already read.
// A missing file gives a nil artifact.
func parseDocument[T any](doc *Document, parse func(*fields) (*T, []error)) (*T, error) {
	if doc == nil || !doc.exists || doc.fields == nil {
		return nil, nil
	}
	value, errs := parse(doc.fields)
	if len(errs) > 0 {
		return nil, &FileError{File: doc.file, Err: errors.Join(errs...)}
	}
	return value, nil
}

// compareVersions checks that no artifact is based on a newer version of its input.
func compareVersions(task *Task) []error {
	var errs []error
	check := func(file, field string, value, current int, inputFile string) {
		if value > current {
			errs = append(errs, &FileError{File: file, Err: fmt.Errorf("%s: field %q: value %d is newer than version %d of %s", file, field, value, current, inputFile)})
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
		errs = append(errs, &FileError{File: "pr.md", Err: fmt.Errorf("%s: field %q: value %q, want %q", "pr.md", "head", task.PR.Head, task.Implement.Branch)})
	}
	return errs
}
