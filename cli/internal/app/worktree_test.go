package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

func TestOverviewShowsWorktreeFolder(t *testing.T) {
	root := listRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	folder := filepath.Join(home, ".local", "share", "pear", "worktrees", "repo-12345678", "task-one")
	require.NoError(t, os.MkdirAll(folder, 0o755))
	dir := listWrite(t, root, "task-one", map[string]string{"ingest.md": ovIngest(0, 0)})
	require.NoError(t, worktree.Write(dir, worktree.Info{
		Path: folder, StartCommit: "a1b2c3d", ReadyAt: time.Now().UTC(),
	}))

	ov := ovRead(t, root)

	assert.Equal(t, folder, ov.Worktree.Path)
	assert.True(t, strings.HasPrefix(ov.Worktree.Name, "~/"), ov.Worktree.Name)
	assert.Equal(t, "~"+strings.TrimPrefix(folder, home), ov.Worktree.Name)

	t.Run("folder gone", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(folder))

		ov := ovRead(t, root)

		assert.Empty(t, ov.Worktree.Path)
		assert.Empty(t, ov.Worktree.Name)
	})

	t.Run("folder without metadata", func(t *testing.T) {
		require.NoError(t, os.Remove(worktree.InfoPath(dir)))
		target, err := worktree.Dir(root, "task-one")
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(target, 0o755))

		ov := ovRead(t, root)

		assert.Equal(t, target, ov.Worktree.Path)
	})
}

func TestOverviewUsesBaseBranch(t *testing.T) {
	root, base, _ := ovRepoBranch(t)
	files := map[string]string{
		"ingest.md":    ovIngest(0, 0),
		"research.md":  ovResearch(0, 0),
		"plan.md":      ovPlan("approved", 0, 0, 0, ""),
		"implement.md": ovImplement("complete", "pass", "feat/task-one", base, 1, 1, nil),
	}
	files["implement.md"] = strings.Replace(files["implement.md"],
		"base_commit: "+base+"\n", "base_commit: "+base+"\nbase_branch: main\n", 1)
	listWrite(t, root, "task-one", files)

	ov := ovRead(t, root)

	assert.Equal(t, "main", ov.Changes.Base)
	assert.True(t, ov.Changes.PullRequest)
	assert.Equal(t, git.DiffSize{Files: 1, Added: 1}, ov.Changes.Size)
	assert.Empty(t, ov.Changes.Problem)

	t.Run("pr base wins", func(t *testing.T) {
		files["verify.md"] = ovVerify("GO", "", 0, 0, 0, runGit(t, root, "rev-parse", "HEAD"), "")
		files["pr.md"] = ovPRPrepared(runGit(t, root, "rev-parse", "HEAD"), "main")
		files["implement.md"] = strings.Replace(files["implement.md"], "base_branch: main", "base_branch: other", 1)
		listWrite(t, root, "task-one", files)

		ov := ovRead(t, root)

		assert.Equal(t, "main", ov.Changes.Base)
	})
}

func TestPreparingWorktreeState(t *testing.T) {
	root, dir := setupFailedTask(t)
	started := time.Date(2027, 1, 2, 9, 12, 0, 0, time.UTC)
	lock := lockTask(t, dir)
	defer func() { _ = lock.Release() }()
	writeRunState(t, dir, runstate.State{PID: 42, StartedAt: started})
	require.NoError(t, worktree.Write(dir, worktree.Info{
		Path: filepath.Join(t.TempDir(), "M9"), StartCommit: "a1b2c3d",
	}))

	tasks, err := app.NewTaskList(root).Read(context.Background())
	require.NoError(t, err)
	task := tasks[0]
	assert.Equal(t, app.GroupRunning, task.Group)
	assert.Equal(t, "preparing the worktree", task.Need)
	assert.Empty(t, task.Phase)

	ov := ovRead(t, root)
	assert.Equal(t, "preparing the worktree", ov.State)
	assert.Equal(t, pipeline.StateRunning, ov.Symbol)
	assert.Equal(t, artifact.PhasePlan, ov.Current)
}

func TestOverviewFollowsWorktreeFolderExistence(t *testing.T) {
	root := listRepo(t)
	folder := filepath.Join(t.TempDir(), "M9")
	require.NoError(t, os.MkdirAll(folder, 0o755))
	dir := listWrite(t, root, "task-one", map[string]string{"ingest.md": ovIngest(0, 0)})
	require.NoError(t, worktree.Write(dir, worktree.Info{
		Path: folder, StartCommit: "a1b2c3d", ReadyAt: time.Now().UTC(),
	}))
	reader := app.NewOverviewReader(root, ovTaskID)

	ov, err := reader.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, folder, ov.Worktree.Path)

	require.NoError(t, os.RemoveAll(folder))
	ov, err = reader.Read(context.Background())
	require.NoError(t, err)
	assert.Empty(t, ov.Worktree.Path)

	require.NoError(t, os.MkdirAll(folder, 0o755))
	ov, err = reader.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, folder, ov.Worktree.Path)
}
