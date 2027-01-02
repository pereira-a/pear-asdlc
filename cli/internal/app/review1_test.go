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
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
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

func phaseArtifactForTest(phase artifact.Phase) string {
	switch phase {
	case artifact.PhaseIngest:
		return "---\ntask_id: task-one\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nopen_questions: 1\nblocking_questions: 0\nassumptions: 2\n---\n\n## Open questions\n\n| ID | Question | Blocking | Who can answer |\n|----|----------|----------|----------------|\n| Q-1 | Why? | no | PO |\n\n## Assumptions\n\n| ID | Assumption | Why | Risk if wrong |\n|----|------------|-----|---------------|\n| A-1 | One | a | low |\n| A-2 | Two | b | low |\n"
	case artifact.PhaseResearch:
		return "---\ntask_id: task-one\nphase: research\nversion: 1\nbased_on_ingest_version: 1\nstatus: complete\ngate: pass\nblocking_questions: 1\ncontradicted_assumptions: 1\n---\n\n## Open questions\n\n| ID | Question | Blocking | Who can answer |\n|----|----------|----------|----------------|\n| RQ-1 | Why? | yes | PO |\n\n## Assumptions check\n\n| Ingest ID | Status | Evidence |\n|-----------|--------|----------|\n| A-1 | contradicted | a.go |\n"
	case artifact.PhasePlan:
		return "---\ntask_id: task-one\nphase: plan\nversion: 1\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: approved\ndecisions_for_review: 1\nphases: 2\nsteps: 3\n---\n"
	case artifact.PhaseImplement:
		return "---\ntask_id: task-one\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: in_progress\ngate: not_run\nbranch: feat/task-one\nbase_commit: a1b2c3d\ncommits: []\nsteps_total: 14\nsteps_done: 9\ndeviations: 0\n---\n"
	case artifact.PhaseVerify:
		return "---\ntask_id: task-one\nphase: verify\nversion: 1\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: GO\nblockers: 0\nnotes: 0\nverified_commit: a1b2c3d\n---\n\n## Acceptance criteria\n\n| AC | Verdict | Notes |\n|----|---------|-------|\n| AC-1 | met | ok |\n\n## Findings\n\nNone.\n"
	case artifact.PhasePR:
		return "---\ntask_id: task-one\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: prepared\nreview: pending\napproval:\nhead_commit: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\nbase: main\nhead: feat/task-one\nstate: draft\nlabels: []\nreviewers: []\npr_url:\npr_number:\nfailure:\n---\n\n## Title\n\n`feat: test (task-one)`\n\n## Description\n\nThe description.\n"
	}
	return ""
}

type phaseResultCase struct {
	phase        artifact.Phase
	withArtifact bool
	failed       bool
	wantState    pipeline.State
	wantResult   string
}

func phaseResultCases() []phaseResultCase {
	normal := map[artifact.Phase]string{
		artifact.PhaseIngest:    "1 open question · 2 assumptions",
		artifact.PhaseResearch:  "1 blocking question · 1 contradicted assumption",
		artifact.PhasePlan:      "approved · 2 phases · 3 steps",
		artifact.PhaseImplement: "9 of 14 steps · gate not run",
		artifact.PhaseVerify:    "GO · 1 of 1 criteria met",
		artifact.PhasePR:        "prepared, not open yet",
	}
	defaultState := map[bool]pipeline.State{false: pipeline.StateRunning, true: pipeline.StateFailed}
	defaultResult := map[bool]string{false: "running", true: "failed"}
	var cases []phaseResultCase
	for _, phase := range artifact.Phases() {
		for _, failed := range []bool{false, true} {
			for _, withArtifact := range []bool{false, true} {
				want := defaultResult[failed]
				if withArtifact {
					want = normal[phase]
				}
				cases = append(cases, phaseResultCase{
					phase: phase, withArtifact: withArtifact, failed: failed,
					wantState: defaultState[failed], wantResult: want,
				})
			}
		}
	}
	return cases
}

func runPhaseResultCase(t *testing.T, tc phaseResultCase) {
	t.Helper()
	root := listRepo(t)
	dir := filepath.Join(root, ".agents", "work", taskID)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	if tc.withArtifact {
		path := filepath.Join(dir, tc.phase.File())
		require.NoError(t, os.WriteFile(path, []byte(phaseArtifactForTest(tc.phase)), 0o644))
		old := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
		require.NoError(t, os.Chtimes(path, old, old))
	}
	now := time.Now().UTC()
	state := runstate.State{Phase: string(tc.phase), StartedAt: now.Add(-time.Minute)}
	if tc.failed {
		state.EndedAt = now
		state.Result = runstate.ResultFailed
		state.Reason = "boom"
	}
	writeRunState(t, dir, state)
	var lock *runstate.Lock
	if !tc.failed {
		lock = lockTask(t, dir)
	}
	ov := ovRead(t, root)
	got := ovPhase(t, ov, tc.phase)
	assert.Equal(t, tc.wantState, got.State)
	assert.Equal(t, tc.wantResult, got.Result)
	if lock != nil {
		require.NoError(t, lock.Release())
	}
}

func TestOverviewPhaseResultForRun(t *testing.T) {
	for _, tc := range phaseResultCases() {
		name := fmt.Sprintf("%s/artifact=%v/failed=%v", tc.phase, tc.withArtifact, tc.failed)
		t.Run(name, func(t *testing.T) {
			runPhaseResultCase(t, tc)
		})
	}
}

func TestUnreadableLockOrRecordDoesNotHideTask(t *testing.T) {
	cases := []struct {
		name string
		make func(t *testing.T, dir string)
	}{
		{
			name: "lock cannot be opened",
			make: func(t *testing.T, dir string) {
				require.NoError(t, os.Symlink("run.lock", filepath.Join(dir, "run.lock")))
			},
		},
		{
			name: "run.json cannot be opened",
			make: func(t *testing.T, dir string) {
				require.NoError(t, os.Symlink("run.json", filepath.Join(dir, "run.json")))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := listRepo(t)
			listWrite(t, root, "bad-task", map[string]string{
				"ingest.md": listIngest("bad-task", "Bad task"),
			})
			listWrite(t, root, "good-task", map[string]string{
				"ingest.md": listIngest("good-task", "Good task"),
			})
			tc.make(t, filepath.Join(root, ".agents", "work", "bad-task"))

			got, err := app.NewTaskList(root).Read(context.Background())

			require.NoError(t, err)
			require.Len(t, got, 2)
			bad := listOnly(t, got, "bad-task")
			good := listOnly(t, got, "good-task")
			assert.NotEqual(t, app.GroupRunning, bad.Group)
			assert.Equal(t, app.GroupReady, good.Group)
			assert.Equal(t, "research is next", good.Need)

			ov, err := app.NewOverviewReader(root, "bad-task").Read(context.Background())
			require.NoError(t, err)
			assert.NotEqual(t, pipeline.StateRunning, ov.Symbol)
		})
	}
}

func TestChoicesDoNotRunWhenNextActionChanged(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(t *testing.T) (root, dir, specPath string, gate *run.Gate)
		choice pipeline.Choice
	}{
		{
			name: "prepare pull request",
			setup: func(t *testing.T) (string, string, string, *run.Gate) {
				root, dir, specPath := setupPlanTask(t)
				writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(1))
				writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete())
				writeArtifact(t, filepath.Join(dir, "verify.md"), verifySkipped(1, 1))
				newFakePi(t)
				a := app.New(newRunner(t, root, dir, specPath, &recorder{}))
				gate, err := a.Run(context.Background())
				require.NoError(t, err)
				require.NotNil(t, gate)
				require.Equal(t, pipeline.GateFinalReview, gate.Action.Gate)
				writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(2))
				return root, dir, specPath, gate
			},
			choice: pipeline.Choice{Kind: pipeline.ChoicePR, Phase: artifact.PhasePR},
		},
		{
			name: "verify again",
			setup: func(t *testing.T) (string, string, string, *run.Gate) {
				root, dir, specPath := setupPlanTask(t)
				writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(1))
				writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete())
				writeArtifact(t, filepath.Join(dir, "verify.md"), verifyNoGo(1, 2, 1, "implement"))
				newFakePi(t)
				a := app.New(newRunner(t, root, dir, specPath, &recorder{}))
				gate, err := a.Run(context.Background())
				require.NoError(t, err)
				require.NotNil(t, gate)
				require.Equal(t, pipeline.GateRepeatedNoGo, gate.Action.Gate)
				writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(2))
				return root, dir, specPath, gate
			},
			choice: pipeline.Choice{Kind: pipeline.ChoiceVerify, Phase: artifact.PhaseVerify},
		},
		{
			name: "skip verification",
			setup: func(t *testing.T) (string, string, string, *run.Gate) {
				root, dir, specPath := setupPlanTask(t)
				writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(1))
				writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete())
				writeArtifact(t, filepath.Join(dir, "verify.md"), verifyNoGo(1, 2, 1, "implement"))
				newFakePi(t)
				a := app.New(newRunner(t, root, dir, specPath, &recorder{}))
				gate, err := a.Run(context.Background())
				require.NoError(t, err)
				require.NotNil(t, gate)
				require.Equal(t, pipeline.GateRepeatedNoGo, gate.Action.Gate)
				writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(2))
				return root, dir, specPath, gate
			},
			choice: pipeline.Choice{Kind: pipeline.ChoiceSkip, Phase: artifact.PhaseVerify},
		},
		{
			name: "open pull request",
			setup: func(t *testing.T) (string, string, string, *run.Gate) {
				root, dir, tip, specPath := setupPRTask(t)
				writePreparedPR(t, dir, tip)
				approvePRFile(t, dir)
				editPR(t, dir, "status: prepared", "status: failed")
				editPR(t, dir, `failure: ""`, `failure: "first"`)
				newFakePi(t)
				a := app.New(newRunner(t, root, dir, specPath, &recorder{}))
				gate, err := a.Run(context.Background())
				require.NoError(t, err)
				require.NotNil(t, gate)
				require.Equal(t, pipeline.GateOpenFailed, gate.Action.Gate)
				editPR(t, dir, `failure: "first"`, `failure: "second"`)
				return root, dir, specPath, gate
			},
			choice: pipeline.Choice{Kind: pipeline.ChoiceOpen, Phase: artifact.PhasePR},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, dir, specPath, gate := tc.setup(t)
			fake := newFakePi(t)
			a := app.New(newRunner(t, root, dir, specPath, &recorder{}))

			require.NoError(t, a.Apply(context.Background(), gate, tc.choice))

			assert.Equal(t, 0, fake.sessionCount())
		})
	}
}
