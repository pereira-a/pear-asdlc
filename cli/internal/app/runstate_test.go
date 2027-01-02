package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func writeRunState(t *testing.T, dir string, state runstate.State) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, runstate.Write(dir, state))
}

func writeTaskFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

func lockTask(t *testing.T, dir string) *runstate.Lock {
	t.Helper()
	lock, err := runstate.Acquire(context.Background(), dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = lock.Release() })
	return lock
}

func listTask(t *testing.T, root, id string) app.TaskSummary {
	t.Helper()
	return listOnly(t, listRead(t, root), id)
}

func setupFailedTask(t *testing.T) (root, dir string) {
	t.Helper()
	root = listRepo(t)
	id := "task-one"
	dir = listWrite(t, root, id, map[string]string{
		"ingest.md":   listIngest(id, "Task"),
		"research.md": listResearch(id, "pass", 0, 0),
		"plan.md":     listPlan(id, "pending", 0),
	})
	old := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	for _, name := range []string{"ingest.md", "research.md", "plan.md"} {
		require.NoError(t, os.Chtimes(filepath.Join(dir, name), old, old))
	}
	return root, dir
}

func phaseState(phases []pipeline.PhaseStatus, phase artifact.Phase) pipeline.State {
	for _, item := range phases {
		if item.Phase == phase {
			return item.State
		}
	}
	return ""
}

func TestTaskListShowsRunningTask(t *testing.T) {
	root, dir := setupFailedTask(t)
	started := time.Date(2027, 1, 2, 9, 12, 0, 0, time.UTC)
	lock := lockTask(t, dir)
	writeRunState(t, dir, runstate.State{
		Phase: "plan", PID: 42, StartedAt: started, Spec: "/spec.md",
	})

	got := listTask(t, root, "task-one")

	assert.Equal(t, app.GroupRunning, got.Group)
	assert.Equal(t, "plan", got.Need)
	assert.Equal(t, artifact.PhasePlan, got.Phase)
	assert.Equal(t, started, got.Start)
	assert.Equal(t, started, got.Changed)
	assert.Equal(t, pipeline.StateRunning, phaseState(got.Phases, artifact.PhasePlan))
	require.NoError(t, lock.Release())
}

func TestTaskListShowsStartingAndUnknownRunning(t *testing.T) {
	t.Run("starting with empty phase", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		started := time.Date(2027, 1, 2, 9, 12, 0, 0, time.UTC)
		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{PID: 42, StartedAt: started})

		got := listTask(t, root, "task-one")

		assert.Equal(t, app.GroupRunning, got.Group)
		assert.Equal(t, "starting", got.Need)
		assert.True(t, got.Changed.Before(started), "empty phase does not change the time")
		require.NoError(t, lock.Release())
	})

	t.Run("running without a record", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		lock := lockTask(t, dir)

		got := listTask(t, root, "task-one")

		assert.Equal(t, app.GroupRunning, got.Group)
		assert.Equal(t, "running", got.Need)
		assert.Empty(t, got.Phase)
		assert.True(t, got.Start.IsZero())
		require.NoError(t, lock.Release())
	})

	t.Run("run.json makes a folder a task", func(t *testing.T) {
		root := listRepo(t)
		dir := filepath.Join(root, ".agents", "work", "task-new")
		writeRunState(t, dir, runstate.State{Phase: "ingest", StartedAt: time.Now().UTC()})
		lock := lockTask(t, dir)

		got := listTask(t, root, "task-new")

		assert.Equal(t, "task-new", got.Title)
		assert.Equal(t, app.GroupRunning, got.Group)
		require.NoError(t, lock.Release())
	})

	t.Run("wrong json is missing", func(t *testing.T) {
		root := listRepo(t)
		dir := listWrite(t, root, "task-one", map[string]string{"ingest.md": listIngest("task-one", "Task")})
		writeTaskFile(t, dir, "run.json", "{bad")

		got := listTask(t, root, "task-one")

		assert.Equal(t, app.GroupReady, got.Group)
		assert.Equal(t, "research is next", got.Need)
	})

	t.Run("held lock with an end is only a writer", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		started := time.Date(2027, 1, 2, 9, 12, 0, 0, time.UTC)
		writeRunState(t, dir, runstate.State{
			Phase: "plan", StartedAt: started,
			EndedAt: started.Add(time.Minute), Result: runstate.ResultEnded,
		})
		lock := lockTask(t, dir)

		got := listTask(t, root, "task-one")

		assert.Equal(t, app.GroupNeedsYou, got.Group)
		assert.Equal(t, "plan review, 0 decisions", got.Need)
		require.NoError(t, lock.Release())
	})
}

func TestTaskListShowsFailedSession(t *testing.T) {
	root, dir := setupFailedTask(t)
	ended := time.Date(2027, 1, 2, 9, 36, 9, 500_000_000, time.UTC)
	writeRunState(t, dir, runstate.State{
		Phase: "plan", PID: 42, StartedAt: ended.Add(-time.Minute),
		Log:     "logs/plan-20270102T093500.000Z.jsonl",
		EndedAt: ended, Result: runstate.ResultFailed,
		Reason: "pi did not change plan.md",
	})

	got := listTask(t, root, "task-one")

	assert.Equal(t, app.GroupFailed, got.Group)
	assert.Equal(t, "plan failed: pi did not change plan.md", got.Need)
	assert.Equal(t, ended, got.Changed)
	assert.Equal(t, pipeline.StateFailed, phaseState(got.Phases, artifact.PhasePlan))

	t.Run("newer artifact hides the failure", func(t *testing.T) {
		later := ended.Add(time.Second)
		require.NoError(t, os.Chtimes(filepath.Join(dir, "plan.md"), later, later))

		got := listTask(t, root, "task-one")

		assert.Equal(t, app.GroupNeedsYou, got.Group)
		assert.Equal(t, "plan review, 0 decisions", got.Need)
	})

	t.Run("failure in the same second stays", func(t *testing.T) {
		require.NoError(t, os.Chtimes(filepath.Join(dir, "plan.md"), ended, ended))
		writeRunState(t, dir, runstate.State{
			Phase: "plan", StartedAt: ended.Add(-time.Minute), EndedAt: ended,
			Result: runstate.ResultFailed, Reason: "pi did not change plan.md",
		})

		got := listTask(t, root, "task-one")

		assert.Equal(t, app.GroupFailed, got.Group)
	})

	t.Run("empty phase", func(t *testing.T) {
		require.NoError(t, os.Chtimes(filepath.Join(dir, "plan.md"), ended, ended))
		writeRunState(t, dir, runstate.State{
			PID: 42, StartedAt: ended.Add(-time.Minute),
			EndedAt: ended, Result: runstate.ResultFailed,
			Reason: "pi does not list the skill pear-verify",
		})

		got := listTask(t, root, "task-one")

		assert.Equal(t, app.GroupFailed, got.Group)
		assert.Equal(t, "failed: pi does not list the skill pear-verify", got.Need)
	})
}

func TestTaskListGroupsInOrder(t *testing.T) {
	root := listRepo(t)
	base := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	listWrite(t, root, "a-ready", map[string]string{"ingest.md": listIngest("a-ready", "Ready")})
	listWrite(t, root, "b-failed", map[string]string{"plan.md": "---\ntask_id: b-failed\n"})
	runDir := listWrite(t, root, "c-running", map[string]string{"ingest.md": listIngest("c-running", "Running")})
	lock := lockTask(t, runDir)
	writeRunState(t, runDir, runstate.State{Phase: "research", StartedAt: base.Add(time.Minute)})

	got := listRead(t, root)

	require.Len(t, got, 3)
	assert.Equal(t, "b-failed", got[0].ID)
	assert.Equal(t, app.GroupFailed, got[0].Group)
	assert.Equal(t, "c-running", got[1].ID)
	assert.Equal(t, app.GroupRunning, got[1].Group)
	assert.Equal(t, "a-ready", got[2].ID)
	require.NoError(t, lock.Release())
}

func TestTaskListFollowsRunStateChanges(t *testing.T) {
	root, dir := setupFailedTask(t)
	lst := app.NewTaskList(root)
	firstStart := time.Date(2027, 1, 2, 9, 12, 0, 0, time.UTC)
	secondStart := time.Date(2027, 1, 2, 9, 13, 0, 0, time.UTC)
	writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: firstStart})

	first, err := lst.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, app.GroupNeedsYou, listOnly(t, first, "task-one").Group)

	// The lock changes without a change of run.json.
	lock := lockTask(t, dir)
	running, err := lst.Read(context.Background())
	require.NoError(t, err)
	got := listOnly(t, running, "task-one")
	assert.Equal(t, app.GroupRunning, got.Group)
	assert.Equal(t, "plan", got.Need)

	// run.json is read again only when its size or time changed.
	path := runstate.StatePath(dir)
	stamp, err := os.Stat(path)
	require.NoError(t, err)
	writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: secondStart})
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, stamp.Size(), info.Size())
	require.NoError(t, os.Chtimes(path, stamp.ModTime(), stamp.ModTime()))
	same, err := lst.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, firstStart, listOnly(t, same, "task-one").Start, "same stamp is not read again")

	require.NoError(t, os.Chtimes(path, stamp.ModTime().Add(time.Second), stamp.ModTime().Add(time.Second)))
	changed, err := lst.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, secondStart, listOnly(t, changed, "task-one").Start, "a new stamp is read")
	require.NoError(t, lock.Release())
}

func TestTaskListRunStateCallsNoExtraGit(t *testing.T) {
	root := listRepo(t)
	tip := listCommitBranch(t, root, "feat/task")
	dir := listWrite(t, root, "task-one", map[string]string{
		"ingest.md":    listIngest("task-one", "Git"),
		"research.md":  listResearch("task-one", "pass", 0, 0),
		"plan.md":      listPlan("task-one", "approved", 0),
		"implement.md": listImplement("task-one", "complete", "pass", "feat/task"),
		"verify.md":    listVerifyGo("task-one", tip[:7]),
	})
	logPath := listInstallFakeGit(t)
	lst := app.NewTaskList(root)
	_, err := lst.Read(context.Background())
	require.NoError(t, err)

	resetLog(t, logPath)
	now := time.Now().UTC()
	writeRunState(t, dir, runstate.State{
		Phase: "plan", StartedAt: now.Add(-time.Minute),
		EndedAt: now, Result: runstate.ResultEnded,
	})
	_, err = lst.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, countGitLines(t, logPath), "a run.json change calls no git")
}

func TestTaskListKeepsTaskWhileArtifactIsHalfWritten(t *testing.T) {
	t.Run("keeps the last task it could read", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		lst := app.NewTaskList(root)
		got, err := lst.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, app.GroupNeedsYou, listOnly(t, got, "task-one").Group)

		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: time.Now().UTC()})
		writeTaskFile(t, dir, "plan.md", "---\ntask_id: task-one\n")
		got, err = lst.Read(context.Background())
		require.NoError(t, err)
		running := listOnly(t, got, "task-one")
		assert.Equal(t, app.GroupRunning, running.Group)
		assert.Equal(t, "plan", running.Need)

		require.NoError(t, lock.Release())
		got, err = lst.Read(context.Background())
		require.NoError(t, err)
		broken := listOnly(t, got, "task-one")
		assert.Equal(t, app.GroupFailed, broken.Group)
		assert.Equal(t, "cannot read plan.md", broken.Need)
	})

	t.Run("loads the readable files when opened in the middle", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: time.Now().UTC()})
		writeTaskFile(t, dir, "plan.md", "---\ntask_id: task-one\n")

		got := listTask(t, root, "task-one")
		assert.Equal(t, app.GroupRunning, got.Group)
		assert.Equal(t, "plan", got.Need)
		assert.Equal(t, pipeline.StateRunning, phaseState(got.Phases, artifact.PhasePlan))
		assert.Equal(t, "Task", got.Title)

		require.NoError(t, lock.Release())
		broken := listTask(t, root, "task-one")
		assert.Equal(t, app.GroupFailed, broken.Group)
		assert.Equal(t, "cannot read plan.md", broken.Need)
	})
}

func TestOverviewRunState(t *testing.T) {
	t.Run("running implement shows the phase and steps", func(t *testing.T) {
		root := listRepo(t)
		id := "task-one"
		dir := listWrite(t, root, id, map[string]string{
			"ingest.md":   listIngest(id, "Task"),
			"research.md": listResearch(id, "pass", 0, 0),
			"plan.md":     listPlan(id, "approved", 0),
		})
		implement := "---\ntask_id: task-one\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: in_progress\ngate: not_run\nbranch: feat/task-one\nbase_commit: a1b2c3d\ncommits: []\nsteps_total: 14\nsteps_done: 9\ndeviations: 0\n---\n"
		writeTaskFile(t, dir, "implement.md", implement)
		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{Phase: "implement", StartedAt: time.Now().UTC()})

		ov := ovRead(t, root)

		assert.Equal(t, "implement running", ov.State)
		assert.Equal(t, pipeline.StateRunning, ov.Symbol)
		assert.Equal(t, "9 of 14 steps", ov.Detail)
		assert.Empty(t, ov.Choices)
		assert.Empty(t, ov.Needs)
		assert.Equal(t, artifact.PhaseImplement, ov.Current)
		assert.Equal(t, pipeline.StateRunning, ovPhase(t, ov, artifact.PhaseImplement).State)
		require.NoError(t, lock.Release())
	})

	t.Run("running unknown details", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: time.Now().UTC()})

		ov := ovRead(t, root)

		assert.Equal(t, "plan running", ov.State)
		assert.Empty(t, ov.Detail)
		assert.Empty(t, ov.Choices)
		assert.Empty(t, ov.Needs)
		require.NoError(t, lock.Release())
	})

	t.Run("starting and unknown phase", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{StartedAt: time.Now().UTC()})
		ov := ovRead(t, root)
		assert.Equal(t, "starting", ov.State)
		assert.Equal(t, pipeline.StateRunning, ov.Symbol)

		require.NoError(t, os.Remove(runstate.StatePath(dir)))
		ov = ovRead(t, root)
		assert.Equal(t, "running", ov.State)
		assert.Equal(t, pipeline.StateRunning, ov.Symbol)
		require.NoError(t, lock.Release())
	})

	t.Run("failed keeps gate choices and shows log", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		ended := time.Date(2027, 1, 2, 9, 36, 9, 500_000_000, time.UTC)
		writeRunState(t, dir, runstate.State{
			Phase: "plan", StartedAt: ended.Add(-time.Minute),
			Log:     "logs/plan-20270102T093500.000Z.jsonl",
			EndedAt: ended, Result: runstate.ResultFailed,
			Reason: "pi did not change plan.md",
		})

		ov := ovRead(t, root)

		assert.Equal(t, "plan failed: pi did not change plan.md", ov.State)
		assert.Equal(t, pipeline.StateFailed, ov.Symbol)
		assert.Equal(t, ".agents/work/task-one/logs/plan-20270102T093500.000Z.jsonl", ov.Log)
		assert.Equal(t, []string{"approve", "give feedback with pear-plan"}, ov.Choices)
		assert.NotEmpty(t, ov.Needs)
	})

	t.Run("failed with empty phase", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		ended := time.Date(2027, 1, 2, 9, 36, 9, 500_000_000, time.UTC)
		writeRunState(t, dir, runstate.State{
			StartedAt: ended.Add(-time.Minute), EndedAt: ended,
			Result: runstate.ResultFailed, Reason: "missing skill",
		})

		ov := ovRead(t, root)

		assert.Equal(t, "failed: missing skill", ov.State)
		assert.Empty(t, ov.Log)
	})

	t.Run("newer artifact hides failure", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		ended := time.Date(2027, 1, 2, 9, 36, 9, 0, time.UTC)
		later := ended.Add(time.Second)
		require.NoError(t, os.Chtimes(filepath.Join(dir, "plan.md"), later, later))
		writeRunState(t, dir, runstate.State{
			Phase: "plan", StartedAt: ended.Add(-time.Minute),
			EndedAt: ended, Result: runstate.ResultFailed, Reason: "old",
		})

		ov := ovRead(t, root)

		assert.Equal(t, "plan needs your review", ov.State)
		assert.Empty(t, ov.Log)
	})

	t.Run("interrupted shows the message", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: time.Now().UTC()})

		ov := ovRead(t, root)

		assert.True(t, ov.Interrupted)
		assert.Equal(t, "plan needs your review", ov.State)
	})

	t.Run("ended and stopped show artifacts", func(t *testing.T) {
		for _, result := range []string{runstate.ResultEnded, runstate.ResultStopped} {
			root, dir := setupFailedTask(t)
			ended := time.Date(2027, 1, 2, 9, 36, 9, 0, time.UTC)
			writeRunState(t, dir, runstate.State{
				Phase: "plan", StartedAt: ended.Add(-time.Minute),
				EndedAt: ended, Result: result,
			})
			ov := ovRead(t, root)
			assert.False(t, ov.Interrupted)
			assert.Equal(t, "plan needs your review", ov.State)
		}
	})

	t.Run("spec from run.json when there is no other source", func(t *testing.T) {
		root := listRepo(t)
		require.NoError(t, os.MkdirAll(filepath.Join(root, "specs"), 0o755))
		specPath := filepath.Join(root, "specs", "task-one.md")
		require.NoError(t, os.WriteFile(specPath, []byte("the spec text\n"), 0o644))
		dir := filepath.Join(root, ".agents", "work", "task-one")
		ended := time.Date(2027, 1, 2, 9, 36, 9, 0, time.UTC)
		writeRunState(t, dir, runstate.State{
			Phase: "ingest", StartedAt: ended.Add(-time.Minute),
			EndedAt: ended, Result: runstate.ResultEnded, Spec: specPath,
		})

		ov := ovRead(t, root)

		assert.Equal(t, specPath, ov.Spec.Path)
		assert.Equal(t, "specs/task-one.md", ov.Spec.Name)
		assert.Equal(t, "the spec text\n", ov.Spec.Text)
		assert.Equal(t, "task-one", ov.Title)
	})
}

func TestOverviewKeepsTaskWhileArtifactIsHalfWritten(t *testing.T) {
	t.Run("keeps the last task it could read", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		reader := app.NewOverviewReader(root, "task-one")
		_, err := reader.Read(context.Background())
		require.NoError(t, err)

		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: time.Now().UTC()})
		writeTaskFile(t, dir, "plan.md", "---\ntask_id: task-one\n")
		ov, err := reader.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "plan running", ov.State)
		assert.Empty(t, ov.Broken)
		assert.NotContains(t, ov.State, "cannot read")

		require.NoError(t, lock.Release())
		ov, err = reader.Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "plan.md", ov.Broken)
		assert.Contains(t, ov.State, "cannot read plan.md")
	})

	t.Run("loads readable files when opened in the middle", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: time.Now().UTC()})
		writeTaskFile(t, dir, "plan.md", "---\ntask_id: task-one\n")

		ov := ovRead(t, root)
		assert.Equal(t, "plan running", ov.State)
		assert.Empty(t, ov.Broken)
		assert.Equal(t, pipeline.StateRunning, ovPhase(t, ov, artifact.PhasePlan).State)
		assert.Equal(t, "Task", ov.Title)

		require.NoError(t, lock.Release())
		broken := ovRead(t, root)
		assert.Equal(t, "plan.md", broken.Broken)
		assert.Contains(t, broken.State, "cannot read plan.md")
	})

	t.Run("error after the run ended", func(t *testing.T) {
		root, dir := setupFailedTask(t)
		lock := lockTask(t, dir)
		writeRunState(t, dir, runstate.State{Phase: "plan", StartedAt: time.Now().UTC()})
		writeTaskFile(t, dir, "plan.md", "---\ntask_id: task-one\n")
		_, err := app.NewOverviewReader(root, "task-one").Read(context.Background())
		require.NoError(t, err)

		require.NoError(t, lock.Release())
		ov, err := app.NewOverviewReader(root, "task-one").Read(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "plan.md", ov.Broken)
	})
}

func TestApprovalDoesNotTouchRunRecord(t *testing.T) {
	root, dir := setupFailedTask(t)
	ended := time.Date(2027, 1, 2, 9, 36, 9, 0, time.UTC)
	writeRunState(t, dir, runstate.State{
		Phase: "plan", StartedAt: ended.Add(-time.Minute),
		EndedAt: ended, Result: runstate.ResultEnded,
	})
	before, err := os.ReadFile(runstate.StatePath(dir))
	require.NoError(t, err)
	_, status, _, err := run.ReadSourceState(context.Background(), root, dir)
	require.NoError(t, err)
	require.Equal(t, pipeline.GatePlanReview, status.Next.Gate)
	runner := &run.Runner{Root: root, Dir: dir, TaskID: "task-one"}
	gate := &run.Gate{Task: artifact.Task{}, Action: status.Next}
	require.NoError(t, app.New(runner).Apply(context.Background(), gate, pipeline.Choice{
		Kind: pipeline.ChoiceApprove, Phase: artifact.PhasePlan,
	}))

	after, err := os.ReadFile(runstate.StatePath(dir))
	require.NoError(t, err)
	assert.Equal(t, before, after)
	data, err := os.ReadFile(filepath.Join(dir, "plan.md"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "review: approved")
	held, err := runstate.Held(dir)
	require.NoError(t, err)
	assert.False(t, held)
}

func TestOverviewHeldLockWithEndIsNotRunning(t *testing.T) {
	root, dir := setupFailedTask(t)
	ended := time.Date(2027, 1, 2, 9, 36, 9, 0, time.UTC)
	writeRunState(t, dir, runstate.State{
		Phase: "plan", StartedAt: ended.Add(-time.Minute),
		EndedAt: ended, Result: runstate.ResultEnded,
	})
	lock := lockTask(t, dir)

	ov := ovRead(t, root)

	assert.Equal(t, "plan needs your review", ov.State)
	assert.Equal(t, pipeline.StateNeedsReview, ov.Symbol)
	require.NoError(t, lock.Release())
}

func TestRunStateDoesNotChangeNextAction(t *testing.T) {
	root, dir := setupFailedTask(t)
	beforeList := listTask(t, root, "task-one")
	beforeOv := ovRead(t, root)

	ended := time.Date(2027, 1, 2, 9, 36, 9, 0, time.UTC)
	writeRunState(t, dir, runstate.State{
		Phase: "plan", StartedAt: ended.Add(-time.Minute),
		EndedAt: ended, Result: runstate.ResultEnded,
	})

	afterList := listTask(t, root, "task-one")
	afterOv := ovRead(t, root)

	assert.Equal(t, beforeList.Group, afterList.Group)
	assert.Equal(t, beforeList.Need, afterList.Need)
	assert.Equal(t, beforeList.Phase, afterList.Phase)
	assert.Equal(t, beforeOv.State, afterOv.State)
	assert.Equal(t, beforeOv.Current, afterOv.Current)
	assert.Equal(t, beforeOv.Gate, afterOv.Gate)
}
