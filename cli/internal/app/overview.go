package app

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/outline"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

// Overview is the data of the overview screen of one task.
type Overview struct {
	ID          string
	Title       string
	State       string
	Detail      string
	NeedTitle   string
	Notice      string
	NotCompared string
	Link        string
	Broken      string
	Log         string
	Interrupted bool

	Symbol  pipeline.State
	Gate    pipeline.GateKind
	Current artifact.Phase

	Choices   []string
	Needs     []NeedItem
	NeedTotal int
	More      int

	Phases   []PhaseResult
	Pages    []PhasePage
	Changes  Changes
	Worktree Worktree
	Spec     Spec
}

// NeedItem is one item of the What needs you list.
type NeedItem struct {
	ID      string
	Text    string
	Problem bool
	Phase   artifact.Phase // the phase whose page holds the item
	Lookup  string         // the ID without remark, or the first cell of a failed command
}

// PhaseResult is the state of one phase and its result in a few words.
type PhaseResult struct {
	pipeline.PhaseStatus
	Result string
}

// Changes is the branch, commits and diff size of a task.
type Changes struct {
	Branch      string
	Base        string
	Missing     bool
	Commits     int
	Size        git.DiffSize
	PullRequest bool
	Problem     string
}

// Worktree is the worktree folder of a task.
type Worktree struct {
	Path string // absolute path of the folder, or empty when there is none
	Name string // path to show, with the home folder shortened to ~
}

// Spec is the spec file of a task.
type Spec struct {
	Path    string
	Name    string
	Text    string
	Problem string
	Copy    bool
}

// OverviewReader reads the overview of one task and remembers what it read.
type OverviewReader struct {
	root   string
	taskID string

	last          Overview
	loaded        bool
	task          artifact.Task
	status        pipeline.Status
	notCompared   string
	files         map[string]fileStamp
	source        string
	branches      []string
	branchFiles   map[string]fileStamp
	commonDir     string
	record        recordCache
	runStatus     RunStatus
	lastRunStatus RunStatus
	worktree      string
}

// NewOverviewReader returns a reader for the overview of one task.
func NewOverviewReader(root, taskID string) *OverviewReader {
	return &OverviewReader{root: root, taskID: taskID}
}

// forget drops everything the reader remembered about the task.
func (r *OverviewReader) forget() {
	r.last = Overview{}
	r.loaded = false
	r.task = artifact.Task{}
	r.status = pipeline.Status{}
	r.notCompared = ""
	r.files = nil
	r.source = ""
	r.branches = nil
	r.branchFiles = nil
	r.commonDir = ""
	r.worktree = ""
}

// resetRun drops the remembered lock and run.json state.
func (r *OverviewReader) resetRun() {
	r.record.reset()
	r.runStatus = RunStatus{}
	r.lastRunStatus = RunStatus{}
}

// Read returns the overview of the task. It reads the files and calls git only
// when a file or a branch changed.
func (r *OverviewReader) Read(ctx context.Context) (Overview, error) {
	dir, err := artifact.TaskDir(r.root, r.taskID)
	if err != nil {
		r.forget()
		r.resetRun()
		return Overview{}, err
	}
	held, err := runstate.Held(dir)
	if err != nil {
		held = false
	}
	stamps := snapshot(dir, r.source)
	r.refreshRun(dir, held, stamps)
	wt := readWorktree(r.root, dir).Path
	if r.loaded && r.sameInputs(stamps) && r.runStatus == r.lastRunStatus && r.worktree == wt {
		return r.last, nil
	}
	r.files = maps.Clone(stamps)
	if err := r.recordFiles(ctx, dir); err != nil {
		r.forget()
		return Overview{}, err
	}
	r.runStatus = joinRun(dir, held, r.record.state, r.record.exists, r.files)
	task, status, notCompared, err := run.ReadSourceState(ctx, r.root, dir)
	if err != nil {
		if fileErrs := artifact.FileErrors(err); len(fileErrs) > 0 {
			return r.handleFileError(ctx, dir, fileErrs)
		}
		r.forget()
		return Overview{}, err
	}
	return r.finishBuild(ctx, dir, task, status, notCompared)
}

// refreshRun tests the lock and reads run.json when its size or time changed.
func (r *OverviewReader) refreshRun(dir string, held bool, stamps map[string]fileStamp) {
	state, exists := r.record.read(dir, stamps)
	r.runStatus = joinRun(dir, held, state, exists, stamps)
}

// sameInputs reports whether the task files and branch files did not change.
func (r *OverviewReader) sameInputs(stamps map[string]fileStamp) bool {
	if !maps.Equal(stamps, r.files) {
		return false
	}
	var branch map[string]fileStamp
	if r.commonDir != "" && len(r.branches) > 0 {
		branch = branchStamps(r.commonDir, r.branches)
	}
	return maps.Equal(branch, r.branchFiles)
}

// recordFiles records the source file and the branch files before the task is loaded.
func (r *OverviewReader) recordFiles(ctx context.Context, dir string) error {
	task, err := artifact.Load(dir)
	if err != nil {
		if !r.loaded {
			r.source = ""
			r.branches = nil
			r.branchFiles = nil
		}
		return nil
	}
	return r.saveTaskFiles(ctx, task)
}

// saveTaskFiles records the source and branch of a loaded task.
func (r *OverviewReader) saveTaskFiles(ctx context.Context, task artifact.Task) error {
	source := ""
	if src := ingestSource(task.Documents); src != "" {
		if path, problem := run.SourceFile(r.root, &artifact.Ingest{Source: src}); problem == "" {
			source = path
		}
	}
	oldSource := r.source
	if oldSource != "" && oldSource != source {
		delete(r.files, oldSource)
	}
	if source != "" {
		if _, ok := r.files[source]; !ok {
			if stamp, ok := statFile(source); ok {
				r.files[source] = stamp
			}
		}
	}
	branches := taskBranches(task)
	if len(branches) > 0 && r.commonDir == "" {
		common, err := git.CommonDir(ctx, r.root)
		if err != nil {
			return err
		}
		r.commonDir = common
	}
	r.source = source
	r.branches = branches
	if len(branches) == 0 {
		r.branchFiles = nil
		return nil
	}
	r.branchFiles = branchStamps(r.commonDir, branches)
	return nil
}

// handleFileError keeps the last readable task while the run is active.
func (r *OverviewReader) handleFileError(ctx context.Context, dir string, fileErrs []*artifact.FileError) (Overview, error) {
	if !r.runStatus.Running {
		r.forget()
		return r.brokenOverview(dir, fileErrs), nil
	}
	if r.loaded {
		var branch map[string]fileStamp
		if len(r.branches) > 0 {
			branch = branchStamps(r.commonDir, r.branches)
		}
		ov := r.buildOverview(ctx, dir, r.task, r.status, r.notCompared)
		r.last = ov
		r.lastRunStatus = r.runStatus
		r.branchFiles = branch
		return ov, nil
	}
	task := artifact.LoadPartial(dir)
	if err := r.saveTaskFiles(ctx, task); err != nil {
		r.forget()
		return Overview{}, err
	}
	notCompared := run.CompareSource(dir, r.root, &task)
	status, err := run.Evaluate(ctx, r.root, task)
	if err != nil {
		r.forget()
		return Overview{}, err
	}
	ov := r.buildOverview(ctx, dir, task, status, notCompared)
	r.task = task
	r.status = status
	r.notCompared = notCompared
	r.last = ov
	r.loaded = true
	r.lastRunStatus = r.runStatus
	return ov, nil
}

// finishBuild stores a new overview of the task.
func (r *OverviewReader) finishBuild(ctx context.Context, dir string, task artifact.Task, status pipeline.Status, notCompared string) (Overview, error) {
	ov := r.buildOverview(ctx, dir, task, status, notCompared)
	r.task = task
	r.status = status
	r.notCompared = notCompared
	if ov.Changes.Problem != "" {
		r.forget()
		return ov, nil
	}
	r.last = ov
	r.loaded = true
	r.lastRunStatus = r.runStatus
	return ov, nil
}

// buildOverview builds the overview of a loaded task and applies the run state.
func (r *OverviewReader) buildOverview(ctx context.Context, dir string, task artifact.Task, status pipeline.Status, notCompared string) Overview {
	commits, changes := readChanges(ctx, r.root, task)
	action := status.Next
	outlines := readOutlines(task.Documents)
	phases := phaseResults(task, status, outlines)
	ov := Overview{
		ID:          r.taskID,
		Title:       documentTitle(task, r.taskID),
		NotCompared: notCompared,
		Broken:      "",
		Symbol:      pipeline.StateNotStarted,
		Gate:        action.Gate,
		Choices:     choiceLabels(action),
		Phases:      phases,
		Changes:     changes,
		Worktree:    readWorktree(r.root, dir),
		Spec:        readSpec(r.root, dir, task.Documents, r.runStatus.Spec),
		Notice:      specNotice(task, status),
		Link:        overviewLink(task),
	}
	var totalText string
	if action.Kind == pipeline.ActionAsk {
		view := gateview.Build(gateview.Input{
			Dir: dir, Task: task, Action: action,
			Documents: task.Documents, Commits: commits,
		})
		ov.Needs, ov.NeedTitle, ov.NeedTotal, ov.More, totalText = buildNeeds(view, gatePhase(action))
		ov.State = totalText
	} else {
		ov.NeedTitle = ""
	}
	ov.State, ov.Symbol = overviewState(task, status, ov.State)
	ov.Detail = overviewDetail(phases, action)
	ov.Current = overviewCurrent(action)
	r.applyRunStatus(&ov, task, status, outlines)
	ov.Pages = phasePages(pageInput{
		dir: dir, task: task, ov: ov, run: r.runStatus, action: action,
		outlines: outlines, totalText: totalText, commits: commits,
	})
	r.worktree = ov.Worktree.Path
	return ov
}

// applyRunStatus puts a running, failed or interrupted session over the
// state that the artifacts give.
func (r *OverviewReader) applyRunStatus(ov *Overview, task artifact.Task, status pipeline.Status, outlines map[artifact.Phase]outline.Outline) {
	run := r.runStatus
	switch {
	case run.Running:
		ov.Gate = ""
		ov.Choices = nil
		ov.Needs = nil
		ov.NeedTitle = ""
		ov.NeedTotal = 0
		ov.More = 0
		ov.Detail = ""
		ov.Symbol = pipeline.StateRunning
		switch {
		case run.Preparing:
			ov.State = preparingLabel
		case run.Starting:
			ov.State = startingLabel
		case run.HasPhase:
			ov.State = string(run.Phase) + " running"
			ov.Current = run.Phase
			setOverviewPhase(ov.Phases, task, status, outlines, run.Phase, pipeline.StateRunning)
			if run.Phase == artifact.PhaseImplement && task.Implement != nil && task.Implement.StepsTotal > 0 {
				ov.Detail = fmt.Sprintf("%d of %d steps", task.Implement.StepsDone, task.Implement.StepsTotal)
			}
		default:
			ov.State = "running"
		}
	case run.Failed:
		ov.Symbol = pipeline.StateFailed
		if run.HasPhase {
			ov.State = failedState(run.Phase, true, run.Reason)
			ov.Current = run.Phase
			setOverviewPhase(ov.Phases, task, status, outlines, run.Phase, pipeline.StateFailed)
		} else {
			ov.State = failedState("", false, run.Reason)
		}
		if run.Log != "" {
			ov.Log = filepath.ToSlash(filepath.Join(".agents", "work", r.taskID, run.Log))
		}
	case run.Interrupted:
		ov.Interrupted = true
	}
}

// failedState returns the state line of a failed session.
func failedState(phase artifact.Phase, hasPhase bool, reason string) string {
	text := "failed"
	if hasPhase {
		text = string(phase) + " failed"
	}
	if reason == "" {
		return text
	}
	return text + ": " + reason
}

// setOverviewPhase changes the state and result of one phase in the overview.
func setOverviewPhase(phases []PhaseResult, task artifact.Task, status pipeline.Status,
	outlines map[artifact.Phase]outline.Outline, phase artifact.Phase, state pipeline.State) {
	for i := range phases {
		if phases[i].Phase == phase {
			ps := phases[i].PhaseStatus
			ps.State = state
			phases[i].PhaseStatus = ps
			phases[i].Result = phaseResultText(task, status, ps, outlines)
			return
		}
	}
}

// taskBranches returns the task branch and the base branch, sorted and unique.
func taskBranches(task artifact.Task) []string {
	var branches []string
	if task.Implement != nil {
		if task.Implement.Branch != "" {
			branches = append(branches, task.Implement.Branch)
		}
		if task.Implement.BaseBranch != "" {
			branches = append(branches, task.Implement.BaseBranch)
		}
	}
	if task.PR != nil && task.PR.Base != "" {
		branches = append(branches, task.PR.Base)
	}
	slices.Sort(branches)
	return slices.Compact(branches)
}

// readWorktree returns the existing worktree folder of a task, or an empty
// Worktree when there is no folder.
func readWorktree(root, dir string) Worktree {
	path := worktree.Existing(root, dir)
	if path == "" {
		return Worktree{}
	}
	return Worktree{Path: path, Name: worktree.DisplayPath(path)}
}

// brokenOverview returns the overview of a task with an unreadable artifact.
func (r *OverviewReader) brokenOverview(dir string, fileErrs []*artifact.FileError) Overview {
	docs, _ := artifact.ReadDocuments(dir)
	fileErr := fileErrs[0]
	reason := brokenReason(fileErr.File, fileErr.Err)
	state := "cannot read " + fileErr.File
	if reason != "" {
		state += ": " + reason
	}
	return Overview{
		ID:     r.taskID,
		Title:  readTitle(dir, r.taskID),
		State:  state,
		Symbol: pipeline.StateFailed,
		Broken: fileErr.File,
		Spec:   readSpec(r.root, dir, docs, r.runStatus.Spec),
		Pages:  brokenPhasePages(dir, docs, fileErrs),
	}
}

// brokenReason returns the reason without the repeated file name on each line.
func brokenReason(file string, err error) string {
	if err == nil {
		return ""
	}
	var parts []string
	for line := range strings.SplitSeq(err.Error(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = strings.TrimPrefix(line, file+": ")
		line = strings.TrimPrefix(line, file+":")
		line = strings.TrimSpace(line)
		if line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, ", ")
}

// overviewState returns the state line and the symbol of the state.
func overviewState(task artifact.Task, status pipeline.Status, needsSuffix string) (string, pipeline.State) {
	next := status.Next
	state := ""
	symbol := pipeline.StateNotStarted
	switch next.Kind {
	case pipeline.ActionRun:
		state = "Ready. " + string(next.Phase) + " is next."
		symbol = pipeline.StateNotStarted
	case pipeline.ActionOpen:
		state = "Ready. pull request is next."
		symbol = pipeline.StateNotStarted
	case pipeline.ActionDone:
		state = "Done. The pull request is open."
		symbol = pipeline.StateDone
	case pipeline.ActionAsk:
		state, symbol = gateState(task, next)
	default:
		state = string(next.Kind)
	}
	if needsSuffix != "" {
		state += ", " + needsSuffix
	}
	return state, symbol
}

// gateState returns the state text and symbol of a gate.
func gateState(task artifact.Task, next pipeline.Action) (string, pipeline.State) {
	switch next.Gate {
	case pipeline.GateQuestions:
		return string(next.Phase) + " blocked", pipeline.StateNeedsReview
	case pipeline.GatePlanReview:
		return "plan needs your review", pipeline.StateNeedsReview
	case pipeline.GateFailed:
		return "implement failed", pipeline.StateFailed
	case pipeline.GateNoGo:
		return "verify gave NO_GO, back to " + string(next.Phase), pipeline.StateFailed
	case pipeline.GateRepeatedNoGo:
		return "verify gave NO_GO again", pipeline.StateFailed
	case pipeline.GateBranchMissing:
		return "branch missing", pipeline.StateNeedsReview
	case pipeline.GateFinalReview:
		verdict := ""
		if task.Verify != nil {
			verdict = string(task.Verify.Verdict)
		}
		if verdict == "" {
			return "verify needs your review", pipeline.StateNeedsReview
		}
		return "verify " + verdict + ", needs your review", pipeline.StateNeedsReview
	case pipeline.GatePRFailed:
		return "pr failed", pipeline.StateFailed
	case pipeline.GatePRReview:
		return "pr needs your approval", pipeline.StateNeedsReview
	case pipeline.GateOpenFailed:
		return "pull request not opened", pipeline.StateFailed
	default:
		return string(next.Gate), pipeline.StateNeedsReview
	}
}

// gatePhase returns the phase that the gate of an action is about.
func gatePhase(action pipeline.Action) artifact.Phase {
	if action.Gate == "" {
		return ""
	}
	switch action.Gate {
	case pipeline.GateQuestions:
		return action.Phase
	case pipeline.GatePlanReview:
		return artifact.PhasePlan
	case pipeline.GateFailed:
		return artifact.PhaseImplement
	case pipeline.GatePRFailed, pipeline.GatePRReview, pipeline.GateOpenFailed:
		return artifact.PhasePR
	default:
		return artifact.PhaseVerify
	}
}

// overviewDetail returns the result of the phase that the gate is about.
func overviewDetail(phases []PhaseResult, action pipeline.Action) string {
	phase := gatePhase(action)
	if phase == "" {
		return ""
	}
	for _, p := range phases {
		if p.Phase == phase {
			return p.Result
		}
	}
	return ""
}

// overviewCurrent returns the current phase of the overview.
func overviewCurrent(action pipeline.Action) artifact.Phase {
	if action.Gate == pipeline.GateFinalReview || action.Gate == pipeline.GateBranchMissing {
		return artifact.PhaseVerify
	}
	return action.Phase
}

// choiceLabels returns the labels of the gate choices.
func choiceLabels(action pipeline.Action) []string {
	choices := action.Choices()
	if len(choices) == 0 {
		return nil
	}
	labels := make([]string, 0, len(choices))
	for _, choice := range choices {
		labels = append(labels, choice.Label())
	}
	return labels
}

// overviewLink returns the pull request link when pr.md has one.
func overviewLink(task artifact.Task) string {
	if task.PR == nil {
		return ""
	}
	return task.PR.URL
}

// specNotice returns the notice when the spec changed.
func specNotice(task artifact.Task, status pipeline.Status) string {
	if !task.SpecChanged {
		return ""
	}
	var names []string
	for _, phase := range status.Phases {
		if phase.State == pipeline.StateOutOfDate {
			names = append(names, string(phase.Phase))
		}
	}
	if len(names) == 0 {
		return "The spec changed."
	}
	return "The spec changed. These phases run again: " + strings.Join(names, ", ") + "."
}

// ingestSource returns the source field of the ingest document.
func ingestSource(docs artifact.Documents) string {
	doc := docs[artifact.PhaseIngest]
	if doc == nil {
		return ""
	}
	for _, field := range doc.Fields() {
		if field.Name == "source" {
			return strings.TrimSpace(field.Value)
		}
	}
	return ""
}

// readSpec returns the task spec, the copy spec.md in the task folder, or the
// spec path of run.json when there is no other source.
func readSpec(root, dir string, docs artifact.Documents, runSpec string) Spec {
	if src := ingestSource(docs); src != "" {
		if path, problem := run.SourceFile(root, &artifact.Ingest{Source: src}); problem == "" {
			if data, err := os.ReadFile(path); err == nil {
				return Spec{
					Path: path,
					Name: displayPath(root, path),
					Text: string(data),
				}
			}
		}
	}
	copyPath := filepath.Join(dir, "spec.md")
	data, err := os.ReadFile(copyPath)
	if err == nil {
		return Spec{
			Path: copyPath,
			Name: displayPath(root, copyPath),
			Text: string(data),
			Copy: true,
		}
	}
	if runSpec != "" {
		if data, readErr := os.ReadFile(runSpec); readErr == nil {
			return Spec{
				Path: runSpec,
				Name: displayPath(root, runSpec),
				Text: string(data),
			}
		}
	}
	return Spec{Copy: true, Problem: err.Error()}
}

// displayPath returns the path relative to root when it is inside root.
func displayPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err == nil && rel != "." && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel) {
		return filepath.ToSlash(rel)
	}
	return path
}
