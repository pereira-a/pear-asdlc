package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

// TaskGroup names the group of a task in the list.
type TaskGroup string

// The groups of the task list, in display order.
const (
	GroupNeedsYou TaskGroup = "Needs you"
	GroupFailed   TaskGroup = "Failed"
	GroupRunning  TaskGroup = "Running"
	GroupReady    TaskGroup = "Ready"
	GroupDone     TaskGroup = "Done"
)

// TaskSummary is one row of the task list.
type TaskSummary struct {
	ID      string
	Title   string
	Group   TaskGroup
	Phase   artifact.Phase
	Phases  []pipeline.PhaseStatus
	Gate    pipeline.GateKind
	Need    string
	Start   time.Time // start of the running session
	Changed time.Time
}

// fileStamp is the size and modification time of one file.
type fileStamp struct {
	size    int64
	modTime time.Time
}

// listEntry is what the list remembers about one task folder.
type listEntry struct {
	files           map[string]fileStamp
	source          string
	branch          string
	loaded          bool
	task            artifact.Task
	title           string
	failFile        string
	failPhase       artifact.Phase
	record          recordCache
	runStatus       RunStatus
	stale           bool
	completionTried bool
	completionStart time.Time
}

// TaskList reads the tasks of a project and remembers what it read.
type TaskList struct {
	root        string
	tasks       map[string]*listEntry
	commonDir   string
	branchFiles map[string]fileStamp
	branches    map[string]string
	branchesOK  bool
}

// NewTaskList returns a task list for the project at root.
func NewTaskList(root string) *TaskList {
	return &TaskList{root: root, tasks: map[string]*listEntry{}}
}

// Read returns the tasks of the project, sorted by group, newest change and ID.
// It reads only the tasks whose files changed since the last call, and calls
// git only when a branch file changed.
func (l *TaskList) Read(ctx context.Context) ([]TaskSummary, error) {
	dirs, err := artifact.TaskDirs(l.root)
	if err != nil {
		return nil, err
	}
	l.forgetMissing(dirs)
	for _, dir := range dirs {
		if err := l.refresh(ctx, dir); err != nil {
			return nil, err
		}
	}
	if err := l.refreshBranches(ctx); err != nil {
		return nil, err
	}
	return l.summaries(), nil
}

// forgetMissing removes the cached tasks whose folder no longer exists.
func (l *TaskList) forgetMissing(dirs []string) {
	present := make(map[string]bool, len(dirs))
	for _, dir := range dirs {
		present[dir] = true
	}
	for dir := range l.tasks {
		if !present[dir] {
			delete(l.tasks, dir)
		}
	}
}

// refresh reads one task folder when its files, run.json or lock changed.
func (l *TaskList) refresh(ctx context.Context, dir string) error {
	entry, ok := l.tasks[dir]
	source := ""
	if ok {
		source = entry.source
	}
	stamps := snapshot(dir, source)
	if !isTask(dir, stamps) {
		delete(l.tasks, dir)
		return nil
	}
	if !ok {
		entry = &listEntry{}
		l.tasks[dir] = entry
	}
	l.refreshRun(ctx, dir, entry, stamps)
	changed := !maps.Equal(stamps, entry.files)
	retryStale := entry.stale && !entry.runStatus.Running
	if !changed && !retryStale {
		return nil
	}
	entry.files = stamps
	if err := l.loadForRun(dir, entry); err != nil {
		delete(l.tasks, dir)
		return err
	}
	return nil
}

// refreshRun tests the lock and reads run.json when its size or time changed.
func (l *TaskList) refreshRun(ctx context.Context, dir string, entry *listEntry, stamps map[string]fileStamp) {
	held, err := runstate.Held(dir)
	if err != nil {
		held = false
	}
	state, exists := entry.record.read(dir, stamps)
	entry.runStatus = joinRun(dir, held, state, exists, stamps)
	if entry.runStatus.Interrupted && (!entry.completionTried || !entry.completionStart.Equal(state.StartedAt)) {
		entry.completionTried = true
		entry.completionStart = state.StartedAt
		l.completeInterrupted(ctx, dir)
	}
}

// completeInterrupted completes crashed sessions when it can take the lock
// without waiting. It runs only in Read, never in an update.
func (l *TaskList) completeInterrupted(ctx context.Context, dir string) {
	lock, err := runstate.TryAcquire(dir)
	if err != nil {
		return
	}
	defer func() { _ = lock.Release() }()
	_ = run.CompleteInterrupted(ctx, worktree.Folder(l.root, dir), dir)
}

// loadForRun reads the artifacts of one task and handles an unreadable file
// while the task runs.
func (l *TaskList) loadForRun(dir string, entry *listEntry) error {
	task, err := artifact.Load(dir)
	if err == nil {
		l.applyTask(dir, entry, task)
		entry.stale = false
		return nil
	}
	fileErr, ok := errors.AsType[*artifact.FileError](err)
	if !ok {
		return err
	}
	if entry.runStatus.Running {
		entry.stale = true
		if entry.loaded {
			return nil
		}
		l.applyTask(dir, entry, artifact.LoadPartial(dir))
		return nil
	}
	entry.loaded = false
	entry.task = artifact.Task{}
	entry.source = ""
	entry.branch = ""
	entry.failFile = fileErr.File
	entry.failPhase = phaseOfFile(fileErr.File)
	entry.title = readTitle(dir, filepath.Base(dir))
	entry.stale = false
	return nil
}

// applyTask stores one loaded task and records its source file.
func (l *TaskList) applyTask(dir string, entry *listEntry, task artifact.Task) {
	source := ""
	if task.Ingest != nil {
		if path, problem := run.SourceFile(l.root, task.Ingest); problem == "" {
			source = path
		}
	}
	if entry.source != "" && entry.source != source {
		delete(entry.files, entry.source)
	}
	if source != "" && source != entry.source {
		if stamp, ok := statFile(source); ok {
			entry.files[source] = stamp
		}
	}
	run.CompareSource(dir, l.root, &task)
	entry.loaded = true
	entry.task = task
	entry.failFile = ""
	entry.failPhase = ""
	entry.source = source
	entry.branch = ""
	id := filepath.Base(dir)
	entry.title = documentTitle(task, id)
	if task.Implement != nil {
		entry.branch = task.Implement.Branch
	}
}

// phaseOfFile returns the phase of an artifact file name.
func phaseOfFile(file string) artifact.Phase {
	name, ok := strings.CutSuffix(file, ".md")
	if !ok {
		return ""
	}
	phase, err := artifact.ParsePhase(name)
	if err != nil {
		return ""
	}
	return phase
}

// documentTitle returns the title of the ingest document, or the task ID when
// ingest.md does not exist.
func documentTitle(task artifact.Task, id string) string {
	doc := task.Documents[artifact.PhaseIngest]
	if doc == nil || !doc.Exists() {
		return id
	}
	return doc.Title()
}

// readTitle reads the title of the ingest document of a task that failed to load.
func readTitle(dir, id string) string {
	docs, _ := artifact.ReadDocuments(dir)
	if doc := docs[artifact.PhaseIngest]; doc != nil && doc.Exists() {
		return doc.Title()
	}
	return id
}

// snapshot records the size and time of the task files and the source file.
func snapshot(dir, source string) map[string]fileStamp {
	stamps := map[string]fileStamp{}
	for _, path := range taskPaths(dir) {
		if stamp, ok := statFile(path); ok {
			stamps[path] = stamp
		}
	}
	if stamp, ok := statFile(runstate.StatePath(dir)); ok {
		stamps[runstate.StatePath(dir)] = stamp
	}
	if source != "" {
		if stamp, ok := statFile(source); ok {
			stamps[source] = stamp
		}
	}
	return stamps
}

// taskPaths returns the spec and the six artifact paths of a task folder.
func taskPaths(dir string) []string {
	paths := []string{filepath.Join(dir, "spec.md")}
	for _, phase := range artifact.Phases() {
		paths = append(paths, filepath.Join(dir, phase.File()))
	}
	return paths
}

// statFile returns the stamp of a file. A file that does not exist is left out.
// A file that cannot be read gets size -1, so it counts as changed when it works.
func statFile(path string) (fileStamp, bool) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileStamp{}, false
	}
	if err != nil {
		return fileStamp{size: -1}, true
	}
	return fileStamp{size: info.Size(), modTime: info.ModTime()}, true
}

// isTask reports whether a folder has a spec, an artifact or a run record.
func isTask(dir string, stamps map[string]fileStamp) bool {
	if _, ok := stamps[runstate.StatePath(dir)]; ok {
		return true
	}
	if _, ok := stamps[filepath.Join(dir, "spec.md")]; ok {
		return true
	}
	for _, phase := range artifact.Phases() {
		if _, ok := stamps[filepath.Join(dir, phase.File())]; ok {
			return true
		}
	}
	return false
}

// refreshBranches calls git for all branches when a branch file changed.
func (l *TaskList) refreshBranches(ctx context.Context) error {
	branches := l.taskBranches()
	if len(branches) == 0 {
		l.branchFiles = nil
		l.branches = nil
		l.branchesOK = false
		return nil
	}
	if l.commonDir == "" {
		common, err := git.CommonDir(ctx, l.root)
		if err != nil {
			return err
		}
		l.commonDir = common
	}
	stamps := branchStamps(l.commonDir, branches)
	if l.branchesOK && maps.Equal(stamps, l.branchFiles) {
		return nil
	}
	result, err := git.Branches(ctx, l.root)
	if err != nil {
		return err
	}
	l.branches = result
	l.branchFiles = stamps
	l.branchesOK = true
	return nil
}

// taskBranches returns the sorted branch names of the loaded tasks.
func (l *TaskList) taskBranches() []string {
	var branches []string
	for _, entry := range l.tasks {
		if entry.branch != "" {
			branches = append(branches, entry.branch)
		}
	}
	slices.Sort(branches)
	return slices.Compact(branches)
}

// branchStamps records the branch files of the tasks and the common git files.
func branchStamps(common string, branches []string) map[string]fileStamp {
	stamps := map[string]fileStamp{}
	paths := []string{
		filepath.Join(common, "packed-refs"),
		filepath.Join(common, "reftable", "tables.list"),
	}
	for _, branch := range branches {
		paths = append(paths, filepath.Join(common, "refs", "heads", filepath.FromSlash(branch)))
	}
	for _, path := range paths {
		if stamp, ok := statFile(path); ok {
			stamps[path] = stamp
		}
	}
	return stamps
}

// summaries builds and sorts the rows of the task list.
func (l *TaskList) summaries() []TaskSummary {
	result := make([]TaskSummary, 0, len(l.tasks))
	for dir, entry := range l.tasks {
		result = append(result, l.summary(dir, entry))
	}
	slices.SortFunc(result, compareSummaries)
	return result
}

// summary builds one row of the task list.
func (l *TaskList) summary(dir string, entry *listEntry) TaskSummary {
	s := TaskSummary{
		ID:      filepath.Base(dir),
		Title:   entry.title,
		Changed: newestChange(dir, entry.files, entry.record.state, entry.record.exists),
	}
	if !entry.loaded {
		s.Group = GroupFailed
		s.Phase = entry.failPhase
		s.Need = "cannot read " + entry.failFile
		return s
	}
	tip := ""
	if entry.branch != "" {
		tip = l.branches[entry.branch]
	}
	status := pipeline.Evaluate(entry.task, tip)
	s.Phase = status.Next.Phase
	s.Phases = status.Phases
	s.Gate = status.Next.Gate
	s.Group, s.Need = classify(entry.task, status)
	applyRunStatus(&s, entry.runStatus)
	return s
}

// applyRunStatus puts a running or failed session over the state of the artifacts.
func applyRunStatus(s *TaskSummary, run RunStatus) {
	switch {
	case run.Running:
		s.Group = GroupRunning
		s.Gate = ""
		s.Start = run.Since
		s.Phase = ""
		switch {
		case run.HasPhase:
			s.Phase = run.Phase
			s.Need = string(run.Phase)
			setPhaseState(s.Phases, run.Phase, pipeline.StateRunning)
		case run.Preparing:
			s.Need = preparingLabel
		case run.Starting:
			s.Need = startingLabel
		default:
			s.Need = "running"
		}
	case run.Failed:
		s.Group = GroupFailed
		s.Need = failedNeed(run)
		if run.HasPhase {
			s.Phase = run.Phase
			setPhaseState(s.Phases, run.Phase, pipeline.StateFailed)
		}
	}
}

// failedNeed returns the need text of a failed session.
func failedNeed(run RunStatus) string {
	prefix := "failed"
	if run.HasPhase {
		prefix = string(run.Phase) + " failed"
	}
	if run.Reason == "" {
		return prefix
	}
	return fmt.Sprintf("%s: %s", prefix, run.Reason)
}

// setPhaseState changes the state of one phase in a list of phase states.
func setPhaseState(phases []pipeline.PhaseStatus, phase artifact.Phase, state pipeline.State) {
	for i := range phases {
		if phases[i].Phase == phase {
			phases[i].State = state
			return
		}
	}
}

// newestChange returns the newest modification time of the task files and the
// start and end of its last session.
func newestChange(dir string, files map[string]fileStamp, state runstate.State, exists bool) time.Time {
	var newest time.Time
	hasFiles := false
	for _, path := range taskPaths(dir) {
		if stamp, ok := files[path]; ok {
			hasFiles = true
			if stamp.modTime.After(newest) {
				newest = stamp.modTime
			}
		}
	}
	if !exists {
		return newest
	}
	if !hasFiles {
		newest = later(newest, state.StartedAt)
		return later(newest, state.EndedAt)
	}
	if state.Phase != "" {
		newest = later(newest, state.StartedAt)
		return later(newest, state.EndedAt)
	}
	if state.Result == runstate.ResultFailed {
		return later(newest, state.EndedAt)
	}
	return newest
}

// later returns the later of two times.
func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// compareSummaries sorts by group, newest change first, then by ID.
func compareSummaries(a, b TaskSummary) int {
	if c := cmp.Compare(groupRank(a.Group), groupRank(b.Group)); c != 0 {
		return c
	}
	if !a.Changed.Equal(b.Changed) {
		if a.Changed.After(b.Changed) {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.ID, b.ID)
}

// groupRank returns the display order of a group.
func groupRank(group TaskGroup) int {
	switch group {
	case GroupNeedsYou:
		return 0
	case GroupFailed:
		return 1
	case GroupRunning:
		return 2
	case GroupReady:
		return 3
	default:
		return 4
	}
}
