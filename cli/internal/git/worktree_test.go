package git_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/git"
)

func TestWorktreeCalls(t *testing.T) {
	ctx := context.Background()

	t.Run("detached add, prune and remove", func(t *testing.T) {
		dir := initRepo(t)
		head := runGit(t, dir, "rev-parse", "HEAD")
		worktree := filepath.Join(t.TempDir(), "wt")

		require.NoError(t, git.WorktreeAdd(ctx, dir, worktree, "", head))
		got, err := git.CurrentBranch(ctx, worktree)
		require.NoError(t, err)
		assert.Empty(t, got)
		tip, err := git.HeadCommit(ctx, worktree)
		require.NoError(t, err)
		assert.Equal(t, head, tip)

		require.NoError(t, os.WriteFile(filepath.Join(worktree, "file.txt"), []byte("changed\n"), 0o644))
		require.NoError(t, git.WorktreeRemove(ctx, dir, worktree))
		_, err = os.Stat(worktree)
		require.Error(t, err)

		require.NoError(t, os.MkdirAll(worktree, 0o755))
		require.NoError(t, git.WorktreePrune(ctx, dir))
	})

	t.Run("add on a branch", func(t *testing.T) {
		dir := initRepo(t)
		runGit(t, dir, "branch", "other")
		head := runGit(t, dir, "rev-parse", "HEAD")
		worktree := filepath.Join(t.TempDir(), "wt")

		require.NoError(t, git.WorktreeAdd(ctx, dir, worktree, "other", ""))
		branch, err := git.CurrentBranch(ctx, worktree)
		require.NoError(t, err)
		assert.Equal(t, "other", branch)
		tip, err := git.HeadCommit(ctx, worktree)
		require.NoError(t, err)
		assert.Equal(t, head, tip)
	})

	t.Run("head commit and branch without commit", func(t *testing.T) {
		dir := t.TempDir()
		runGit(t, dir, "init")

		head, err := git.HeadCommit(ctx, dir)
		require.NoError(t, err)
		assert.Empty(t, head)
		branch, err := git.CurrentBranch(ctx, dir)
		require.NoError(t, err)
		assert.NotEmpty(t, branch)
	})

	t.Run("ignored files and check ignore", func(t *testing.T) {
		dir := initRepo(t)
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("ignore/\n.env\n"), 0o644))
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "ignore", "nested"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "ignore", "nested", "a"), []byte("a"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte("secret"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "other"), []byte("x"), 0o644))

		files, err := git.IgnoredFiles(ctx, dir)
		require.NoError(t, err)
		assert.Equal(t, []string{".env", "ignore/"}, files)

		ignored, err := git.CheckIgnore(ctx, dir, "other")
		require.NoError(t, err)
		assert.False(t, ignored)
		ignored, err = git.CheckIgnore(ctx, dir, ".env")
		require.NoError(t, err)
		assert.True(t, ignored)
	})

	t.Run("link in an ignored folder", func(t *testing.T) {
		dir := initRepo(t)
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".agents/work/\n"), 0o644))
		require.NoError(t, os.MkdirAll(filepath.Join(dir, ".agents", "work", "M9"), 0o755))
		require.NoError(t, os.Symlink(filepath.Join(dir, ".agents", "work", "M9"),
			filepath.Join(dir, "link")))

		ignored, err := git.CheckIgnore(ctx, dir, "link")
		require.NoError(t, err)
		assert.False(t, ignored)
	})

	t.Run("git path", func(t *testing.T) {
		dir := initRepo(t)

		path, err := git.GitPath(ctx, dir, "info/exclude")

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, ".git", "info", "exclude"), path)
	})
}

func TestWorktreeAddFails(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "initial")
	worktree := filepath.Join(t.TempDir(), "wt")
	require.NoError(t, os.MkdirAll(worktree, 0o755))

	err := git.WorktreeAdd(context.Background(), dir, worktree, "", "missing-commit")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "git worktree add")
}
