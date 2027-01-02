// Package git reads information from a local git repository.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/proc"
)

// Commit is one commit of a branch.
type Commit struct {
	Hash    string
	Subject string
}

// DiffSize is the number of files and lines changed by a diff.
type DiffSize struct {
	Files   int
	Added   int
	Removed int
}

// shortStatPattern reads the output of git diff --shortstat.
var shortStatPattern = regexp.MustCompile(`^ *(\d+) files? changed(?:, (\d+) insertions?\(\+\))?(?:, (\d+) deletions?\(-\))?$`)

// ShortHash returns the first 7 characters of a hash.
func ShortHash(hash string) string {
	return hash[:min(len(hash), 7)]
}

// Commits returns the commits in from..branch, oldest first.
func Commits(ctx context.Context, dir, from, branch string) ([]Commit, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "log", "--reverse", "--format=%H%x09%s", from+"..refs/heads/"+branch, "--")
	stdout, err := cmd.Output()
	if err != nil {
		return nil, gitError(fmt.Sprintf("git log %s..%s", from, branch), err)
	}
	var commits []Commit
	for line := range strings.SplitSeq(string(stdout), "\n") {
		if line == "" {
			continue
		}
		hash, subject, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("git log %s..%s: unexpected line %q", from, branch, line)
		}
		commits = append(commits, Commit{Hash: hash, Subject: subject})
	}
	return commits, nil
}

// ShortStat returns the size of the diff from from to the local branch. When
// mergeBase is true, the diff starts at the merge base with the branch.
func ShortStat(ctx context.Context, dir, from, branch string, mergeBase bool) (DiffSize, error) {
	args := []string{"-C", dir, "diff", "--shortstat", "--no-ext-diff", "--no-textconv",
		"--no-color", "--no-relative", "--find-renames", "--diff-algorithm=default"}
	if mergeBase {
		args = append(args, "--merge-base")
	}
	args = append(args, from, "refs/heads/"+branch, "--")
	cmd := exec.CommandContext(ctx, "git", args...)
	stdout, err := cmd.Output()
	if err != nil {
		return DiffSize{}, gitError(fmt.Sprintf("git diff %s..%s", from, branch), err)
	}
	text := strings.TrimSpace(string(stdout))
	if text == "" {
		return DiffSize{}, nil
	}
	m := shortStatPattern.FindStringSubmatch(text)
	if m == nil {
		return DiffSize{}, fmt.Errorf("git diff %s..%s: unexpected line %q", from, branch, text)
	}
	files, _ := strconv.Atoi(m[1])
	added, _ := strconv.Atoi(m[2])
	removed, _ := strconv.Atoi(m[3])
	return DiffSize{Files: files, Added: added, Removed: removed}, nil
}

// Branches returns the full commit hash of each local branch in the repo at dir.
func Branches(ctx context.Context, dir string) (map[string]string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "for-each-ref",
		"--format=%(refname:lstrip=2)%09%(objectname)", "refs/heads")
	stdout, err := cmd.Output()
	if err != nil {
		return nil, gitError("git for-each-ref", err)
	}
	branches := map[string]string{}
	for line := range strings.SplitSeq(string(stdout), "\n") {
		if line == "" {
			continue
		}
		name, hash, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("git for-each-ref: unexpected line %q", line)
		}
		branches[name] = hash
	}
	return branches, nil
}

// CommonDir returns the common git folder of the repository at dir. A relative
// result is joined with dir.
func CommonDir(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--git-common-dir")
	stdout, err := cmd.Output()
	if err != nil {
		return "", gitError("git rev-parse --git-common-dir", err)
	}
	common := strings.TrimSpace(string(stdout))
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	return filepath.Clean(common), nil
}

// BranchTip returns the full commit hash of a local branch in the repo at dir.
// It returns "" when the branch does not exist.
func BranchTip(ctx context.Context, dir, branch string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	stdout, err := cmd.Output()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && len(exitErr.Stderr) == 0 {
		return "", nil
	}
	if err != nil {
		return "", gitError("git rev-parse "+branch, err)
	}
	return strings.TrimSpace(string(stdout)), nil
}

// WorktreeAdd adds a worktree at path. When branch is not empty it checks
// out that branch. Otherwise it checks out commit detached.
func WorktreeAdd(ctx context.Context, dir, path, branch, commit string) error {
	args := []string{"-C", dir, "worktree", "add"}
	if branch != "" {
		args = append(args, path, branch)
	} else {
		args = append(args, "--detach", path, commit)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	if _, err := cmd.Output(); err != nil {
		return gitError("git worktree add "+path, err)
	}
	return nil
}

// WorktreeRemove removes the worktree at path, also with changes that are not
// committed.
func WorktreeRemove(ctx context.Context, dir, path string) error {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "worktree", "remove", "--force", path)
	if _, err := cmd.Output(); err != nil {
		return gitError("git worktree remove "+path, err)
	}
	return nil
}

// WorktreePrune removes the records of worktrees whose folder is gone.
func WorktreePrune(ctx context.Context, dir string) error {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "worktree", "prune")
	if _, err := cmd.Output(); err != nil {
		return gitError("git worktree prune", err)
	}
	return nil
}

// IgnoredFiles returns the ignored files and folders of dir as git lists them
// with --directory. A folder entry ends with a slash.
func IgnoredFiles(ctx context.Context, dir string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "ls-files",
		"--others", "--ignored", "--exclude-standard", "--directory", "-z")
	stdout, err := cmd.Output()
	if err != nil {
		return nil, gitError("git ls-files --others --ignored --exclude-standard --directory", err)
	}
	var files []string
	for item := range bytes.SplitSeq(stdout, []byte{0}) {
		if len(item) > 0 {
			files = append(files, string(item))
		}
	}
	return files, nil
}

// CheckIgnore reports whether path in dir is ignored by git.
func CheckIgnore(ctx context.Context, dir, path string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "check-ignore", "-q", "--", path)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, gitError("git check-ignore "+path, err)
}

// HeadCommit returns the commit hash at HEAD of dir, or "" without a commit.
func HeadCommit(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", "--quiet", "HEAD")
	stdout, err := cmd.Output()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && len(exitErr.Stderr) == 0 {
		return "", nil
	}
	if err != nil {
		return "", gitError("git rev-parse HEAD", err)
	}
	return strings.TrimSpace(string(stdout)), nil
}

// CurrentBranch returns the checked out branch of dir, or "" when detached.
func CurrentBranch(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	stdout, err := cmd.Output()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && len(exitErr.Stderr) == 0 {
		return "", nil
	}
	if err != nil {
		return "", gitError("git symbolic-ref HEAD", err)
	}
	return strings.TrimSpace(string(stdout)), nil
}

// GitPath returns the path of name in the git folder of dir.
func GitPath(ctx context.Context, dir, name string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--git-path", name)
	stdout, err := cmd.Output()
	if err != nil {
		return "", gitError("git rev-parse --git-path "+name, err)
	}
	path := strings.TrimSpace(string(stdout))
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return filepath.Clean(path), nil
}

// PathInCommit reports whether path exists in commit of dir.
func PathInCommit(ctx context.Context, dir, commit, path string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "ls-tree", "-z", "--name-only", commit, "--", path)
	stdout, err := cmd.Output()
	if err != nil {
		return false, gitError("git ls-tree "+commit+" "+path, err)
	}
	return len(stdout) > 0, nil
}

// gitError names the command and gives its stderr text, or err without one.
func gitError(command string, err error) error {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && len(bytes.TrimSpace(exitErr.Stderr)) > 0 {
		return proc.CommandError(command, nil, string(exitErr.Stderr))
	}
	return proc.CommandError(command, err, "")
}
