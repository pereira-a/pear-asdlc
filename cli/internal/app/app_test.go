package app_test

import (
	"context"
	"io"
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
)

// setupPlanTask creates a task whose next phase is plan.
func setupPlanTask(t *testing.T) (root, dir, specPath string) {
	t.Helper()
	root = setupRepo(t)
	specPath = writeSpec(t)
	dir = taskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(1))
	return root, dir, specPath
}

func TestAppReturnsAtPlanReview(t *testing.T) {
	root := setupRepo(t)
	specPath := writeSpec(t)
	dir := taskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	ingest := settledEvents + writeScript(filepath.Join(dir, "ingest.md"), ingestDone(1))
	research := settledEvents + writeScript(filepath.Join(dir, "research.md"), researchDone(1))
	plan := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(1))
	implement := settledEvents + writeScript(filepath.Join(dir, "implement.md"), implementComplete())
	verify := settledEvents + writeScript(filepath.Join(dir, "verify.md"), verifySkipped(1, 1))
	fake := newFakePi(t, ingest, research, plan, implement, verify)
	rec := &recorder{}
	a := app.New(newRunner(t, root, dir, specPath, rec))

	gate, err := a.Run(context.Background())

	require.NoError(t, err)
	require.NotNil(t, gate)
	assert.Equal(t, pipeline.GatePlanReview, gate.Action.Gate)
	assert.Len(t, gate.Action.Choices(), 2)
	assert.NotEmpty(t, gate.View.Artifact)
	assert.NotEmpty(t, gate.View.Summary)
	assert.Equal(t, filepath.Join(dir, "plan.md"), gate.View.Artifact)
	for _, event := range []string{
		"started ingest", "finished ingest",
		"started research", "finished research",
		"started plan", "finished plan",
	} {
		assert.Contains(t, rec.events, event)
	}
	require.Equal(t, 3, fake.sessionCount())

	require.NoError(t, a.Apply(context.Background(), gate, pipeline.Choice{
		Kind: pipeline.ChoiceApprove, Phase: artifact.PhasePlan,
	}))
	gate, err = a.Run(context.Background())

	require.NoError(t, err)
	require.NotNil(t, gate)
	assert.Contains(t, rec.events, "started implement")
	assert.Equal(t, pipeline.GateFinalReview, gate.Action.Gate)
	require.Equal(t, 5, fake.sessionCount())
	assert.Equal(t, 1, fake.rpcCount())
}

func TestAppReportsProgressInOrder(t *testing.T) {
	t.Run("plan runs well", func(t *testing.T) {
		root, dir, specPath := setupPlanTask(t)
		plan := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(1))
		newFakePi(t, plan)
		rec := &recorder{}
		a := app.New(newRunner(t, root, dir, specPath, rec))

		gate, err := a.Run(context.Background())

		require.NoError(t, err)
		require.NotNil(t, gate)
		assert.Equal(t, []string{"notice", "started plan", "activity", "ended", "finished plan"}, rec.events)
	})

	t.Run("plan fails", func(t *testing.T) {
		root, dir, specPath := setupPlanTask(t)
		newFakePi(t, failedEvents)
		rec := &recorder{}
		a := app.New(newRunner(t, root, dir, specPath, rec))

		gate, err := a.Run(context.Background())

		require.Error(t, err)
		assert.Nil(t, gate)
		assert.Equal(t, []string{"notice", "started plan", "activity", "ended", "failed plan"}, rec.events)
		var phaseErr *run.PhaseError
		require.ErrorAs(t, err, &phaseErr)
		assert.Equal(t, artifact.PhasePlan, phaseErr.Phase)
		assert.Contains(t, phaseErr.Cause.Error(), "model failed")
		assert.FileExists(t, phaseErr.LogPath)
		assert.Equal(t, filepath.Join(dir, "logs"), filepath.Dir(phaseErr.LogPath))
		assert.Equal(t, "partial", phaseErr.LastMessage)
	})

	t.Run("SendFeedback when pi does not find the saved session", func(t *testing.T) {
		root, dir, specPath := setupPlanTask(t)
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(1))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now())
		missing := "echo \"No session found matching s-plan\" >&2\nexit 1\n"
		updated := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(2))
		fake := newFakePi(t, missing, updated)
		rec := &recorder{}
		runner := newRunner(t, root, dir, specPath, rec)
		a := app.New(runner)

		_, _, err := run.ReadState(context.Background(), root, dir, specPath)
		require.NoError(t, err)
		err = a.SendFeedback(context.Background(), artifact.PhasePlan, "feedback text")

		require.NoError(t, err)
		require.Equal(t, 2, fake.sessionCount())
		assert.Equal(t, []string{
			"notice", "started plan", "ended", "notice",
			"started plan", "activity", "ended", "finished plan",
		}, rec.events)
	})

	t.Run("SendFeedback when the agent approves plan.md and fails", func(t *testing.T) {
		root, dir, specPath := setupPlanTask(t)
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(1))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now())
		approveFailed := writeScript(filepath.Join(dir, "plan.md"), planApproved(2)) + failedEvents
		fake := newFakePi(t, approveFailed)
		rec := &recorder{}
		runner := newRunner(t, root, dir, specPath, rec)
		a := app.New(runner)

		_, _, err := run.ReadState(context.Background(), root, dir, specPath)
		require.NoError(t, err)
		err = a.SendFeedback(context.Background(), artifact.PhasePlan, "feedback text")

		require.Error(t, err)
		require.Equal(t, 1, fake.sessionCount())
		assert.Equal(t, []string{
			"notice", "started plan", "activity", "ended", "failed plan", "notice",
		}, rec.events)
	})

	t.Run("implement runs again after a NO_GO and fails", func(t *testing.T) {
		root, dir, specPath := setupPlanTask(t)
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(1))
		writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete())
		writeArtifact(t, filepath.Join(dir, "verify.md"), verifyNoGo(1, 1, 1, "implement"))
		newFakePi(t, failedEvents)
		rec := &recorder{}
		a := app.New(newRunner(t, root, dir, specPath, rec))

		gate, err := a.Run(context.Background())

		require.Error(t, err)
		assert.Nil(t, gate)
		assert.Equal(t, []string{
			"retry", "notice", "started implement", "activity", "ended", "failed implement",
		}, rec.events)
	})

	t.Run("open session records status failed", func(t *testing.T) {
		root, dir, tip, specPath := setupPRTask(t)
		writePreparedPR(t, dir, tip)
		approvePRFile(t, dir)
		path := filepath.Join(dir, "pr.md")
		open := settledEvents +
			sedPR(path, "s|^status: .*|status: failed|") +
			sedPR(path, `s|^failure:.*|failure: "the push was rejected"|`)
		fake := newFakePi(t, open)
		rec := &recorder{}
		a := app.New(newRunner(t, root, dir, specPath, rec))

		gate, err := a.Run(context.Background())

		require.NoError(t, err)
		require.NotNil(t, gate)
		assert.Equal(t, pipeline.GateOpenFailed, gate.Action.Gate)
		require.Equal(t, 1, fake.sessionCount())
		assert.Equal(t, []string{
			"notice", "started pr", "activity", "ended", "failed pr",
		}, rec.events)
	})
}

func TestAppReadsNoInputAtGate(t *testing.T) {
	root, dir, specPath := setupPlanTask(t)
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(1))
	fake := newFakePi(t)
	rec := &recorder{}
	a := app.New(newRunner(t, root, dir, specPath, rec))

	path := filepath.Join(t.TempDir(), "stdin.txt")
	require.NoError(t, os.WriteFile(path, []byte("1\ntext\n"), 0o644))
	file, err := os.Open(path)
	require.NoError(t, err)
	oldStdin := os.Stdin
	t.Cleanup(func() {
		os.Stdin = oldStdin
		_ = file.Close()
	})
	os.Stdin = file

	gate, err := a.Run(context.Background())

	require.NoError(t, err)
	require.NotNil(t, gate)
	assert.Equal(t, 0, fake.sessionCount())
	offset, err := file.Seek(0, io.SeekCurrent)
	require.NoError(t, err)
	assert.Equal(t, int64(0), offset)
}

func TestAppDoesNotOpenChangedPR(t *testing.T) {
	approve := pipeline.Choice{Kind: pipeline.ChoiceApprove, Phase: artifact.PhasePR}

	t.Run("change before the next run", func(t *testing.T) {
		root, dir, tip, specPath := setupPRTask(t)
		writePreparedPR(t, dir, tip)
		fake := newFakePi(t)
		rec := &recorder{}
		a := app.New(newRunner(t, root, dir, specPath, rec))

		gate, err := a.Run(context.Background())
		require.NoError(t, err)
		require.NotNil(t, gate)
		require.Equal(t, pipeline.GatePRReview, gate.Action.Gate)
		require.NoError(t, a.Apply(context.Background(), gate, approve))

		editPR(t, dir, "The description.", "The new description.")
		gate, err = a.Run(context.Background())

		require.NoError(t, err)
		require.NotNil(t, gate)
		assert.Equal(t, pipeline.GatePRReview, gate.Action.Gate)
		assert.Equal(t, 0, fake.sessionCount())
		assert.NotContains(t, rec.events, "started pr")
	})

	t.Run("change after the loop read the state", func(t *testing.T) {
		root, dir, tip, specPath := setupPRTask(t)
		writePreparedPR(t, dir, tip)
		fake := newFakePi(t)
		rec := &recorder{}
		runner := newRunner(t, root, dir, specPath, rec)
		a := app.New(runner)

		gate, err := a.Run(context.Background())
		require.NoError(t, err)
		require.NotNil(t, gate)
		require.NoError(t, a.Apply(context.Background(), gate, approve))

		task, status, err := run.ReadState(context.Background(), root, dir, specPath)
		require.NoError(t, err)
		editPR(t, dir, "The description.", "The new description.")
		require.NoError(t, runner.OpenPR(context.Background(), task, status.Next))

		assert.Equal(t, 0, fake.sessionCount())
		assert.NotContains(t, rec.events, "started pr")
	})
}

func TestAppApprovesOnlyTheShownState(t *testing.T) {
	approvePlan := pipeline.Choice{Kind: pipeline.ChoiceApprove, Phase: artifact.PhasePlan}
	approvePR := pipeline.Choice{Kind: pipeline.ChoiceApprove, Phase: artifact.PhasePR}

	t.Run("plan changed", func(t *testing.T) {
		root, dir, specPath := setupPlanTask(t)
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(1))
		newFakePi(t)
		rec := &recorder{}
		a := app.New(newRunner(t, root, dir, specPath, rec))

		gate, err := a.Run(context.Background())
		require.NoError(t, err)
		require.NotNil(t, gate)
		require.Equal(t, pipeline.GatePlanReview, gate.Action.Gate)

		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(2))
		require.NoError(t, a.Apply(context.Background(), gate, approvePlan))

		data, err := os.ReadFile(filepath.Join(dir, "plan.md"))
		require.NoError(t, err)
		assert.Contains(t, string(data), "review: pending")
		assert.NotContains(t, string(data), "review: approved")

		gate, err = a.Run(context.Background())
		require.NoError(t, err)
		require.NotNil(t, gate)
		assert.Equal(t, pipeline.GatePlanReview, gate.Action.Gate)
		assert.Contains(t, gate.Action.Reason, "version 2")
	})

	t.Run("pull request changed", func(t *testing.T) {
		root, dir, tip, specPath := setupPRTask(t)
		writePreparedPR(t, dir, tip)
		newFakePi(t)
		rec := &recorder{}
		a := app.New(newRunner(t, root, dir, specPath, rec))

		gate, err := a.Run(context.Background())
		require.NoError(t, err)
		require.NotNil(t, gate)
		require.Equal(t, pipeline.GatePRReview, gate.Action.Gate)

		editPR(t, dir, "The description.", "The new description.")
		require.NoError(t, a.Apply(context.Background(), gate, approvePR))

		data, err := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, err)
		assert.Contains(t, string(data), "review: pending")
		assert.NotContains(t, string(data), "review: approved")

		gate, err = a.Run(context.Background())
		require.NoError(t, err)
		require.NotNil(t, gate)
		assert.Equal(t, pipeline.GatePRReview, gate.Action.Gate)
	})
}
