package git_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/git"
)

func TestBranchTip(t *testing.T) {
	t.Run("branch that is not checked out", func(t *testing.T) {
		dir := initRepo(t)
		runGit(t, dir, "branch", "other")
		want := runGit(t, dir, "rev-parse", "HEAD")

		got, err := git.BranchTip(context.Background(), dir, "other")

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("missing branch", func(t *testing.T) {
		dir := initRepo(t)

		got, err := git.BranchTip(context.Background(), dir, "missing")

		require.NoError(t, err)
		assert.Equal(t, "", got)
	})

	t.Run("folder without a repo", func(t *testing.T) {
		dir := t.TempDir()

		_, err := git.BranchTip(context.Background(), dir, "main")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a git repository")
	})
}

func initRepo(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	runGit(t, dir, "init")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.txt"), []byte("one\n"), 0o644))
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "initial")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

func TestCommits(t *testing.T) {
	t.Run("two commits in order", func(t *testing.T) {
		dir := initRepo(t)
		base := runGit(t, dir, "rev-parse", "HEAD")
		branch := runGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
		second := commitFile(t, dir, "second")
		third := commitFile(t, dir, "third")

		got, err := git.Commits(context.Background(), dir, base, branch)

		require.NoError(t, err)
		assert.Equal(t, []git.Commit{
			{Hash: second, Subject: "second"},
			{Hash: third, Subject: "third"},
		}, got)
	})

	t.Run("empty range", func(t *testing.T) {
		dir := initRepo(t)
		head := runGit(t, dir, "rev-parse", "HEAD")
		branch := runGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD")

		got, err := git.Commits(context.Background(), dir, head, branch)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("unknown commit", func(t *testing.T) {
		dir := initRepo(t)
		branch := runGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD")

		_, err := git.Commits(context.Background(), dir, "deadbeef", branch)

		require.Error(t, err)
	})
}

// commitFile writes content to file.txt, commits it and returns the new hash.
func commitFile(t *testing.T, dir, content string) string {
	t.Helper()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.txt"), []byte(content+"\n"), 0o644))
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", content)
	return runGit(t, dir, "rev-parse", "HEAD")
}

func TestBranches(t *testing.T) {
	t.Run("two branches", func(t *testing.T) {
		dir := initRepo(t)
		head := runGit(t, dir, "rev-parse", "HEAD")
		main := runGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
		runGit(t, dir, "branch", "other")

		got, err := git.Branches(context.Background(), dir)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{main: head, "other": head}, got)
	})

	t.Run("no commit", func(t *testing.T) {
		dir := t.TempDir()
		runGit(t, dir, "init")

		got, err := git.Branches(context.Background(), dir)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("folder without a repo", func(t *testing.T) {
		dir := t.TempDir()

		_, err := git.Branches(context.Background(), dir)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a git repository")
	})
}

func TestCommonDir(t *testing.T) {
	t.Run("repository", func(t *testing.T) {
		dir := initRepo(t)

		got, err := git.CommonDir(context.Background(), dir)

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, ".git"), got)
	})

	t.Run("worktree", func(t *testing.T) {
		dir := initRepo(t)
		worktree := filepath.Join(t.TempDir(), "wt")
		runGit(t, dir, "worktree", "add", "-b", "wtbranch", worktree)

		got, err := git.CommonDir(context.Background(), worktree)

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, ".git"), got)
	})

	t.Run("folder without a repo", func(t *testing.T) {
		dir := t.TempDir()

		_, err := git.CommonDir(context.Background(), dir)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a git repository")
	})
}

func TestShortStat(t *testing.T) {
	newRepo := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		runGit(t, dir, "init", "-b", "main")
		return dir
	}
	commit := func(t *testing.T, dir, message string, files map[string]string) string {
		t.Helper()
		for name, content := range files {
			require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
		}
		runGit(t, dir, "add", "-A")
		runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false", "commit", "-m", message)
		return runGit(t, dir, "rev-parse", "HEAD")
	}

	t.Run("merged base leaves out the merged files", func(t *testing.T) {
		dir := newRepo(t)
		commit(t, dir, "base", map[string]string{"base.txt": "one\n"})
		runGit(t, dir, "checkout", "-b", "feat")
		commit(t, dir, "change", map[string]string{"change.txt": "two\n"})
		runGit(t, dir, "checkout", "main")
		commit(t, dir, "main change", map[string]string{"main.txt": "three\n"})
		runGit(t, dir, "checkout", "feat")
		runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false", "merge", "--no-edit", "main")

		got, err := git.ShortStat(context.Background(), dir, "main", "feat", true)

		require.NoError(t, err)
		assert.Equal(t, git.DiffSize{Files: 1, Added: 1}, got)
	})

	t.Run("diff from a commit", func(t *testing.T) {
		dir := newRepo(t)
		base := commit(t, dir, "base", map[string]string{"x.txt": "one\n"})
		runGit(t, dir, "checkout", "-b", "feat")
		commit(t, dir, "y", map[string]string{"y.txt": "two\n"})
		commit(t, dir, "z", map[string]string{"z.txt": "three\n"})

		got, err := git.ShortStat(context.Background(), dir, base, "feat", false)

		require.NoError(t, err)
		assert.Equal(t, git.DiffSize{Files: 2, Added: 2}, got)
	})

	t.Run("only removed lines", func(t *testing.T) {
		dir := newRepo(t)
		base := commit(t, dir, "base", map[string]string{"x.txt": "one\ntwo\nthree\n"})
		runGit(t, dir, "checkout", "-b", "feat")
		commit(t, dir, "remove", map[string]string{"x.txt": "one\n"})

		got, err := git.ShortStat(context.Background(), dir, base, "feat", false)

		require.NoError(t, err)
		assert.Equal(t, git.DiffSize{Files: 1, Removed: 2}, got)
	})

	t.Run("no change", func(t *testing.T) {
		dir := newRepo(t)
		base := commit(t, dir, "base", map[string]string{"x.txt": "one\n"})
		runGit(t, dir, "branch", "feat")

		got, err := git.ShortStat(context.Background(), dir, base, "feat", false)

		require.NoError(t, err)
		assert.Equal(t, git.DiffSize{}, got)
	})

	t.Run("unknown branch", func(t *testing.T) {
		dir := newRepo(t)
		base := commit(t, dir, "base", map[string]string{"x.txt": "one\n"})

		_, err := git.ShortStat(context.Background(), dir, base, "missing", false)

		require.Error(t, err)
	})

	t.Run("external diff program is ignored", func(t *testing.T) {
		dir := newRepo(t)
		base := commit(t, dir, "base", map[string]string{"x.txt": "one\n"})
		runGit(t, dir, "checkout", "-b", "feat")
		commit(t, dir, "change", map[string]string{"x.txt": "two\n"})
		runGit(t, dir, "config", "diff.external", "/bin/false")

		got, err := git.ShortStat(context.Background(), dir, base, "feat", false)

		require.NoError(t, err)
		assert.Equal(t, git.DiffSize{Files: 1, Added: 1, Removed: 1}, got)
	})
}
