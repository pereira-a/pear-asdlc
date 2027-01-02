package app_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func reviewImplement(done, total int, branch, base string) string {
	return fmt.Sprintf("---\ntask_id: task-one\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: in_progress\ngate: not_run\nbranch: %s\nbase_commit: %s\ncommits: []\nsteps_total: %d\nsteps_done: %d\ndeviations: 0\n---\n", branch, base, total, done)
}

func installGitScript(t *testing.T, script string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	require.NoError(t, err)
	bin := t.TempDir()
	body := strings.ReplaceAll(script, "@GIT@", realGit)
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func setupRunningImplement(t *testing.T) (root, dir, implementPath string) {
	t.Helper()
	root = listRepo(t)
	tip := listCommitBranch(t, root, "feat/task-one")
	dir = listWrite(t, root, taskID, map[string]string{
		"ingest.md":    listIngest(taskID, "Task"),
		"research.md":  listResearch(taskID, "pass", 0, 0),
		"plan.md":      listPlan(taskID, "approved", 0),
		"implement.md": reviewImplement(3, 14, "feat/task-one", tip[:7]),
	})
	writeRunState(t, dir, runstate.State{Phase: "implement", StartedAt: time.Now().UTC()})
	lockTask(t, dir)
	return root, dir, filepath.Join(dir, "implement.md")
}

func TestOverviewSeesFileCompletedDuringRead(t *testing.T) {
	root, _, implementPath := setupRunningImplement(t)
	reader := app.NewOverviewReader(root, taskID)
	first, err := reader.Read(context.Background())
	require.NoError(t, err)
	assert.Contains(t, ovPhase(t, first, artifact.PhaseImplement).Result, "3 of 14 steps")

	require.NoError(t, os.WriteFile(implementPath, []byte("---\ntask_id: task-one\n# half-written\n"), 0o644))
	complete := reviewImplement(9, 14, "feat/task-one", strings.TrimSpace(runGit(t, root, "rev-parse", "refs/heads/feat/task-one"))[:7])
	script := fmt.Sprintf(`if grep -q 'half-written' %q 2>/dev/null; then
  cat > %q <<'EOF'
%sEOF
fi
exec @GIT@ "$@"
`, implementPath, implementPath, complete)
	installGitScript(t, script)

	_, err = reader.Read(context.Background())
	require.NoError(t, err)

	got, err := reader.Read(context.Background())
	require.NoError(t, err)
	assert.Contains(t, ovPhase(t, got, artifact.PhaseImplement).Result, "9 of 14 steps")
}

func TestOverviewSeesBranchChangeDuringRead(t *testing.T) {
	root, dir, implementPath := setupRunningImplement(t)
	newTip := commitFile(t, root, "second.txt", "two")
	reader := app.NewOverviewReader(root, taskID)
	first, err := reader.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, first.Changes.Commits)

	require.NoError(t, os.WriteFile(implementPath, []byte("---\ntask_id: task-one\n# half-written\n"), 0o644))
	script := fmt.Sprintf(`case "$*" in
  *"diff --shortstat"*)
    @GIT@ "$@"
    code=$?
    @GIT@ -C %q update-ref refs/heads/feat/task-one %q
    exit $code
    ;;
esac
exec @GIT@ "$@"
`, root, newTip)
	installGitScript(t, script)

	_, err = reader.Read(context.Background())
	require.NoError(t, err)

	got, err := reader.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, got.Changes.Commits)
	assert.NotEmpty(t, dir)
}

func TestListSeesFileCompletedDuringRead(t *testing.T) {
	root, _, implementPath := setupRunningImplement(t)
	newTip := commitFile(t, root, "second.txt", "two")
	lst := app.NewTaskList(root)
	first, err := lst.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "implement", listOnly(t, first, taskID).Need)

	complete := reviewImplement(9, 14, "feat/task-one", newTip[:7])
	script := fmt.Sprintf(`case "$*" in
  *for-each-ref*)
    if grep -q 'half-written' %q 2>/dev/null; then
      cat > %q <<'EOF'
%sEOF
    fi
    ;;
esac
exec @GIT@ "$@"
`, implementPath, implementPath, complete)
	require.NoError(t, os.WriteFile(implementPath, []byte("---\ntask_id: task-one\n# half-written\n"), 0o644))
	installGitScript(t, script)
	// Force the list to call git after the artifact load.
	runGit(t, root, "update-ref", "refs/heads/feat/task-one", newTip)

	_, err = lst.Read(context.Background())
	require.NoError(t, err)
	data, err := os.ReadFile(implementPath)
	require.NoError(t, err)
	require.Contains(t, string(data), "steps_done: 9")
	info, err := os.Stat(implementPath)
	require.NoError(t, err)
	got, err := lst.Read(context.Background())
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(listOnly(t, got, taskID).Changed))
}

func TestTaskListChangeTimeFromRecord(t *testing.T) {
	started := time.Date(2027, 1, 2, 9, 12, 0, 0, time.UTC)
	ended := started.Add(time.Minute)

	t.Run("missing skill on a new task", func(t *testing.T) {
		root := listRepo(t)
		dir := filepath.Join(root, ".agents", "work", "missing-skill")
		writeRunState(t, dir, runstate.State{
			PID: 42, StartedAt: started, EndedAt: ended,
			Result: runstate.ResultFailed, Reason: "pi does not list the skill pear-verify",
		})

		got := listTask(t, root, "missing-skill")

		assert.Equal(t, ended, got.Changed)
		assert.Equal(t, app.GroupFailed, got.Group)
	})

	t.Run("failure without phase changes an old task", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		writeRunState(t, dir, runstate.State{
			PID: 42, StartedAt: started, EndedAt: ended,
			Result: runstate.ResultFailed, Reason: "pi does not list the skill pear-verify",
		})

		got := listTask(t, root, "task-one")

		assert.Equal(t, ended, got.Changed)
	})

	t.Run("starting on a new task", func(t *testing.T) {
		root := listRepo(t)
		dir := filepath.Join(root, ".agents", "work", "new-task")
		writeRunState(t, dir, runstate.State{PID: 42, StartedAt: started})
		lock := lockTask(t, dir)

		got := listTask(t, root, "new-task")

		assert.Equal(t, started, got.Changed)
		assert.Equal(t, app.GroupRunning, got.Group)
		require.NoError(t, lock.Release())
	})

	t.Run("start and end with a phase", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		writeRunState(t, dir, runstate.State{
			Phase: "plan", StartedAt: started, EndedAt: ended, Result: runstate.ResultEnded,
		})

		got := listTask(t, root, "task-one")

		assert.Equal(t, ended, got.Changed)
	})
}
