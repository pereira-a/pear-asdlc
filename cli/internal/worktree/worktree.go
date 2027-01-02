// Package worktree makes and prepares the git worktree of a task.
package worktree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/atomicfile"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

// FileName is the name of the worktree record in a task folder.
const FileName = "worktree.json"

// taskIDPattern is the allowed form of a task ID.
var taskIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// messageError is an error whose text pear shows as it is.
type messageError string

func (e messageError) Error() string { return string(e) }

// RunHintError is an error whose text already tells the user how to run pear.
type RunHintError struct{ message string }

func (e *RunHintError) Error() string { return e.message }

// Info is the content of worktree.json.
type Info struct {
	Path        string    `json:"path"`
	StartBranch string    `json:"start_branch,omitempty"`
	StartCommit string    `json:"start_commit"`
	ReadyAt     time.Time `json:"ready_at,omitzero"`
}

// InfoPath returns the path of worktree.json in a task folder.
func InfoPath(dir string) string { return filepath.Join(dir, FileName) }

// Read returns the worktree record of a task folder. A missing file gives
// false and no error.
func Read(dir string) (Info, bool, error) {
	path := InfoPath(dir)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Info{}, false, nil
	}
	if err != nil {
		return Info{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var info Info
	if err := json.Unmarshal(data, &info); err != nil {
		return Info{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	return info, true, nil
}

// Write writes the worktree record to a task folder through a temporary file
// and a rename.
func Write(dir string, info Info) error {
	if !info.ReadyAt.IsZero() {
		info.ReadyAt = info.ReadyAt.UTC()
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return fmt.Errorf("write %s: %w", FileName, err)
	}
	data = append(data, '\n')
	if err := atomicfile.Write(InfoPath(dir), data); err != nil {
		return fmt.Errorf("write %s: %w", FileName, err)
	}
	return nil
}

// Dir returns the folder of the worktree of a task in the checkout at root.
func Dir(root, taskID string) (string, error) {
	if !taskIDPattern.MatchString(taskID) {
		return "", fmt.Errorf("invalid task ID %q", taskID)
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", root, err)
	}
	sum := sha256.Sum256([]byte(resolved))
	repo := filepath.Base(resolved) + "-" + hex.EncodeToString(sum[:])[:8]
	data, err := dataHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(data, "pear", "worktrees", repo, taskID), nil
}

// RootDir returns the folder that holds the worktrees of every project.
func RootDir() (string, error) {
	data, err := dataHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(data, "pear", "worktrees"), nil
}

// dataHome returns XDG_DATA_HOME when it is absolute, otherwise the default
// share folder of the home folder.
func dataHome() (string, error) {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		return xdg, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home folder: %w", err)
	}
	return filepath.Join(home, ".local", "share"), nil
}

// DisplayPath returns path with the home folder shortened to ~.
func DisplayPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	home = filepath.Clean(home)
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

// Existing returns the existing worktree folder of a task, or "" when there
// is no folder. It uses the record when it has a path, otherwise the path
// computed from the checkout.
func Existing(root, dir string) string {
	if info, ok, err := Read(dir); err == nil && ok && info.Path != "" && isDir(info.Path) {
		return info.Path
	}
	target, err := Dir(root, filepath.Base(dir))
	if err == nil && isDir(target) {
		return target
	}
	return ""
}

// Folder returns the worktree folder of a task when it exists, otherwise
// root. It is used to read the reflog of the folder where the agent worked.
func Folder(root, dir string) string {
	if path := Existing(root, dir); path != "" {
		return path
	}
	return root
}

// repoLock is the lock of the repository folder of worktrees.
type repoLock struct{ file *os.File }

// Release unlocks the repository folder. It can be called more than once.
func (l *repoLock) Release() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
}

// lockRetry is how often pear tries the repository folder lock again.
const lockRetry = 50 * time.Millisecond

// lockRepo takes the lock of the repository folder of worktrees. It serializes
// git worktree changes and the one line in info/exclude between tasks. It waits
// until the lock is free or ctx ends.
func lockRepo(ctx context.Context, target string) (*repoLock, error) {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create worktree folder %s: %w", dir, err)
	}
	file, err := os.Open(dir)
	if err != nil {
		return nil, fmt.Errorf("open worktree folder %s: %w", dir, err)
	}
	ticker := time.NewTicker(lockRetry)
	defer ticker.Stop()
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return &repoLock{file: file}, nil
		case errors.Is(err, syscall.EINTR):
		case errors.Is(err, syscall.EWOULDBLOCK):
			select {
			case <-ctx.Done():
				_ = file.Close()
				return nil, ctx.Err()
			case <-ticker.C:
			}
		default:
			_ = file.Close()
			return nil, fmt.Errorf("lock worktree folder %s: %w", dir, err)
		}
	}
}

// Options holds what Ensure needs to make a worktree.
type Options struct {
	Root     string
	Dir      string // task folder in the checkout
	TaskID   string
	Branch   string // task branch from implement.md, empty for a new task
	Worktree config.Worktree
	Notice   func(lines ...string)
	LockFile *os.File
}

// Ensure makes and prepares the worktree of a task and returns its folder.
// It returns Root when the repository has no commit yet. The caller must hold
// the task lock.
func Ensure(ctx context.Context, opts Options) (string, error) {
	info, hasInfo, err := Read(opts.Dir)
	if err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	target, err := Dir(opts.Root, opts.TaskID)
	if err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	lock, err := lockRepo(ctx, target)
	if err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	defer lock.Release()
	use, recreate, err := resolveExisting(ctx, opts, info, hasInfo, target)
	if err != nil {
		return "", err
	}
	if use != "" {
		return use, nil
	}
	if !recreate {
		head, err := git.HeadCommit(ctx, opts.Root)
		if err != nil {
			return "", fmt.Errorf("make the worktree: %w", err)
		}
		if head == "" {
			return opts.Root, nil
		}
	}
	startBranch, startCommit, err := startPoint(ctx, opts, info, recreate)
	if err != nil {
		return "", err
	}
	checkCommit, err := worktreeCheckCommit(ctx, opts, startCommit)
	if err != nil {
		return "", err
	}
	if err := checkStart(ctx, opts, checkCommit); err != nil {
		return "", err
	}
	opts.notice(fmt.Sprintf("pear makes a worktree for %s in %s", opts.TaskID, DisplayPath(target)))
	info = Info{Path: target, StartBranch: startBranch, StartCommit: startCommit}
	if err := Write(opts.Dir, info); err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	if err := git.WorktreePrune(ctx, opts.Root); err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	if err := git.WorktreeAdd(ctx, opts.Root, target, opts.Branch, startCommit); err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	if err := linkTaskDir(ctx, opts, target); err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	lock.Release()
	if err := CopyIgnored(ctx, opts, target); err != nil {
		return "", fmt.Errorf("copy the ignored files: %w", err)
	}
	if err := RunSetup(ctx, opts, target); err != nil {
		return "", wrapSetupError(err)
	}
	info.ReadyAt = time.Now().UTC()
	if err := Write(opts.Dir, info); err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	return target, nil
}

// wrapSetupError adds the setup step name to an error of RunSetup.
func wrapSetupError(err error) error {
	if setupErr, ok := errors.AsType[*SetupError](err); ok {
		return setupErr.withPrefix("setup command: ")
	}
	return fmt.Errorf("setup command: %w", err)
}

// resolveExisting checks the worktree record and folder before making anything.
// It returns the folder to use, or recreate when the folder with ready_at is
// gone. An unfinished worktree is removed first.
func resolveExisting(ctx context.Context, opts Options, info Info, hasInfo bool, target string) (use string, recreate bool, err error) {
	if hasInfo && !info.ReadyAt.IsZero() {
		if info.Path != "" && isDir(info.Path) {
			return info.Path, false, nil
		}
		return "", true, nil
	}
	if hasInfo {
		if err := removeUnfinished(ctx, opts.Root, target, opts.TaskID); err != nil {
			return "", false, fmt.Errorf("make the worktree: %w", err)
		}
		_, keep := RecordedStart(opts.Dir)
		return "", keep, nil
	}
	if isDir(target) {
		return target, false, nil
	}
	return "", false, nil
}

// RecordedStart returns the recorded start branch of a task when pear knows
// it. It is valid when the worktree was ready or an agent of the task worked
// here already. Without an agent, the user can fix a tracked setup script with
// a new commit; the old commit would fail for ever.
func RecordedStart(dir string) (branch string, ok bool) {
	info, has, err := Read(dir)
	if err != nil || !has {
		return "", false
	}
	if info.ReadyAt.IsZero() && !agentWorked(dir) {
		return "", false
	}
	return info.StartBranch, true
}

// agentWorked reports whether the task has at least one session file.
func agentWorked(dir string) bool {
	paths, err := runstate.SessionFiles(dir)
	return err == nil && len(paths) > 0
}

// startPoint returns the branch and commit that the worktree starts from.
func startPoint(ctx context.Context, opts Options, info Info, recreate bool) (startBranch, startCommit string, err error) {
	if opts.Branch != "" {
		tip, err := git.BranchTip(ctx, opts.Root, opts.Branch)
		if err != nil {
			return "", "", fmt.Errorf("make the worktree: %w", err)
		}
		if tip == "" {
			return "", "", messageError(fmt.Sprintf("The branch %s does not exist.", opts.Branch))
		}
		if recreate {
			return info.StartBranch, info.StartCommit, nil
		}
		return "", tip, nil
	}
	if recreate {
		return info.StartBranch, info.StartCommit, nil
	}
	branch, err := git.CurrentBranch(ctx, opts.Root)
	if err != nil {
		return "", "", fmt.Errorf("make the worktree: %w", err)
	}
	commit, err := git.HeadCommit(ctx, opts.Root)
	if err != nil {
		return "", "", fmt.Errorf("make the worktree: %w", err)
	}
	return branch, commit, nil
}

// worktreeCheckCommit returns the commit whose tree pear checks for a committed
// task folder.
func worktreeCheckCommit(ctx context.Context, opts Options, startCommit string) (string, error) {
	if opts.Branch == "" {
		return startCommit, nil
	}
	tip, err := git.BranchTip(ctx, opts.Root, opts.Branch)
	if err != nil {
		return "", fmt.Errorf("make the worktree: %w", err)
	}
	return tip, nil
}

// checkStart checks that the checkout is not on the task branch and that the
// task folder is not committed in the commit that will be checked out.
func checkStart(ctx context.Context, opts Options, commit string) error {
	if opts.Branch != "" {
		current, err := git.CurrentBranch(ctx, opts.Root)
		if err != nil {
			return fmt.Errorf("make the worktree: %w", err)
		}
		if current == opts.Branch {
			return &RunHintError{message: fmt.Sprintf("Your checkout is on %s. Switch it to another branch, then run pear run %s <spec> again.", opts.Branch, opts.TaskID)}
		}
	}
	path := ".agents/work/" + opts.TaskID
	committed, err := git.PathInCommit(ctx, opts.Root, commit, path)
	if err != nil {
		return fmt.Errorf("make the worktree: %w", err)
	}
	if committed {
		return messageError(fmt.Sprintf(".agents/work/%s is committed in git, so pear cannot link it into a worktree. Remove it from git, and add .agents/work/ to .gitignore.", opts.TaskID))
	}
	return nil
}

// linkTaskDir adds the absolute link to the task folder and hides it from git
// when git does not ignore it already.
func linkTaskDir(ctx context.Context, opts Options, target string) error {
	taskDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return fmt.Errorf("resolve task folder %s: %w", opts.Dir, err)
	}
	link := filepath.Join(target, ".agents", "work", opts.TaskID)
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return fmt.Errorf("create link folder in %s: %w", target, err)
	}
	if err := os.Symlink(taskDir, link); err != nil {
		return fmt.Errorf("link task folder into %s: %w", target, err)
	}
	rel := filepath.Join(".agents", "work", opts.TaskID)
	ignored, err := git.CheckIgnore(ctx, target, rel)
	if err != nil {
		return err
	}
	if ignored {
		return nil
	}
	return addExcludeLine(ctx, opts.Root, "/"+filepath.ToSlash(rel))
}

// removeUnfinished removes a worktree that was not ready yet. It removes the
// link first, then the worktree, and falls back to os.RemoveAll and a prune.
func removeUnfinished(ctx context.Context, root, target, taskID string) error {
	info, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return git.WorktreePrune(ctx, root)
	}
	if err != nil {
		return fmt.Errorf("check worktree folder %s: %w", target, err)
	}
	if info.IsDir() {
		link := filepath.Join(target, ".agents", "work", taskID)
		if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove task link %s: %w", link, err)
		}
		if err := git.WorktreeRemove(ctx, root, target); err == nil {
			return nil
		}
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("remove worktree folder %s: %w", target, err)
	}
	return git.WorktreePrune(ctx, root)
}

// isDir reports whether path is a folder and not a link.
func isDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

// addExcludeLine adds line to the info/exclude file of the repository at root
// unless it is there already. It keeps a last line without a newline whole.
func addExcludeLine(ctx context.Context, root, line string) error {
	path, err := git.GitPath(ctx, root, "info/exclude")
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", path, err)
	}
	for existing := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSuffix(existing, "\r") == line {
			return nil
		}
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create git info folder for %s: %w", path, err)
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	data = append(data, line+"\n"...)
	if err := os.WriteFile(path, data, mode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
