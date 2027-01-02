package command_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestFeedbackContinuesSessionOfPhase(t *testing.T) {
	phases := []artifact.Phase{
		artifact.PhaseIngest,
		artifact.PhaseResearch,
		artifact.PhasePlan,
		artifact.PhaseImplement,
		artifact.PhaseVerify,
	}

	for _, phase := range phases {
		t.Run(string(phase), func(t *testing.T) {
			root, _, _, _ := setupCommitTask(t, true)
			dir := runTaskDir(root)
			writeSessionLog(t, filepath.Join(dir, "logs", string(phase)+"-20261228T150000Z.jsonl"), "s-"+string(phase), time.Now().Add(time.Hour))
			fake := newFakePi(t, settledEvents)

			stdout, _, err := runPear(t, "", "feedback", runTaskID, string(phase), "--text", "feedback text")

			require.NoError(t, err)
			require.Equal(t, 1, fake.sessionCount())
			args := fake.args(1)
			assert.Contains(t, args, "--session")
			assert.Contains(t, args, "s-"+string(phase))
			require.GreaterOrEqual(t, len(args), 7)
			assert.Contains(t, args[6], "<feedback>\nfeedback text\n</feedback>")
			assert.Contains(t, stdout, "  ┃ done")
		})
	}
}

func TestFeedbackAsksForText(t *testing.T) {
	root, _, _, _ := setupCommitTask(t, true)
	dir := runTaskDir(root)
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
	fake := newFakePi(t, settledEvents)

	stdout, _, err := runPear(t, "feedback text\n", "feedback", runTaskID, "plan")

	require.NoError(t, err)
	require.Equal(t, 1, fake.sessionCount())
	assert.Contains(t, stdout, "Write your feedback for pear-plan.")
	args := fake.args(1)
	assert.Contains(t, args[len(args)-1], "feedback text")
}

func TestFeedbackShowsStatusAndStops(t *testing.T) {
	cases := []struct {
		name     string
		phase    string
		script   func(dir string) string
		wantText []string
	}{
		{
			name:  "plan",
			phase: "plan",
			script: func(dir string) string {
				return settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
			},
			wantText: []string{
				"plan       2        needs review",
				"implement  1        out of date",
				"verify     1        out of date",
				"Next:   needs you: review plan.md, then approve it or give feedback with pear-plan",
			},
		},
		{
			name:  "ingest",
			phase: "ingest",
			script: func(dir string) string {
				return settledEvents + writeScript(filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 2))
			},
			wantText: []string{
				"research   1        out of date",
				"Next:   run pear-research",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, _, _, _ := setupCommitTask(t, true)
			dir := runTaskDir(root)
			writeSessionLog(t, filepath.Join(dir, "logs", tc.phase+"-20261228T150000Z.jsonl"), "s-"+tc.phase, time.Now().Add(time.Hour))
			fake := newFakePi(t, tc.script(dir))

			stdout, _, err := runPear(t, "", "feedback", runTaskID, tc.phase, "--text", "feedback text")

			require.NoError(t, err)
			require.Equal(t, 1, fake.sessionCount())
			for _, text := range tc.wantText {
				assert.Contains(t, stdout, text)
			}
		})
	}
}

func TestFeedbackToPlanContinuesOnSameBranch(t *testing.T) {
	root := setupRunRepo(t)
	base := commitRunFile(t, root, "base.txt", "one")
	runGit(t, root, "checkout", "-b", "feat/task-one")
	runGit(t, root, "checkout", "main")
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementCompleteBase(runTaskID, 1, 1, base[:7]))
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))

	feedback := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
	implement := settledEvents +
		writeScript(filepath.Join(dir, "implement.md"), implementCompleteBase(runTaskID, 1, 2, base[:7]))
	verify := settledEvents + writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 2, 1))
	fake := newFakePi(t, feedback, implement, verify)

	_, _, err := runPear(t, "", "feedback", runTaskID, "plan", "--text", "feedback text")
	require.NoError(t, err)
	require.Equal(t, 1, fake.sessionCount())

	_, _, err = runPear(t, "1\nq\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 3, fake.sessionCount())
	first := fake.args(1)
	require.GreaterOrEqual(t, len(first), 7)
	assert.Equal(t, []string{"--mode", "json", "--model", "anthropic/claude-opus-5-6", "--session", "s-plan"}, first[:6])
	assert.Contains(t, first[6], "feedback text")
	assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash"}, fake.args(2)[:4])
	assert.Equal(t, "/skill:pear-implement Task ID: task-one\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n",
		fake.args(2)[4])
	assert.Equal(t, []string{"--mode", "json", "--model", "anthropic/claude-opus-5-6"}, fake.args(3)[:4])
	assert.Equal(t, "main", runGit(t, root, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.Equal(t, base, runGit(t, root, "rev-parse", "refs/heads/feat/task-one"))
	data, readErr := os.ReadFile(filepath.Join(dir, "implement.md"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "branch: feat/task-one")
}

func TestFeedbackSetsApprovedPlanToPending(t *testing.T) {
	root, _, _, _ := setupCommitTask(t, true)
	dir := runTaskDir(root)
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
	approve := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planApproved(runTaskID, 2, 1))
	fake := newFakePi(t, approve)

	stdout, _, err := runPear(t, "", "feedback", runTaskID, "plan", "--text", "feedback text")

	require.NoError(t, err)
	require.Equal(t, 1, fake.sessionCount())
	data, readErr := os.ReadFile(filepath.Join(dir, "plan.md"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "review: pending")
	assert.NotContains(t, string(data), "review: approved")
	assert.Contains(t, stdout, "The agent approved plan.md.")
	assert.Contains(t, stdout, "needs review")
}

func TestFeedbackToVerifyKeepsDecision(t *testing.T) {
	root, _, _, user := setupCommitTask(t, true)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "verify.md"), verifyNoGo(runTaskID, 1, 1, 1, "implement"))
	writeSessionLog(t, filepath.Join(dir, "logs", "verify-20261228T150000Z.jsonl"), "s-verify", time.Now().Add(time.Hour))
	verify := verifyGoWithCommit(runTaskID, 2, user[:7]) +
		"\n## Findings\n\n| ID | Severity | Finding | Evidence | Returns to |\n" +
		"|----|----------|---------|----------|------------|\n" +
		"| V-1 | note (was blocker) | Accepted by the user. | task log | implement |\n"
	fake := newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "verify.md"), verify))

	stdout, _, err := runPear(t, "", "feedback", runTaskID, "verify", "--text", "I accept V-1")

	require.NoError(t, err)
	require.Equal(t, 1, fake.sessionCount())
	args := fake.args(1)
	require.GreaterOrEqual(t, len(args), 7)
	promptText := args[6]
	assert.Contains(t, promptText, "I accept V-1")
	assert.Contains(t, promptText, "This feedback is about the findings in verify.md. Record each decision of the user in verify.md. Do not check new code. Keep based_on_plan_version, based_on_implement_version and verified_commit.")
	assert.NotContains(t, promptText, "The blockers in the Findings section")
	data, readErr := os.ReadFile(filepath.Join(dir, "verify.md"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "Accepted by the user.")
	assert.Contains(t, stdout, "verify     2        done")
}

func TestFeedbackRejectsInvalidTarget(t *testing.T) {
	t.Run("review phase", func(t *testing.T) {
		setupCommitTask(t, true)
		fake := newFakePi(t)

		_, stderr, err := runPear(t, "", "feedback", runTaskID, "review", "--text", "feedback text")

		require.Error(t, err)
		assert.Contains(t, stderr, `unknown feedback phase "review"`)
		assert.Equal(t, 0, fake.sessionCount())
	})

	t.Run("pr phase", func(t *testing.T) {
		setupCommitTask(t, true)
		fake := newFakePi(t)

		_, stderr, err := runPear(t, "", "feedback", runTaskID, "pr", "--text", "feedback text")

		require.Error(t, err)
		assert.Contains(t, stderr, `unknown feedback phase "pr"`)
		assert.Equal(t, 0, fake.sessionCount())
	})

	t.Run("missing artifact", func(t *testing.T) {
		root := setupRunRepo(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		fake := newFakePi(t)

		_, stderr, err := runPear(t, "", "feedback", runTaskID, "plan", "--text", "feedback text")

		require.Error(t, err)
		assert.Contains(t, stderr, "plan.md does not exist")
		assert.Equal(t, 0, fake.sessionCount())
	})

	t.Run("unknown task", func(t *testing.T) {
		root := setupRunRepo(t)
		fake := newFakePi(t)

		_, _, err := runPear(t, "", "feedback", "task-two", "plan", "--text", "feedback text")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "task-two")
		_, statErr := os.Stat(filepath.Join(root, ".agents", "work", "task-two"))
		assert.ErrorIs(t, statErr, fs.ErrNotExist)
		assert.Equal(t, 0, fake.sessionCount())
	})

	t.Run("task ID that leaves the work folder", func(t *testing.T) {
		setupRunRepo(t)
		fake := newFakePi(t)

		_, _, err := runPear(t, "", "feedback", "../other", "plan", "--text", "feedback text")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid task ID")
		assert.Equal(t, 0, fake.sessionCount())
	})
}

func TestFeedbackDoesNotSendEmptyText(t *testing.T) {
	cases := []struct {
		name        string
		input       string
		args        []string
		wantMessage bool
	}{
		{
			name:        "empty text flag",
			args:        []string{"feedback", runTaskID, "plan", "--text", ""},
			wantMessage: true,
		},
		{
			name:        "white space text flag",
			args:        []string{"feedback", runTaskID, "plan", "--text", " "},
			wantMessage: true,
		},
		{
			name:        "empty line",
			input:       "\n",
			args:        []string{"feedback", runTaskID, "plan"},
			wantMessage: true,
		},
		{
			name: "empty input",
			args: []string{"feedback", runTaskID, "plan"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupCommitTask(t, true)
			fake := newFakePi(t)

			stdout, _, err := runPear(t, tc.input, tc.args...)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "stopped: no feedback was sent")
			assert.Equal(t, 0, fake.sessionCount())
			if tc.wantMessage {
				assert.Contains(t, stdout, "The feedback is empty. Nothing was sent.")
			}
		})
	}
}

func TestFeedbackReportsFailedSession(t *testing.T) {
	root, _, _, _ := setupCommitTask(t, true)
	dir := runTaskDir(root)
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
	fake := newFakePi(t, failedEvents)

	stdout, stderr, err := runPear(t, "", "feedback", runTaskID, "plan", "--text", "feedback text")

	require.Error(t, err)
	assert.Equal(t, 1, fake.sessionCount())
	assert.Contains(t, stderr, "✗ plan  failed")
	assert.Contains(t, stderr, "model failed")
	assert.NotContains(t, stdout, "Next:")
}

func TestFeedbackMissingSkillRecordsFailure(t *testing.T) {
	root, _, _, _ := setupCommitTask(t, true)
	dir := runTaskDir(root)
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
	fake := newFakePi(t)
	fake.setSkills("pear-ingest", "pear-research", "pear-plan", "pear-implement", "pear-pr")

	stdout, stderr, err := runPear(t, "", "feedback", runTaskID, "plan", "--text", "feedback text")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pear-verify")
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "pi does not list the skill pear-verify")
	state, ok, readErr := runstate.Read(dir)
	require.NoError(t, readErr)
	require.True(t, ok)
	assert.Empty(t, state.Phase)
	assert.Equal(t, runstate.ResultFailed, state.Result)
	assert.Equal(t, "pi does not list the skill pear-verify", state.Reason)
}

func TestFeedbackChecksPlainErrorsBeforeLock(t *testing.T) {
	root := setupRunRepo(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	newFakePi(t)

	_, _, err := runPear(t, "", "feedback", runTaskID, "plan", "--text", "text")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "plan.md does not exist")
	_, statErr := os.Stat(filepath.Join(dir, "run.lock"))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestFeedbackPrepareRestoresOldRecord(t *testing.T) {
	root, _, _, _ := setupCommitTask(t, true)
	dir := runTaskDir(root)
	old := runstate.State{
		Phase: "plan", PID: 99, StartedAt: time.Now().Add(-2 * time.Hour).UTC(),
		EndedAt: time.Now().Add(-time.Hour).UTC(), Result: runstate.ResultEnded,
	}
	require.NoError(t, runstate.Write(dir, old))
	newFakePi(t)

	_, _, err := runPear(t, "", "feedback", runTaskID, "plan")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no feedback was sent")
	state, ok, readErr := runstate.Read(dir)
	require.NoError(t, readErr)
	require.True(t, ok)
	assert.Equal(t, old, state)
}
