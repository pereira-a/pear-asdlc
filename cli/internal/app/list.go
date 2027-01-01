package app

import (
	"cmp"
	"context"
	"errors"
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
)

// TaskGroup names the group of a task in the list.
type TaskGroup string

// The groups of the task list, in display order.
const (
	GroupNeedsYou TaskGroup = "Needs you"
	GroupFailed   TaskGroup = "Failed"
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
	Changed time.Time
}

// fileStamp is the size and modification time of one file.
type fileStamp struct {
	size    int64
	modTime time.Time
}

// listEntry is what the list remembers about one task folder.
type listEntry struct {
	files     map[string]fileStamp
	source    string
	branch    string
	loaded    bool
	task      artifact.Task
	title     string
	failFile  string
	failPhase artifact.Phase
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
		if err := l.refresh(dir); err != nil {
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

// refresh reads one task folder when its files changed.
func (l *TaskList) refresh(dir string) error {
	entry, ok := l.tasks[dir]
	source := ""
	if ok {
		source = entry.source
	}
	stamps := snapshot(dir, source)
	if ok && maps.Equal(stamps, entry.files) {
		return nil
	}
	if !isTask(dir, stamps) {
		delete(l.tasks, dir)
		return nil
	}
	if !ok {
		entry = &listEntry{}
	}
	entry.files = stamps
	l.tasks[dir] = entry
	if err := l.load(dir, entry); err != nil {
		delete(l.tasks, dir)
		return err
	}
	return nil
}

// load reads the artifacts of one task and records its source file.
func (l *TaskList) load(dir string, entry *listEntry) error {
	entry.loaded = false
	entry.task = artifact.Task{}
	entry.source = ""
	entry.branch = ""
	entry.failFile = ""
	entry.failPhase = ""
	task, err := artifact.Load(dir)
	if err != nil {
		return entry.setError(dir, err)
	}
	run.CompareSource(dir, l.root, &task)
	entry.loaded = true
	entry.task = task
	entry.title = documentTitle(task)
	if task.Implement != nil {
		entry.branch = task.Implement.Branch
	}
	if task.Ingest != nil {
		if path, problem := run.SourceFile(l.root, task.Ingest); problem == "" {
			entry.source = path
			if stamp, ok := statFile(path); ok {
				entry.files[path] = stamp
			}
		}
	}
	return nil
}

// setError records an unreadable task from an artifact Load error.
func (e *listEntry) setError(dir string, err error) error {
	fileErr, ok := errors.AsType[*artifact.FileError](err)
	if !ok {
		return err
	}
	e.failFile = fileErr.File
	e.failPhase = phaseOfFile(fileErr.File)
	e.title = readTitle(dir)
	return nil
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

// documentTitle returns the title of the ingest document, or an empty text.
func documentTitle(task artifact.Task) string {
	doc := task.Documents[artifact.PhaseIngest]
	if doc == nil {
		return ""
	}
	return doc.Title()
}

// readTitle reads the title of the ingest document of a task that failed to load.
func readTitle(dir string) string {
	docs, _ := artifact.ReadDocuments(dir)
	if doc := docs[artifact.PhaseIngest]; doc != nil {
		return doc.Title()
	}
	return ""
}

// snapshot records the size and time of the task files and the source file.
func snapshot(dir, source string) map[string]fileStamp {
	stamps := map[string]fileStamp{}
	for _, path := range taskPaths(dir) {
		if stamp, ok := statFile(path); ok {
			stamps[path] = stamp
		}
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

// isTask reports whether a folder has a spec or at least one artifact.
func isTask(dir string, stamps map[string]fileStamp) bool {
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
		Changed: newestChange(dir, entry.files),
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
	return s
}

// newestChange returns the newest modification time of the spec and the six artifacts.
func newestChange(dir string, files map[string]fileStamp) time.Time {
	var newest time.Time
	for _, path := range taskPaths(dir) {
		if stamp, ok := files[path]; ok && stamp.modTime.After(newest) {
			newest = stamp.modTime
		}
	}
	return newest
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
	case GroupReady:
		return 2
	default:
		return 3
	}
}
