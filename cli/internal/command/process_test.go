package command_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/command"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

// commandEnv makes the test binary run pear instead of the tests.
const commandEnv = "PEAR_TEST_COMMAND"

func TestMain(m *testing.M) {
	if os.Getenv(commandEnv) == "1" {
		root := command.NewRoot()
		if err := root.Execute(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	home, err := os.MkdirTemp("", "pear-command-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

type pearProcess struct {
	cmd    *exec.Cmd
	out    *lockedBuffer
	errOut *lockedBuffer
	done   chan error
}

func startPearProcess(t *testing.T, dir, input string, args ...string) *pearProcess {
	t.Helper()
	return startPearProcessReader(t, dir, strings.NewReader(input), args...)
}

func startPearProcessReader(t *testing.T, dir string, input io.Reader, args ...string) *pearProcess {
	t.Helper()
	p := &pearProcess{
		cmd:    exec.Command(os.Args[0], args...),
		out:    &lockedBuffer{},
		errOut: &lockedBuffer{},
		done:   make(chan error, 1),
	}
	p.cmd.Dir = dir
	p.cmd.Env = append(os.Environ(), commandEnv+"=1")
	p.cmd.Stdin = input
	p.cmd.Stdout = p.out
	p.cmd.Stderr = p.errOut
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, p.cmd.Start())
	go func() { p.done <- p.cmd.Wait() }()
	t.Cleanup(func() {
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
		select {
		case err := <-p.done:
			_ = err
		default:
		}
	})
	return p
}

func (p *pearProcess) wait(t *testing.T, timeout time.Duration) error {
	t.Helper()
	select {
	case err := <-p.done:
		return err
	case <-time.After(timeout):
		t.Fatal("pear did not stop")
		return nil
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	require.Eventually(t, func() bool {
		_, err := os.Stat(path)
		return err == nil
	}, 5*time.Second, 10*time.Millisecond, "file %s did not appear", path)
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	return exitErr.ExitCode()
}

func setupPlanRunTask(t *testing.T) (root, dir, specPath string) {
	t.Helper()
	root = setupRunRepo(t)
	specPath = writeSpec(t)
	dir = runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	return root, dir, specPath
}

func waitScript(holding, release string) string {
	return fmt.Sprintf(`echo waiting > %q
while [ ! -f %q ]; do sleep 0.02; done
`, holding, release)
}

func assertNoTemporaryFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		assert.NotContains(t, entry.Name(), ".tmp", "temporary file left: %s", entry.Name())
	}
}

func TestRunHoldsLockAndRecordsSession(t *testing.T) {
	root, dir, specPath := setupPlanRunTask(t)
	writeArtifact(t, filepath.Join(dir, "plan.md"), "---\ntask_id: task-one\nphase: plan\nversion: 1\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: draft\n---\n")
	stateDir := t.TempDir()
	holding := filepath.Join(stateDir, "holding")
	release := filepath.Join(stateDir, "release")
	finish := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	newFakePi(t, waitScript(holding, release)+finish)

	first := startPearProcess(t, root, "q\n", "run", runTaskID, specPath)
	waitForFile(t, holding)

	state, ok, err := runstate.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "plan", state.Phase)
	assert.Greater(t, state.PID, 0)
	assert.NotEmpty(t, state.PIDStart)
	assert.Greater(t, state.AgentPID, 0)
	assert.NotEmpty(t, state.AgentPIDStart)
	assert.False(t, state.StartedAt.IsZero())
	assert.True(t, state.EndedAt.IsZero())
	assert.Empty(t, state.Result)
	assert.Equal(t, specPath, state.Spec)
	assert.True(t, strings.HasPrefix(state.Log, "logs/plan-"))
	assert.FileExists(t, filepath.Join(dir, state.Log))
	held, err := runstate.Held(dir)
	require.NoError(t, err)
	assert.True(t, held)

	statusOut, _, statusErr := runPear(t, "", "status", runTaskID)
	require.NoError(t, statusErr)
	assert.Contains(t, statusOut, "Task: task-one\nRuns:   plan, since "+state.StartedAt.Local().Format("15:04")+"\n")

	tasks, listErr := app.NewTaskList(root).Read(context.Background())
	require.NoError(t, listErr)
	require.Len(t, tasks, 1)
	assert.Equal(t, app.GroupRunning, tasks[0].Group)
	assert.Equal(t, "plan", tasks[0].Need)
	ov, ovErr := app.NewOverviewReader(root, runTaskID).Read(context.Background())
	require.NoError(t, ovErr)
	assert.Equal(t, "plan running", ov.State)
	assert.Equal(t, pipeline.StateRunning, ov.Symbol)

	second := startPearProcess(t, root, "", "run", runTaskID, specPath)
	start := time.Now()
	err = second.wait(t, 5*time.Second)
	elapsed := time.Since(start)
	assert.Equal(t, 1, exitCode(t, err))
	assert.GreaterOrEqual(t, elapsed, 900*time.Millisecond)
	assert.Less(t, elapsed, 3*time.Second)
	assert.Contains(t, second.errOut.String(), "task-one already runs: plan, since ")

	feedback := startPearProcess(t, root, "", "feedback", runTaskID, "plan")
	start = time.Now()
	err = feedback.wait(t, 5*time.Second)
	elapsed = time.Since(start)
	assert.Equal(t, 1, exitCode(t, err))
	assert.GreaterOrEqual(t, elapsed, 900*time.Millisecond)
	assert.Contains(t, feedback.errOut.String(), "task-one already runs: plan, since ")
	assert.NotContains(t, feedback.out.String(), "Write your feedback")

	require.NoError(t, os.WriteFile(release, nil, 0o644))
	err = first.wait(t, 5*time.Second)
	assert.Equal(t, 1, exitCode(t, err), "pear stops at the gate")
	assert.Contains(t, first.out.String(), "review plan.md")

	state, ok, err = runstate.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "plan", state.Phase)
	assert.False(t, state.EndedAt.IsZero())
	assert.Equal(t, runstate.ResultEnded, state.Result)
	assert.Empty(t, state.Reason)
	held, err = runstate.Held(dir)
	require.NoError(t, err)
	assert.False(t, held)
	assertNoTemporaryFiles(t, dir)
}

func TestKilledPearKeepsLockWhileAgentLives(t *testing.T) {
	root, dir, specPath := setupPlanRunTask(t)
	stateDir := t.TempDir()
	holding := filepath.Join(stateDir, "holding")
	release := filepath.Join(stateDir, "release")
	finish := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	newFakePi(t, waitScript(holding, release)+finish, finish)

	first := startPearProcess(t, root, "q\n", "run", runTaskID, specPath)
	waitForFile(t, holding)
	require.NoError(t, first.cmd.Process.Kill())
	err := first.wait(t, 5*time.Second)
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)

	held, err := runstate.Held(dir)
	require.NoError(t, err)
	assert.True(t, held, "the fake agent keeps the lock")

	refused := startPearProcess(t, root, "", "run", runTaskID, specPath)
	start := time.Now()
	err = refused.wait(t, 5*time.Second)
	assert.Equal(t, 1, exitCode(t, err))
	assert.GreaterOrEqual(t, time.Since(start), 900*time.Millisecond)
	assert.Contains(t, refused.errOut.String(), "task-one already runs: plan, since ")

	require.NoError(t, syscall.Kill(-first.cmd.Process.Pid, syscall.SIGKILL))
	require.Eventually(t, func() bool {
		held, err := runstate.Held(dir)
		return err == nil && !held
	}, 3*time.Second, 10*time.Millisecond)

	state, ok, err := runstate.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, state.EndedAt.IsZero(), "the record has no end after a kill")

	again := startPearProcess(t, root, "q\n", "run", runTaskID, specPath)
	err = again.wait(t, 5*time.Second)
	assert.Equal(t, 1, exitCode(t, err))
	assert.Contains(t, again.out.String(), "review plan.md")
	state, ok, err = runstate.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, runstate.ResultEnded, state.Result)
}

func TestSignalStopsSessionAsStopped(t *testing.T) {
	for _, tc := range []struct {
		name string
		sig  syscall.Signal
	}{
		{name: "ctrl+c", sig: syscall.SIGINT},
		{name: "SIGTERM", sig: syscall.SIGTERM},
		{name: "SIGHUP", sig: syscall.SIGHUP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, dir, specPath := setupPlanRunTask(t)
			stateDir := t.TempDir()
			holding := filepath.Join(stateDir, "holding")
			script := fmt.Sprintf(`trap 'exit 0' TERM INT HUP
echo waiting > %q
while true; do sleep 0.05; done
`, holding)
			newFakePi(t, script)

			p := startPearProcess(t, root, "q\n", "run", runTaskID, specPath)
			waitForFile(t, holding)
			require.NoError(t, p.cmd.Process.Signal(tc.sig))
			_ = p.wait(t, 10*time.Second)

			require.Eventually(t, func() bool {
				held, err := runstate.Held(dir)
				return err == nil && !held
			}, 3*time.Second, 10*time.Millisecond)
			state, ok, err := runstate.Read(dir)
			require.NoError(t, err)
			require.True(t, ok)
			assert.Equal(t, runstate.ResultStopped, state.Result)
			assert.Empty(t, state.Reason)
			assert.False(t, state.EndedAt.IsZero())
			assert.Equal(t, "plan", state.Phase)
		})
	}
}

func TestRecordFailureBeforeSession(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	fake := newFakePi(t)
	fake.setSkills("pear-ingest", "pear-research", "pear-plan", "pear-implement", "pear-pr")

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pear-verify")

	dir := runTaskDir(root)
	state, ok, err := runstate.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Empty(t, state.Phase)
	assert.Equal(t, runstate.ResultFailed, state.Result)
	assert.Equal(t, "pi does not list the skill pear-verify", state.Reason)
	assert.False(t, state.StartedAt.IsZero())
	assert.False(t, state.EndedAt.IsZero())
	assert.Empty(t, state.Log)
	assert.Zero(t, state.AgentPID)
	assert.Equal(t, specPath, state.Spec)
	assertNoTemporaryFiles(t, dir)

	tasks, listErr := app.NewTaskList(root).Read(context.Background())
	require.NoError(t, listErr)
	require.Len(t, tasks, 1)
	assert.Equal(t, app.GroupFailed, tasks[0].Group)
	assert.Equal(t, "failed: pi does not list the skill pear-verify", tasks[0].Need)
	ov, ovErr := app.NewOverviewReader(root, runTaskID).Read(context.Background())
	require.NoError(t, ovErr)
	assert.Equal(t, "failed: pi does not list the skill pear-verify", ov.State)
	assert.Equal(t, pipeline.StateFailed, ov.Symbol)
}

func TestRecordFailureOfSession(t *testing.T) {
	_, dir, specPath := setupPlanRunTask(t)
	newFakePi(t, settledEvents)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "did not change")

	state, ok, err := runstate.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "plan", state.Phase)
	assert.Equal(t, runstate.ResultFailed, state.Result)
	assert.Equal(t, "pi did not change plan.md", state.Reason)
	assert.Greater(t, state.AgentPID, 0)
	assert.True(t, strings.HasPrefix(state.Log, "logs/plan-"))
	assertNoTemporaryFiles(t, dir)
}

func TestRunAtGateIsNotHeldAndDoesNotWriteAnOldChoice(t *testing.T) {
	root, dir, specPath := setupPlanRunTask(t)
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	implement := settledEvents + writeScript(filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
	verify := settledEvents + writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1))
	fake := newFakePi(t, implement, verify)

	inReader, inWriter, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = inReader.Close(); _ = inWriter.Close() })
	first := startPearProcessReader(t, root, inReader, "run", runTaskID, specPath)
	require.Eventually(t, func() bool {
		return strings.Contains(first.out.String(), "1) approve")
	}, 5*time.Second, 10*time.Millisecond)

	held, err := runstate.Held(dir)
	require.NoError(t, err)
	assert.False(t, held, "the gate frees the lock")
	tasks, err := app.NewTaskList(root).Read(context.Background())
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	assert.Equal(t, app.GroupNeedsYou, tasks[0].Group)
	assert.Equal(t, "plan review, 0 decisions", tasks[0].Need)
	ov, err := app.NewOverviewReader(root, runTaskID).Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, pipeline.StateNeedsReview, ov.Symbol)

	// Another process approves the plan.
	require.NoError(t, artifact.SetReview(dir, artifact.ReviewApproved))
	approved, err := os.ReadFile(filepath.Join(dir, "plan.md"))
	require.NoError(t, err)
	old := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	require.NoError(t, os.Chtimes(filepath.Join(dir, "plan.md"), old, old))

	_, err = io.WriteString(inWriter, "1\n")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return strings.Contains(first.out.String(), "review the change, then run pear-pr")
	}, 5*time.Second, 10*time.Millisecond)

	after, err := os.ReadFile(filepath.Join(dir, "plan.md"))
	require.NoError(t, err)
	assert.Equal(t, approved, after)
	info, err := os.Stat(filepath.Join(dir, "plan.md"))
	require.NoError(t, err)
	assert.True(t, old.Equal(info.ModTime()), "the old choice wrote nothing")
	assert.Equal(t, 2, fake.sessionCount())

	_, err = io.WriteString(inWriter, "q\n")
	require.NoError(t, err)
	_ = first.wait(t, 5*time.Second)
}

func TestFeedbackReadsStateAgainAfterTyping(t *testing.T) {
	root, dir, _ := setupPlanRunTask(t)
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
	feedback := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
	fake := newFakePi(t, feedback)

	inReader, inWriter, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = inReader.Close(); _ = inWriter.Close() })
	p := startPearProcessReader(t, root, inReader, "feedback", runTaskID, "plan")
	require.Eventually(t, func() bool {
		return strings.Contains(p.out.String(), "Write your feedback for pear-plan.")
	}, 5*time.Second, 10*time.Millisecond)
	held, err := runstate.Held(dir)
	require.NoError(t, err)
	assert.False(t, held, "nobody holds the lock while waiting for text")

	writeArtifact(t, filepath.Join(dir, "verify.md"), verifyNoGo(runTaskID, 1, 1, 1, "implement"))
	_, err = io.WriteString(inWriter, "Use the new state.\n")
	require.NoError(t, err)
	err = p.wait(t, 5*time.Second)
	require.NoError(t, err)
	require.Equal(t, 1, fake.sessionCount())
	args := fake.args(1)
	require.NotEmpty(t, args)
	promptText := args[len(args)-1]
	assert.Contains(t, promptText, "Use the new state.")
	assert.Contains(t, promptText, "The blockers in the Findings section of .agents/work/task-one/verify.md are feedback.")
}

func TestRunRestoresRecordWhenItOnlyShowsGate(t *testing.T) {
	_, dir, specPath := setupPlanRunTask(t)
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	newFakePi(t)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped")
	assert.FileExists(t, filepath.Join(dir, "run.lock"))
	_, statErr := os.Stat(filepath.Join(dir, "run.json"))
	assert.ErrorIs(t, statErr, os.ErrNotExist)

	old := runstate.State{
		Phase: "implement", PID: 77, PIDStart: "123",
		StartedAt: time.Date(2027, 1, 2, 9, 12, 3, 120_000_000, time.UTC),
		Log:       "logs/implement-20270102T091203.120Z.jsonl",
		Spec:      specPath,
		EndedAt:   time.Date(2027, 1, 2, 9, 36, 9, 500_000_000, time.UTC),
		Result:    runstate.ResultFailed,
		Reason:    "pi did not change implement.md",
	}
	require.NoError(t, runstate.Write(dir, old))

	_, _, err = runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped")
	got, ok, err := runstate.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, old, got)
	assertNoTemporaryFiles(t, dir)
}
