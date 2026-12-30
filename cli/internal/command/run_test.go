package command_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/command"
)

const (
	runTaskID   = "task-one"
	specContent = "the spec\n"

	// settledEvents is the output of a session that ended with a stop.
	settledEvents = `cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
EVENTS
`

	// failedEvents is the output of a session that ended with an error stop.
	failedEvents = `cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"partial"}],"stopReason":"error","errorMessage":"model failed"}}
{"type":"agent_settled","aborted":false}
EVENTS
`
)

func TestRunTakesNewTaskToPlanReview(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)

	ingest := settledEvents +
		copyScript(specPath, filepath.Join(dir, "spec.md")) +
		writeScript(filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	research := settledEvents +
		writeScript(filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	plan := settledEvents +
		writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	fake := newFakePi(t, ingest, research, plan)

	stdout, stderr, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 3, fake.sessionCount())

	assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash"}, fake.args(1)[:4])
	assert.Equal(t, "/skill:pear-ingest Task ID: task-one\n"+
		"Task spec: "+specPath+"\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n",
		fake.args(1)[4])

	assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash"}, fake.args(2)[:4])
	assert.Equal(t, "/skill:pear-research Task ID: task-one\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n",
		fake.args(2)[4])

	assert.Equal(t, []string{"--mode", "json", "--model", "anthropic/claude-opus-5-6"}, fake.args(3)[:4])
	assert.Equal(t, "/skill:pear-plan Task ID: task-one\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n"+
		"The user approves the plan in pear, not in this session.\n",
		fake.args(3)[4])

	assert.Contains(t, stdout, "review plan.md, then approve it or give feedback with pear-plan")
	assert.Contains(t, stdout, "plan.md version 1 waits for approval, with 0 decisions for review")
	assert.Contains(t, stdout, filepath.Join(dir, "plan.md"))
	assert.Contains(t, stdout, "The plan summary.")
	assert.Contains(t, stdout, "The plan approach.")
	assert.Contains(t, stdout, "1) approve")
	assert.Contains(t, stdout, "q) quit")
	assert.Contains(t, stderr, "● ingest  running  deepseek/deepseek-flash")
	assert.Contains(t, stderr, "✓ plan  done")
}

func TestRunContinuesAfterApprovalWithoutModel(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))

	implement := settledEvents +
		writeScript(filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
	verify := settledEvents +
		writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1))
	fake := newFakePi(t, implement, verify)

	stdout, _, err := runPear(t, "1\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 2, fake.sessionCount())
	assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash"}, fake.args(1)[:4])
	assert.Equal(t, "/skill:pear-implement Task ID: task-one\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n",
		fake.args(1)[4])

	data, readErr := os.ReadFile(filepath.Join(dir, "plan.md"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "\nreview: approved\n")
	assert.NotContains(t, string(data), "review: pending")
	assert.Contains(t, stdout, "review the change, then run pear-pr")
}

func TestRunStopsWhenPhaseGivesNoResult(t *testing.T) {
	t.Run("failed response", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		failed := `cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":"provider failed"}}
{"type":"agent_settled","aborted":false}
EVENTS
`
		fake := newFakePi(t, failed)

		_, stderr, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "provider failed")
		assert.Contains(t, stderr, "✗ ingest  failed")
		assert.Contains(t, stderr, "provider failed")
		assert.Contains(t, stderr, filepath.Join(dir, "logs"))
		assert.Equal(t, 1, fake.sessionCount())
	})

	t.Run("same artifact", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDraft(runTaskID))
		fake := newFakePi(t, settledEvents)

		stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "did not change")
		assert.NotContains(t, err.Error(), "done")
		assert.Contains(t, stdout, "┃ done")
		assert.Equal(t, 1, fake.sessionCount())
	})

	t.Run("artifact still draft", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		ingest := settledEvents +
			copyScript(specPath, filepath.Join(dir, "spec.md")) +
			writeScript(filepath.Join(dir, "ingest.md"), ingestDraft(runTaskID))
		fake := newFakePi(t, ingest)

		_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "pear-ingest")
		assert.Equal(t, 1, fake.sessionCount())
	})

	t.Run("missing skill", func(t *testing.T) {
		setupRunRepo(t)
		specPath := writeSpec(t)
		fake := newFakePi(t)
		fake.setSkills("pear-ingest", "pear-research", "pear-plan", "pear-implement", "pear-pr")

		_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "pear-verify")
		assert.Equal(t, 0, fake.sessionCount())
	})
}

func TestRunRetriesNoGoOnce(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "verify.md"), verifyNoGo(runTaskID, 1, 1, 2, "implement"))

	retry := settledEvents +
		writeScript(filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 2, 1))
	verify := settledEvents +
		writeScript(filepath.Join(dir, "verify.md"), verifyNoGo(runTaskID, 2, 2, 3, "implement"))
	fake := newFakePi(t, retry, verify)

	stdout, stderr, err := runPear(t, "", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 2, fake.sessionCount())
	assert.Contains(t, stderr, "retry after NO_GO")
	assert.Equal(t, "/skill:pear-implement Task ID: task-one\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n"+
		"The blockers in the Findings section of .agents/work/task-one/verify.md are feedback.\n",
		fake.args(1)[4])
	assert.Contains(t, fake.args(2)[4], "/skill:pear-verify Task ID: task-one\n")
	assert.Equal(t, 2, strings.Count(stdout, "fix the retry"))
}

func TestRunContinuesInterruptedTask(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementInProgress(runTaskID))

	implement := settledEvents +
		writeScript(filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
	verify := settledEvents +
		writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1))
	fake := newFakePi(t, implement, verify)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 2, fake.sessionCount())
	assert.Equal(t, "/skill:pear-implement Task ID: task-one\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n",
		fake.args(1)[4])
}

func TestRunRerunsChangedSpec(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), "the old spec\n")
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))

	ingest := settledEvents +
		copyScript(specPath, filepath.Join(dir, "spec.md")) +
		writeScript(filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 2))
	research := settledEvents +
		writeScript(filepath.Join(dir, "research.md"), researchDone(runTaskID, 2))
	plan := settledEvents +
		writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 2))
	fake := newFakePi(t, ingest, research, plan)

	stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 3, fake.sessionCount())
	assert.Equal(t, "/skill:pear-ingest Task ID: task-one\n"+
		"Task spec: "+specPath+"\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n",
		fake.args(1)[4])
	assert.NotContains(t, fake.args(2)[4], "Task spec:")
	assert.NotContains(t, fake.args(3)[4], "Task spec:")
	assert.Contains(t, stdout, "review plan.md, then approve it or give feedback with pear-plan")
}

func TestRunStartsAtIngestAfterContentChange(t *testing.T) {
	const head = "---\nstatus: open\ndescription: task\n---\n# Task\n\n1. Given a, when b, then c.\n"
	cases := []struct {
		name string
		spec string
		link string
	}{
		{
			name: "acceptance criterion changed",
			spec: head,
			link: "---\nstatus: open\ndescription: task\n---\n# Task\n\n1. Given a, when b, then d.\n",
		},
		{
			name: "description changed",
			spec: head,
			link: "---\nstatus: open\ndescription: other\n---\n# Task\n\n1. Given a, when b, then c.\n",
		},
		{
			name: "text without frontmatter changed",
			spec: "# Task\n\n1. Given a, when b, then c.\n",
			link: "# Task\n\n1. Given a, when b, then d.\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := setupRunRepo(t)
			dir := runTaskDir(root)
			specPath := filepath.Join(t.TempDir(), "task-spec.md")
			writeArtifact(t, specPath, tc.link)
			writeArtifact(t, filepath.Join(dir, "spec.md"), tc.spec)
			writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
			writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
			writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
			writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
			ingest := settledEvents +
				copyScript(specPath, filepath.Join(dir, "spec.md")) +
				writeScript(filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 2))
			research := settledEvents +
				writeScript(filepath.Join(dir, "research.md"), researchDone(runTaskID, 2))
			plan := settledEvents +
				writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 2))
			fake := newFakePi(t, ingest, research, plan)

			stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "stopped: the task waits for you")
			require.Equal(t, 3, fake.sessionCount())
			assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash"}, fake.args(1)[:4])
			assert.True(t, strings.HasPrefix(fake.args(1)[4], "/skill:pear-ingest Task ID: task-one\n"), "prompt:\n%s", fake.args(1)[4])
			assert.Contains(t, stdout, "review plan.md, then approve it or give feedback with pear-plan")
		})
	}
}

func TestRunTellsThatSpecChanged(t *testing.T) {
	const oldSpec = "---\nstatus: open\ndescription: task\n---\n# Task\n\nThe old text.\n"
	const newSpec = "---\nstatus: open\ndescription: task\n---\n# Task\n\nThe new text.\n"
	const message = "  The task spec changed. Ingest is out of date.\n" +
		"  Phases with results: ingest, research, plan, implement\n"

	t.Run("before ingest", func(t *testing.T) {
		root := setupRunRepo(t)
		dir := runTaskDir(root)
		specPath := filepath.Join(t.TempDir(), "task-spec.md")
		writeArtifact(t, specPath, newSpec)
		writeArtifact(t, filepath.Join(dir, "spec.md"), oldSpec)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
		writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
		ingest := settledEvents +
			copyScript(specPath, filepath.Join(dir, "spec.md")) +
			writeScript(filepath.Join(dir, "ingest.md"), ingestBlocked(runTaskID))
		newFakePi(t, ingest)

		out, err := runPearCombined(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Contains(t, out, message)
		require.Contains(t, out, "● ingest  running")
		assert.Less(t, strings.Index(out, message), strings.Index(out, "● ingest  running"))
	})

	t.Run("from ingest", func(t *testing.T) {
		root := setupRunRepo(t)
		dir := runTaskDir(root)
		specPath := filepath.Join(t.TempDir(), "task-spec.md")
		writeArtifact(t, specPath, newSpec)
		writeArtifact(t, filepath.Join(dir, "spec.md"), oldSpec)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
		writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
		feedback := settledEvents +
			copyScript(specPath, filepath.Join(dir, "spec.md")) +
			writeScript(filepath.Join(dir, "ingest.md"), ingestBlocked(runTaskID))
		newFakePi(t, feedback)

		out, err := runPearCombined(t, "feedback text\nq\n", "run", runTaskID, specPath, "--from", "ingest")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Contains(t, out, message)
		require.Contains(t, out, "● ingest  running")
		assert.Less(t, strings.Index(out, message), strings.Index(out, "● ingest  running"))
	})

	t.Run("first run", func(t *testing.T) {
		root := setupRunRepo(t)
		dir := runTaskDir(root)
		specPath := filepath.Join(t.TempDir(), "task-spec.md")
		writeArtifact(t, specPath, newSpec)
		ingest := settledEvents +
			copyScript(specPath, filepath.Join(dir, "spec.md")) +
			writeScript(filepath.Join(dir, "ingest.md"), ingestBlocked(runTaskID))
		newFakePi(t, ingest)

		out, err := runPearCombined(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.NotContains(t, out, "The task spec changed")
	})
}

// runPearCombined runs pear with stdout and stderr on one buffer.
func runPearCombined(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer
	root := command.NewRoot()
	root.SetArgs(append([]string{}, args...))
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(input))
	err := root.Execute()
	return out.String(), err
}

func TestRunIgnoresSpecMetadata(t *testing.T) {
	root := setupRunRepo(t)
	dir := runTaskDir(root)
	specPath := filepath.Join(t.TempDir(), "task-spec.md")
	spec := "---\nstatus: open\ndateModified: 2026-12-29\n---\n# Task\n\nThe body.\n"
	link := "---\nstatus: in-progress\ndateModified: 2026-12-30\ncompletedDate: 2026-12-31\n---\n# Task\n\nThe body.\n"
	writeArtifact(t, specPath, link)
	writeArtifact(t, filepath.Join(dir, "spec.md"), spec)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
	files := []string{"spec.md", "ingest.md", "research.md", "plan.md", "implement.md"}
	before := map[string][]byte{}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		before[name] = data
	}
	verify := settledEvents + writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1))
	fake := newFakePi(t, verify)

	stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 1, fake.sessionCount())
	assert.Equal(t, []string{"--mode", "json", "--model", "anthropic/claude-opus-5-6"}, fake.args(1)[:4])
	assert.True(t, strings.HasPrefix(fake.args(1)[4], "/skill:pear-verify Task ID: task-one\n"), "prompt:\n%s", fake.args(1)[4])
	assert.NotContains(t, stdout, "The task spec changed")
	for _, name := range files {
		data, readErr := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, readErr)
		assert.Equal(t, before[name], data, name)
	}
}

func TestRunBlocksAtEveryGate(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
	}{
		{
			name:  "questions gate",
			files: map[string]string{"ingest.md": ingestBlocked(runTaskID)},
		},
		{
			name: "plan review gate",
			files: map[string]string{
				"ingest.md":   ingestDone(runTaskID, 1),
				"research.md": researchDone(runTaskID, 1),
				"plan.md":     planPending(runTaskID, 1, 1),
			},
		},
		{
			name: "failed gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1, 1),
				"implement.md": implementFailed(runTaskID),
			},
		},
		{
			name: "no go gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1, 1),
				"implement.md": implementComplete(runTaskID, 1, 1),
				"verify.md":    verifyNoGo(runTaskID, 1, 1, 2, "plan"),
			},
		},
		{
			name: "repeated no go gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1, 1),
				"implement.md": implementComplete(runTaskID, 1, 1),
				"verify.md":    verifyNoGo(runTaskID, 1, 2, 3, "implement"),
			},
		},
		{
			name: "branch missing gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1, 1),
				"implement.md": implementComplete(runTaskID, 1, 1),
				"verify.md":    verifyGo(runTaskID, 1),
			},
		},
		{
			name: "final review gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1, 1),
				"implement.md": implementComplete(runTaskID, 1, 1),
				"verify.md":    verifySkipped(runTaskID, 1, 1, 1),
			},
		},
		{
			name: "pr failed gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1, 1),
				"implement.md": implementComplete(runTaskID, 1, 1),
				"verify.md":    verifySkipped(runTaskID, 1, 1, 1),
				"pr.md":        prFailed(runTaskID),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := setupRunRepo(t)
			specPath := writeSpec(t)
			dir := runTaskDir(root)
			writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
			for name, content := range tc.files {
				writeArtifact(t, filepath.Join(dir, name), content)
			}
			fake := newFakePi(t)

			stdout, _, err := runPear(t, "", "run", runTaskID, specPath)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "stopped: the task waits for you")
			assert.Equal(t, 0, fake.sessionCount())
			assert.Contains(t, stdout, "Reason:")
		})
	}
}

func TestRunShowsPhaseAsPlainLines(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	ingest := settledEvents +
		copyScript(specPath, filepath.Join(dir, "spec.md")) +
		writeScript(filepath.Join(dir, "ingest.md"), ingestBlocked(runTaskID))
	fake := newFakePi(t, ingest)

	stdout, stderr, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	require.Equal(t, 1, fake.sessionCount())
	assert.Contains(t, stderr, "● ingest  running  deepseek/deepseek-flash")
	assert.Regexp(t, regexp.MustCompile(`✓ ingest  done  \d{2}:\d{2}`), stderr)
	assert.Contains(t, stdout, "  ┃ done")
	assert.NotContains(t, stdout+stderr, "\x1b")
	assert.NotContains(t, stdout+stderr, "\r")
}

func TestRunMarksAgentTextAtGate(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	fake := newFakePi(t)

	stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Equal(t, 0, fake.sessionCount())
	assert.Contains(t, stdout, "▶ review plan.md, then approve it or give feedback with pear-plan")
	assert.Contains(t, stdout, "  Reason: plan.md version 1 waits for approval, with 0 decisions for review")
	assert.Contains(t, stdout, "  Artifact: "+filepath.Join(dir, "plan.md"))
	assert.Contains(t, stdout, "  Summary")
	assert.Contains(t, stdout, "  ┃ The plan summary.")
	assert.Contains(t, stdout, "  Approach")
	assert.Contains(t, stdout, "  ┃ The plan approach.")
	assert.Contains(t, stdout, "  1) approve")
	assert.NotContains(t, stdout, "\x1b")
}

func TestRunOpensArtifactAtGate(t *testing.T) {
	setupReviewGate := func(t *testing.T) string {
		t.Helper()

		root := setupRunRepo(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		return dir
	}

	t.Run("opens the artifact and shows the gate again", func(t *testing.T) {
		dir := setupReviewGate(t)
		specPath := writeSpec(t)
		fake := newFakePi(t)
		bin, logPath := writeCommandEditor(t, "nvim", 0)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "")

		stdout, _, err := runPear(t, "o\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 0, fake.sessionCount())
		log := readEditorLog(t, logPath)
		assert.Equal(t, "nvim", log[0])
		assert.Equal(t, filepath.Join(dir, "plan.md"), log[len(log)-1])
		assert.Equal(t, 2, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
	})

	t.Run("editor failure keeps the gate", func(t *testing.T) {
		setupReviewGate(t)
		specPath := writeSpec(t)
		fake := newFakePi(t)
		bin, _ := writeCommandEditor(t, "nvim", 1)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "")

		stdout, stderr, err := runPear(t, "o\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 0, fake.sessionCount())
		assert.Contains(t, stderr, "editor: exit status 1")
		assert.Equal(t, 2, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
	})
}

// runPear runs pear with args, input on stdin, and returns what it wrote.
func runPear(t *testing.T, input string, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	var out, errOut bytes.Buffer
	root := command.NewRoot()
	root.SetArgs(append([]string{}, args...))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetIn(strings.NewReader(input))
	err = root.Execute()
	return out.String(), errOut.String(), err
}

// setupRunRepo creates a git repository in a temp folder and changes into it.
func setupRunRepo(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	runGit(t, root, "init", "-b", "main")
	t.Chdir(root)
	return root
}

func runTaskDir(root string) string {
	return filepath.Join(root, ".agents", "work", runTaskID)
}

// writeSpec writes the task spec and returns its path.
func writeSpec(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "task-spec.txt")
	require.NoError(t, os.WriteFile(path, []byte(specContent), 0o644))
	return path
}

// writeArtifact writes content to path and creates its folder.
func writeArtifact(t *testing.T, path, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// writeSessionLog writes a phase log with a session header and sets its modification time.
func writeSessionLog(t *testing.T, path, id string, mtime time.Time) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	content := fmt.Sprintf("{\"type\":\"session\",\"version\":3,\"id\":%q,\"cwd\":\"/tmp\"}\n", id)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	require.NoError(t, os.Chtimes(path, mtime, mtime))
}

// writeScript gives shell commands that write content to path.
func writeScript(path, content string) string {
	return fmt.Sprintf("mkdir -p %q\ncat > %q <<'EOF'\n%sEOF\n", filepath.Dir(path), path, content)
}

// copyScript gives shell commands that copy src to dst.
func copyScript(src, dst string) string {
	return fmt.Sprintf("mkdir -p %q\ncp %q %q\n", filepath.Dir(dst), src, dst)
}

// newFakePi writes a fake pi executable in PATH. It answers get_commands and
// runs one script for each session.
func newFakePi(t *testing.T, scripts ...string) *fakePi {
	t.Helper()

	dir := t.TempDir()
	f := &fakePi{t: t, dir: dir}
	f.setSkills("pear-ingest", "pear-research", "pear-plan", "pear-implement", "pear-verify", "pear-pr")
	for i, body := range scripts {
		path := filepath.Join(dir, fmt.Sprintf("script%d.sh", i+1))
		require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	}
	wrapper := fmt.Sprintf(`#!/bin/sh
dir=%q
if [ "$1" = "--mode" ] && [ "$2" = "rpc" ]; then
  cat >/dev/null
  cat "$dir/skills.json"
  exit 0
fi
n=$(cat "$dir/count" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "$dir/count"
printf '%%s\036' "$@" > "$dir/args$n"
script="$dir/script$n.sh"
if [ ! -f "$script" ]; then
  echo "fake pi: unexpected session $n" >&2
  exit 1
fi
exec /bin/sh "$script" "$@"
`, dir)
	bin := filepath.Join(dir, "bin")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "pi"), []byte(wrapper), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return f
}

// fakePi is a fake pi executable in PATH.
type fakePi struct {
	t   *testing.T
	dir string
}

func (f *fakePi) setSkills(skills ...string) {
	f.t.Helper()

	commands := make([]string, 0, len(skills))
	for _, s := range skills {
		commands = append(commands, fmt.Sprintf(`{"name":"skill:%s","source":"skill"}`, s))
	}
	content := fmt.Sprintf(`{"id":"1","type":"response","command":"get_commands","success":true,"data":{"commands":[%s]}}`,
		strings.Join(commands, ",")) + "\n"
	require.NoError(f.t, os.WriteFile(filepath.Join(f.dir, "skills.json"), []byte(content), 0o644))
}

func (f *fakePi) sessionCount() int {
	data, err := os.ReadFile(filepath.Join(f.dir, "count"))
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(data)))
	require.NoError(f.t, err)
	return n
}

func (f *fakePi) args(session int) []string {
	data, err := os.ReadFile(filepath.Join(f.dir, fmt.Sprintf("args%d", session)))
	require.NoError(f.t, err)
	parts := strings.Split(string(data), "\x1e")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

func ingestDone(taskID string, version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: %d\nstatus: complete\ngate: pass\nblocking_questions: 0\n---\n", taskID, version)
}

// withSource adds a source line after the phase line of ingest contents.
func withSource(ingest, source string) string {
	return strings.Replace(ingest, "phase: ingest\n", "phase: ingest\nsource: "+source+"\n", 1)
}

func ingestDraft(taskID string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: 1\nstatus: draft\n---\n", taskID)
}

func ingestBlocked(taskID string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: 1\nstatus: complete\ngate: block\nblocking_questions: 2\n---\n", taskID)
}

func researchDone(taskID string, version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: research\nversion: %d\nbased_on_ingest_version: %d\nstatus: complete\ngate: pass\nblocking_questions: 0\ncontradicted_assumptions: 0\n---\n",
		taskID, version, version)
}

func planPending(taskID string, version, basedOn int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: %d\nbased_on_ingest_version: %d\nbased_on_research_version: %d\nstatus: complete\nreview: pending\ndecisions_for_review: 0\n---\n\n## Summary\n\nThe plan summary.\n\n## Approach\n\nThe plan approach.\n",
		taskID, version, basedOn, basedOn)
}

func planApproved(taskID string, version, basedOn int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: %d\nbased_on_ingest_version: %d\nbased_on_research_version: %d\nstatus: complete\nreview: approved\ndecisions_for_review: 0\n---\n\n## Summary\n\nThe plan summary.\n\n## Approach\n\nThe plan approach.\n",
		taskID, version, basedOn, basedOn)
}

func implementComplete(taskID string, version, basedOnPlan int) string {
	return implementCompleteBase(taskID, version, basedOnPlan, "a1b2c3d")
}

func implementCompleteBase(taskID string, version, basedOnPlan int, base string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: %d\nbased_on_plan_version: %d\nstatus: complete\ngate: pass\nbranch: feat/task-one\nbase_commit: %s\ncommits: []\nsteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\n",
		taskID, version, basedOnPlan, base)
}

func implementInProgress(taskID string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: in_progress\ngate: not_run\nbranch: feat/task-one\nbase_commit: a1b2c3d\ncommits: []\nsteps_total: 1\nsteps_done: 0\ndeviations: 0\n---\n",
		taskID)
}

func implementFailed(taskID string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: failed\ngate: not_run\nbranch: feat/task-one\nbase_commit: a1b2c3d\ncommits: []\nsteps_total: 1\nsteps_done: 0\ndeviations: 0\n---\n",
		taskID)
}

func verifyGo(taskID string, version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: %d\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: GO\nverified_commit: f7a8b9c\n---\n",
		taskID, version)
}

func verifySkipped(taskID string, version, basedOnPlan, basedOnImplement int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: %d\nbased_on_plan_version: %d\nbased_on_implement_version: %d\nstatus: complete\nverdict: SKIPPED\nskipped_by: user\n---\n",
		taskID, version, basedOnPlan, basedOnImplement)
}

func verifyNoGo(taskID string, version, noGoCount, blockers int, returnsTo string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: %d\nbased_on_plan_version: 1\nbased_on_implement_version: %d\nstatus: complete\nverdict: NO_GO\nreturns_to: %s\nblockers: %d\nno_go_count: %d\n---\n\n## Findings\n\n| ID | Severity | Finding | Evidence | Returns to |\n|----|----------|---------|----------|------------|\n| V-1 | blocker | fix the retry | test log | %s |\n",
		taskID, version, version, returnsTo, blockers, noGoCount, returnsTo)
}

func prFailed(taskID string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: failed\n---\n", taskID)
}

func TestRunFinalReviewWithUserCommits(t *testing.T) {
	t.Run("final review shows the commits", func(t *testing.T) {
		_, base, agent, user := setupCommitTask(t, true)
		specPath := writeSpec(t)
		fake := newFakePi(t)

		stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 0, fake.sessionCount())
		assert.Contains(t, stdout, "Branch: feat/task-one")
		assert.Contains(t, stdout, "git diff "+base[:7]+"..feat/task-one")
		assert.Contains(t, stdout, agent[:7]+"  agent, verified: two")
		assert.Contains(t, stdout, user[:7]+"  you, not verified: three")
	})

	t.Run("pull request prompt without hashes", func(t *testing.T) {
		root, _, agent, user := setupCommitTask(t, true)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		pr := settledEvents + writeScript(filepath.Join(dir, "pr.md"),
			prPreparedContent(runTaskID, "feat/task-one", user))
		fake := newFakePi(t, pr)

		_, _, err := runPear(t, "1\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Equal(t, 1, fake.sessionCount())
		args := fake.args(1)
		assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash"}, args[:4])
		assert.Equal(t, "/skill:pear-pr Task ID: task-one\n"+
			"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n"+
			"The user approves the pull request in pear, not in this session. Write it in pr.md with status prepared. Do not push and do not open a pull request.\n"+
			"The user reviewed the change and wants the pull request.\n"+
			"The user wants no new verification.\n", args[4])
		assert.NotContains(t, args[4], agent[:7])
		assert.NotContains(t, args[4], user[:7])
	})

	t.Run("verify again prompt without hashes", func(t *testing.T) {
		root, _, agent, user := setupCommitTask(t, true)
		specPath := writeSpec(t)
		verify := settledEvents +
			writeScript(filepath.Join(runTaskDir(root), "verify.md"), verifyGoWithCommit(runTaskID, 2, user[:7]))
		fake := newFakePi(t, verify)

		_, stderr, err := runPear(t, "2\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Contains(t, stderr, "verify again")
		require.Equal(t, 1, fake.sessionCount())
		args := fake.args(1)
		assert.Equal(t, []string{"--mode", "json", "--model", "anthropic/claude-opus-5-6"}, args[:4])
		assert.Equal(t, "/skill:pear-verify Task ID: task-one\n"+
			"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n"+
			"The user reviewed the branch. The commits that are not in the field commits of implement.md are from the user.\n",
			args[4])
		assert.NotContains(t, args[4], agent[:7])
		assert.NotContains(t, args[4], user[:7])
	})

	t.Run("unknown author without commits", func(t *testing.T) {
		_, _, agent, user := setupCommitTask(t, false)
		specPath := writeSpec(t)
		newFakePi(t)

		stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, stdout, agent[:7]+"  unknown, ")
		assert.Contains(t, stdout, user[:7]+"  unknown, ")
	})
}

func TestRunFeedbackShowsGateAgain(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))

	first := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
	second := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 3, 1))
	fake := newFakePi(t, first, second)

	stdout, _, err := runPear(t, "2\nfirst feedback\n2\nsecond feedback\nq\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 2, fake.sessionCount())
	for _, session := range []int{1, 2} {
		args := fake.args(session)
		require.GreaterOrEqual(t, len(args), 7)
		assert.Equal(t, []string{"--mode", "json", "--model", "anthropic/claude-opus-5-6", "--session", "s-plan"}, args[:6])
	}
	want := "The user gives feedback on your work in this session. Phase: pear-plan. Task ID: task-one\n" +
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
		"The user approves the plan in pear, not in this session.\n" +
		"Apply the feedback as a re-run of pear-plan. If it only asks a question, answer in your final message and change no file.\n" +
		"The feedback of the user is the text between the two feedback tags.\n" +
		"<feedback>\nfirst feedback\n</feedback>\n"
	assert.Equal(t, want, fake.args(1)[6])
	assert.Contains(t, fake.args(2)[6], "second feedback")
	assert.Equal(t, 2, strings.Count(stdout, "  ┃ done"))
	assert.Equal(t, 3, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
}

func TestRunFeedbackAnswersQuestions(t *testing.T) {
	t.Run("answer clears the gate", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestBlocked(runTaskID))
		writeSessionLog(t, filepath.Join(dir, "logs", "ingest-20261228T150000Z.jsonl"), "s-ingest", time.Now().Add(time.Hour))
		answer := settledEvents + writeScript(filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 2))
		research := settledEvents + writeScript(filepath.Join(dir, "research.md"), researchDone(runTaskID, 2))
		plan := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 2))
		fake := newFakePi(t, answer, research, plan)

		stdout, _, err := runPear(t, "1\nanswer text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Equal(t, 3, fake.sessionCount())
		require.GreaterOrEqual(t, len(fake.args(1)), 7)
		assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash", "--session", "s-ingest"}, fake.args(1)[:6])
		assert.Contains(t, fake.args(1)[6], "answer text")
		assert.Equal(t, "/skill:pear-research Task ID: task-one\n"+
			"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n",
			fake.args(2)[4])
		assert.Equal(t, 1, strings.Count(stdout, "answer the questions in ingest.md, then run pear-ingest"))
	})

	t.Run("answer leaves the gate blocking", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestBlocked(runTaskID))
		writeSessionLog(t, filepath.Join(dir, "logs", "ingest-20261228T150000Z.jsonl"), "s-ingest", time.Now().Add(time.Hour))
		stillBlocked := fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: 2\nstatus: complete\ngate: block\nblocking_questions: 1\n---\n", runTaskID)
		answer := settledEvents + writeScript(filepath.Join(dir, "ingest.md"), stillBlocked)
		fake := newFakePi(t, answer)

		stdout, _, err := runPear(t, "1\nanswer text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 1, fake.sessionCount())
		assert.Equal(t, 2, strings.Count(stdout, "answer the questions in ingest.md, then run pear-ingest"))
	})
}

func TestRunFeedbackKeepsText(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
	feedback := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
	fake := newFakePi(t, feedback)

	text := "@start  \"quotes\" and $HOME"
	_, _, err := runPear(t, "2\n"+text+"\nq\n", "run", runTaskID, specPath)

	require.Error(t, err)
	require.Equal(t, 1, fake.sessionCount())
	prompt := fake.args(1)[6]
	want := "<feedback>\n" + text + "\n</feedback>\n"
	assert.Contains(t, prompt, want)
	assert.False(t, strings.HasPrefix(prompt, "@"), "prompt starts with the feedback text")
	assert.False(t, strings.HasSuffix(prompt, text), "prompt ends with the feedback text")
}

func TestRunFeedbackCancelled(t *testing.T) {
	cases := []struct {
		name        string
		input       string
		wantMessage bool
	}{
		{name: "end of input", input: "2\n"},
		{name: "empty line", input: "2\n\nq\n", wantMessage: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := setupRunRepo(t)
			specPath := writeSpec(t)
			dir := runTaskDir(root)
			writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
			writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
			writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
			writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
			fake := newFakePi(t)

			stdout, _, err := runPear(t, tc.input, "run", runTaskID, specPath)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "stopped: the task waits for you")
			assert.Equal(t, 0, fake.sessionCount())
			assert.Equal(t, 2, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
			if tc.wantMessage {
				assert.Contains(t, stdout, "The feedback is empty. Nothing was sent.")
			}
		})
	}
}

func TestRunFeedbackWithoutArtifactChange(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
	fake := newFakePi(t, settledEvents)

	stdout, stderr, err := runPear(t, "2\nfeedback text\nq\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	assert.Equal(t, 1, fake.sessionCount())
	assert.Contains(t, stderr, "✓ plan  done")
	assert.NotContains(t, stderr, "failed")
	assert.Equal(t, 2, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
}

func TestRunFeedbackStartsNewSession(t *testing.T) {
	t.Run("no log", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		feedback := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
		fake := newFakePi(t, feedback)

		stdout, _, err := runPear(t, "2\nfeedback text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, stdout, "pear has no pi session of plan for this task. Your feedback goes to a new session.")
		args := fake.args(1)
		assert.NotContains(t, args, "--session")
		promptText := args[len(args)-1]
		assert.True(t, strings.HasPrefix(promptText, "/skill:pear-plan Task ID: task-one\n"), "prompt:\n%s", promptText)
		assert.Contains(t, promptText, "feedback text")
	})

	t.Run("session not found", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
		missing := "echo \"No session found matching 's-plan'\" >&2\nexit 1"
		feedback := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
		fake := newFakePi(t, missing, feedback)

		stdout, _, err := runPear(t, "2\nfeedback text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Equal(t, 2, fake.sessionCount())
		assert.Contains(t, stdout, "The pi session of plan does not exist any more. Your feedback goes to a new session.")
		first := fake.args(1)
		assert.Contains(t, first, "--session")
		assert.Contains(t, first, "s-plan")
		last := fake.args(2)
		assert.NotContains(t, last, "--session")
		promptText := last[len(last)-1]
		assert.True(t, strings.HasPrefix(promptText, "/skill:pear-plan Task ID: task-one\n"), "prompt:\n%s", promptText)
		assert.Contains(t, promptText, "feedback text")
	})
}

func TestRunFeedbackSendsTextAgain(t *testing.T) {
	t.Run("send the same text again", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
		again := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
		fake := newFakePi(t, failedEvents, again)

		stdout, stderr, err := runPear(t, "2\nretry text\n1\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Equal(t, 2, fake.sessionCount())
		assert.Contains(t, stderr, "model failed")
		assert.Contains(t, fake.args(1)[6], "retry text")
		assert.Contains(t, fake.args(2)[6], "retry text")
		assert.Equal(t, 2, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
	})

	t.Run("go back without the text", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
		fake := newFakePi(t, failedEvents)

		stdout, stderr, err := runPear(t, "2\nretry text\n2\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, stderr, "model failed")
		assert.Equal(t, 2, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
	})
}

func TestRunFeedbackRejectsPlanApproval(t *testing.T) {
	t.Run("session succeeds", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
		approve := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planApproved(runTaskID, 2, 1))
		fake := newFakePi(t, approve)

		stdout, _, err := runPear(t, "2\nfeedback text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 1, fake.sessionCount())
		data, readErr := os.ReadFile(filepath.Join(dir, "plan.md"))
		require.NoError(t, readErr)
		assert.Contains(t, string(data), "\nreview: pending\n")
		assert.NotContains(t, string(data), "review: approved")
		assert.Contains(t, stdout, "The agent approved plan.md. pear set the review back to pending, because only you approve a plan.")
		assert.Equal(t, 2, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
	})

	t.Run("session fails", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
		approveFailed := writeScript(filepath.Join(dir, "plan.md"), planApproved(runTaskID, 2, 1)) + failedEvents
		fake := newFakePi(t, approveFailed)

		stdout, _, err := runPear(t, "2\nfeedback text\n2\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 1, fake.sessionCount())
		data, readErr := os.ReadFile(filepath.Join(dir, "plan.md"))
		require.NoError(t, readErr)
		assert.Contains(t, string(data), "\nreview: pending\n")
		assert.NotContains(t, string(data), "review: approved")
		assert.Contains(t, stdout, "The agent approved plan.md. pear set the review back to pending, because only you approve a plan.")
		assert.Equal(t, 2, strings.Count(stdout, "review plan.md, then approve it or give feedback with pear-plan"))
	})
}

func TestRunFeedbackNamesChanges(t *testing.T) {
	t.Run("names changed files", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		logTime := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
		older := logTime.Add(-time.Hour)
		newer := logTime.Add(time.Hour)
		require.NoError(t, os.Chtimes(filepath.Join(dir, "spec.md"), older, older))
		require.NoError(t, os.Chtimes(filepath.Join(dir, "research.md"), older, older))
		require.NoError(t, os.Chtimes(filepath.Join(dir, "plan.md"), older, older))
		require.NoError(t, os.Chtimes(filepath.Join(dir, "ingest.md"), newer, newer))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261229T120000Z.jsonl"), "s-plan", logTime)
		fake := newFakePi(t, settledEvents)

		_, _, err := runPear(t, "2\nfeedback text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		require.Equal(t, 1, fake.sessionCount())
		promptText := fake.args(1)[6]
		assert.Contains(t, promptText, "These files in .agents/work/task-one/ changed after this session last ran: ingest.md. Read them again before you use them.")
		assert.NotContains(t, promptText, "research.md")
		assert.NotContains(t, promptText, "spec.md")
	})

	t.Run("names branch and tip", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		base := commitRunFile(t, root, "base.txt", "one")
		runGit(t, root, "checkout", "-b", "feat/task-one")
		tip := commitRunFile(t, root, "agent.txt", "two")
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
		writeArtifact(t, filepath.Join(dir, "implement.md"), implementCompleteBase(runTaskID, 1, 1, base[:7]))
		writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261229T120000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))
		fake := newFakePi(t, settledEvents)

		_, _, err := runPear(t, "2\nfeedback text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		require.Equal(t, 1, fake.sessionCount())
		promptText := fake.args(1)[6]
		assert.Contains(t, promptText, fmt.Sprintf("The branch feat/task-one is at %s. It can have changed after this session last ran.", tip[:7]))
	})
}

func TestRunFromPlanContinuesOnSameBranch(t *testing.T) {
	root := setupRunRepo(t)
	base := commitRunFile(t, root, "base.txt", "one")
	runGit(t, root, "checkout", "-b", "feat/task-one")
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	initialImplement := fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: in_progress\ngate: not_run\nbranch: feat/task-one\nbase_commit: %s\ncommits: []\nsteps_total: 1\nsteps_done: 0\ndeviations: 0\n---\n", runTaskID, base[:7])
	writeArtifact(t, filepath.Join(dir, "implement.md"), initialImplement)
	writeSessionLog(t, filepath.Join(dir, "logs", "plan-20261228T150000Z.jsonl"), "s-plan", time.Now().Add(time.Hour))

	feedback := settledEvents + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1))
	implement := settledEvents +
		writeScript(filepath.Join(dir, "implement.md"), implementCompleteBase(runTaskID, 1, 2, base[:7]))
	verify := settledEvents + writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 2, 1))
	fake := newFakePi(t, feedback, implement, verify)

	_, _, err := runPear(t, "feedback text\n1\nq\n", "run", runTaskID, "--from", "plan")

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
	assert.Equal(t, "feat/task-one", runGit(t, root, "rev-parse", "--abbrev-ref", "HEAD"))
	data, readErr := os.ReadFile(filepath.Join(dir, "implement.md"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "branch: feat/task-one")
}

func TestRunRejectsInvalidArguments(t *testing.T) {
	t.Run("one argument without --from", func(t *testing.T) {
		setupRunRepo(t)

		_, _, err := runPear(t, "q\n", "run", runTaskID)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "accepts 2 arg(s)")
	})

	t.Run("--from verify", func(t *testing.T) {
		setupRunRepo(t)
		fake := newFakePi(t)

		_, _, err := runPear(t, "q\n", "run", runTaskID, "--from", "verify")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "verify")
		assert.Equal(t, 0, fake.sessionCount())
	})

	t.Run("missing artifact", func(t *testing.T) {
		setupRunRepo(t)
		fake := newFakePi(t)

		_, _, err := runPear(t, "q\n", "run", runTaskID, "--from", "plan")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "plan.md")
		assert.Equal(t, 0, fake.sessionCount())
	})
}

func TestRunFromWithoutChange(t *testing.T) {
	t.Run("end of input", func(t *testing.T) {
		root := setupRunRepo(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
		fake := newFakePi(t)

		_, _, err := runPear(t, "", "run", runTaskID, "--from", "plan")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 0, fake.sessionCount())
	})

	t.Run("answer without a change", func(t *testing.T) {
		root := setupRunRepo(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
		fake := newFakePi(t, settledEvents)

		stdout, _, err := runPear(t, "feedback text\n", "run", runTaskID, "--from", "plan")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, stdout, "  ┃ done")
		assert.Equal(t, 2, strings.Count(stdout, "Write your feedback for pear-plan."))
	})
}

func TestRunSkipsVerification(t *testing.T) {
	t.Run("--skip-verify", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
		writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))

		verify := settledEvents +
			writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1))
		fake := newFakePi(t, verify)

		_, stderr, err := runPear(t, "q\n", "run", runTaskID, specPath, "--skip-verify")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Contains(t, stderr, "skip verification")
		require.Equal(t, 1, fake.sessionCount())
		assert.Equal(t, []string{"--mode", "json", "--model", "anthropic/claude-opus-5-6"}, fake.args(1)[:4])
		assert.Equal(t, "/skill:pear-verify Task ID: task-one\n"+
			"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n"+
			"The user asks to skip verification. Reason: not given.\n", fake.args(1)[4])
	})

	t.Run("skip choice after the second NO_GO", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
		writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
		writeArtifact(t, filepath.Join(dir, "verify.md"), verifyNoGo(runTaskID, 1, 2, 3, "implement"))

		verify := settledEvents +
			writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 2, 1, 1))
		fake := newFakePi(t, verify)

		_, stderr, err := runPear(t, "4\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Contains(t, stderr, "skip verification")
		require.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, fake.args(1)[4], "The user asks to skip verification. Reason: not given.")
	})
}

func TestRunTakesTaskFromSpecToPullRequest(t *testing.T) {
	root := setupRunRepo(t)
	base := commitRunFile(t, root, "base.txt", "one")
	specPath := writeSpec(t)
	dir := runTaskDir(root)

	ingest := settledEvents +
		copyScript(specPath, filepath.Join(dir, "spec.md")) +
		writeScript(filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	research := settledEvents +
		writeScript(filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	plan := settledEvents +
		writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	implement := settledEvents +
		"git checkout -b feat/task-one\n" +
		"echo change > change.txt\n" +
		"git add change.txt\n" +
		"git -c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false commit -m \"agent work\"\n" +
		"sha=$(git rev-parse HEAD | cut -c1-7)\n" +
		fmt.Sprintf("cat > %q <<EOF\n---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: complete\ngate: pass\nbranch: feat/task-one\nbase_commit: %s\ncommits: [$sha]\nsteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\nEOF\n",
			filepath.Join(dir, "implement.md"), runTaskID, base[:7])
	verify := settledEvents +
		"sha=$(git rev-parse refs/heads/feat/task-one | cut -c1-7)\n" +
		fmt.Sprintf("cat > %q <<EOF\n---\ntask_id: %s\nphase: verify\nversion: 1\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: GO\nverified_commit: $sha\n---\nEOF\n",
			filepath.Join(dir, "verify.md"), runTaskID)
	prepareContent := prPreparedContent(runTaskID, "feat/task-one", "PLACEHOLDER")
	prepare := settledEvents +
		writeScript(filepath.Join(dir, "pr.md"), prepareContent) +
		"sha=$(git rev-parse refs/heads/feat/task-one)\n" +
		fmt.Sprintf("sed -i \"s/PLACEHOLDER/$sha/\" %q\n", filepath.Join(dir, "pr.md"))
	open := settledEvents +
		sedPR(filepath.Join(dir, "pr.md"), "s|^status: .*|status: complete|") +
		sedPR(filepath.Join(dir, "pr.md"), "s|^pr_url:.*|pr_url: https://example.com/pr/42|")
	fake := newFakePi(t, ingest, research, plan, implement, verify, prepare, open)

	_, _, err := runPear(t, "1\n1\n1\n", "run", runTaskID, specPath)

	require.NoError(t, err)
	require.Equal(t, 7, fake.sessionCount())
	data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "pr_url:")
}

// setupCommitTask creates a repo with a task branch and the artifacts of a
// task that verify checked before the last commit of the user.
func setupCommitTask(t *testing.T, withCommits bool) (root, base, agent, user string) {
	t.Helper()

	root = setupRunRepo(t)
	base = commitRunFile(t, root, "base.txt", "one")
	runGit(t, root, "checkout", "-b", "feat/task-one")
	agent = commitRunFile(t, root, "agent.txt", "two")
	user = commitRunFile(t, root, "user.txt", "three")

	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	commits := ""
	if withCommits {
		commits = "commits: [" + agent[:7] + "]\n"
	}
	implement := fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: complete\ngate: pass\nbranch: feat/task-one\nbase_commit: %s\n%ssteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\n",
		runTaskID, base[:7], commits)
	writeArtifact(t, filepath.Join(dir, "implement.md"), implement)
	verify := verifyGoWithCommit(runTaskID, 1, agent[:7]) +
		"\n## Summary\n\nThe verify summary.\n\n## Findings\n\nV-1 note: a note.\n"
	writeArtifact(t, filepath.Join(dir, "verify.md"), verify)
	return root, base, agent, user
}

// commitRunFile writes content to name in dir, commits it and returns the full hash.
func commitRunFile(t *testing.T, dir, name, content string) string {
	t.Helper()

	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content+"\n"), 0o644))
	runGit(t, dir, "add", name)
	runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", content)
	return runGit(t, dir, "rev-parse", "HEAD")
}

func verifyGoWithCommit(taskID string, version int, commit string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: %d\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: GO\nverified_commit: %s\n---\n",
		taskID, version, commit)
}

func TestRunShowsReadableGates(t *testing.T) {
	type gateRun struct {
		specPath string
		dir      string
		agent    string
		user     string
	}
	cases := []struct {
		name         string
		setup        func(t *testing.T) gateRun
		wantContains []string
		wantChoices  string
	}{
		{
			name: "questions",
			setup: func(t *testing.T) gateRun {
				ingest := fmt.Sprintf(`---
task_id: %s
phase: ingest
version: 1
status: complete
gate: block
open_questions: 1
blocking_questions: 1
---

## Summary

The ingest waits for one answer.

## Dependencies and blockers

| ID | Depends on | Status | Blocking |
|----|------------|--------|----------|
| D-1 | Core task | in progress | yes |

## Open questions

| ID | Question | Blocking | Who can answer |
|----|----------|----------|----------------|
| Q-1 | Which schema is mandatory? | yes | PO |
`, runTaskID)
				specPath, dir := arrangeGateArtifacts(t, map[string]string{"ingest.md": ingest})
				return gateRun{specPath: specPath, dir: dir}
			},
			wantContains: []string{
				"▶ Blocking questions", "Q-1", "Which schema is mandatory?",
				"▶ Blocking dependencies", "D-1",
			},
			wantChoices: "  1) give feedback with pear-ingest\n  o) open ingest.md in your editor\n  q) quit\n",
		},
		{
			name: "plan review",
			setup: func(t *testing.T) gateRun {
				plan := fmt.Sprintf(`---
task_id: %s
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
phases: 1
steps: 1
decisions_for_review: 1
---

## Summary

The plan summary.

## Approach

The plan approach.

## Decisions for review

| ID | Decision | Proposal | Reason |
|----|----------|----------|--------|
| DR-1 | Which format? | Plain text. | Readable in logs. |

## Phases and steps

### P-1: Read the files

| Step | Instruction |
|------|-------------|
| S-1 | Read it. |

## Not planned

| Item | Reason |
|------|--------|
| none | |
`, runTaskID)
				specPath, dir := arrangeGateArtifacts(t, map[string]string{
					"ingest.md":   ingestDone(runTaskID, 1),
					"research.md": researchDone(runTaskID, 1),
					"plan.md":     plan,
				})
				return gateRun{specPath: specPath, dir: dir}
			},
			wantContains: []string{
				"▶ Open decisions", "DR-1", "Which format?", "  Phases",
				"Read the files (1 step)", "  Approach",
			},
			wantChoices: "  1) approve\n  2) give feedback with pear-plan\n  o) open plan.md in your editor\n  q) quit\n",
		},
		{
			name: "failed",
			setup: func(t *testing.T) gateRun {
				implement := fmt.Sprintf(`---
task_id: %s
phase: implement
version: 1
based_on_plan_version: 1
status: failed
gate: fail
branch: feat/task-one
base_commit: a1b2c3d
commits: []
steps_total: 1
steps_done: 0
deviations: 1
---

## Summary

The implementation failed.

## Phase verification

| Phase | Command | Result | Attempts | Commit |
|-------|---------|--------|----------|--------|
| P-1 | go test ./... | fail | 3 | |

## Gate

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Format | golangci-lint fmt ./... | 0 | no changes |
| Tests | go test ./... | 1 | one test failed |

## Deviations

| ID | Step | What happened | Needed |
|----|------|---------------|--------|
| DV-1 | S-1 | The test failed. | Fix the parser. |
`, runTaskID)
				specPath, dir := arrangeGateArtifacts(t, map[string]string{
					"ingest.md":    ingestDone(runTaskID, 1),
					"research.md":  researchDone(runTaskID, 1),
					"plan.md":      planApproved(runTaskID, 1, 1),
					"implement.md": implement,
				})
				return gateRun{specPath: specPath, dir: dir}
			},
			wantContains: []string{
				"▶ Commands that did not pass", "P-1", "Tests", "go test ./...",
				"▶ Deviations", "DV-1", "Needed", "Fix the parser.", "0 of 1",
			},
			wantChoices: "  1) give feedback with pear-implement\n  2) give feedback with pear-plan\n  o) open implement.md in your editor\n  q) quit\n",
		},
		{
			name: "no go",
			setup: func(t *testing.T) gateRun {
				verify := fmt.Sprintf(`---
task_id: %s
phase: verify
version: 1
based_on_plan_version: 1
based_on_implement_version: 1
status: complete
verdict: NO_GO
returns_to: plan
blockers: 1
no_go_count: 1
notes: 1
---

## Summary

The verify summary.

## Acceptance criteria

| AC | Verdict | Notes |
|----|---------|-------|
| AC-1 | met | Good. |
| AC-2 | partial | One case missing. |

## Findings

| ID | Severity | Finding | Evidence | Returns to |
|----|----------|---------|----------|------------|
| V-1 | blocker | Fix the plan. | plan.md:10 | plan |
| V-2 | note | Rename it. | log | plan |
`, runTaskID)
				specPath, dir := arrangeGateArtifacts(t, map[string]string{
					"ingest.md":    ingestDone(runTaskID, 1),
					"research.md":  researchDone(runTaskID, 1),
					"plan.md":      planApproved(runTaskID, 1, 1),
					"implement.md": implementComplete(runTaskID, 1, 1),
					"verify.md":    verify,
				})
				return gateRun{specPath: specPath, dir: dir}
			},
			wantContains: []string{
				"▶ Blockers", "V-1", "Fix the plan.", "  Criteria that are not met",
				"partial: One case missing.", "  Notes", "V-2",
			},
			wantChoices: "  1) give feedback with pear-plan\n  o) open verify.md in your editor\n  q) quit\n",
		},
		{
			name: "final review",
			setup: func(t *testing.T) gateRun {
				root := setupRunRepo(t)
				specPath := writeSpec(t)
				base := commitRunFile(t, root, "base.txt", "one")
				runGit(t, root, "checkout", "-b", "feat/task-one")
				agent := commitRunFile(t, root, "agent.txt", "two")
				user := commitRunFile(t, root, "user.txt", "three")
				dir := runTaskDir(root)
				writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
				writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
				writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
				writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
				implement := fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: complete\ngate: pass\nbranch: feat/task-one\nbase_commit: %s\ncommits: [%s]\nsteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\n",
					runTaskID, base[:7], agent[:7])
				writeArtifact(t, filepath.Join(dir, "implement.md"), implement)
				verify := fmt.Sprintf(`---
task_id: %s
phase: verify
version: 1
based_on_plan_version: 1
based_on_implement_version: 1
status: complete
verdict: GO
blockers: 0
notes: 1
verified_commit: %s
---

## Summary

The verify summary.

## Acceptance criteria

| AC | Verdict | Notes |
|----|---------|-------|
| AC-1 | met | Good. |

## Findings

| ID | Severity | Finding | Evidence | Returns to |
|----|----------|---------|----------|------------|
| V-1 | note | Check it. | log | pear-implement |
`, runTaskID, agent[:7])
				writeArtifact(t, filepath.Join(dir, "verify.md"), verify)
				newFakePi(t)
				return gateRun{specPath: specPath, dir: dir, agent: agent, user: user}
			},
			wantContains: []string{
				"▶ Verdict", "GO", "▶ Commits that are not verified",
				"  Summary", "  Acceptance criteria", "AC-1", "met: Good.",
				"  Notes", "V-1", "  Branch and diff", "Branch: feat/task-one",
			},
			wantChoices: "  1) open the pull request\n  2) verify again\n  3) give feedback with pear-implement\n  4) give feedback with pear-plan\n  5) give feedback with pear-ingest\n  o) open verify.md in your editor\n  q) quit\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := tc.setup(t)
			stdout, _, err := runPear(t, "q\n", "run", runTaskID, run.specPath)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "stopped: the task waits for you")
			for _, want := range tc.wantContains {
				assert.Contains(t, stdout, want)
			}
			if run.agent != "" {
				assert.Contains(t, stdout, run.agent[:7])
			}
			if run.user != "" {
				assert.Contains(t, stdout, run.user[:7])
				assert.Contains(t, stdout, "three (you)")
				assert.Contains(t, stdout, run.agent[:7]+"  agent, verified: two")
				assert.Contains(t, stdout, run.user[:7]+"  you, not verified: three")
			}
			assert.True(t, strings.HasSuffix(stdout, tc.wantChoices), "stdout does not end with the choices:\n%s", stdout)
		})
	}
}

func TestRunGateWorksWithUnreadableSection(t *testing.T) {
	plan := fmt.Sprintf(`---
task_id: %s
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
phases: 1
steps: 2
decisions_for_review: 0
---

## Summary

The plan summary.

## Approach

The plan approach.

## Decisions for review

| ID | Decision | Proposal | Reason |
|----|----------|----------|--------|
| none | | | |

## Phases and steps

### P-1: Read the files

| Step | Instruction |
|------|-------------|
| S-1 | Read it. |

## Not planned

| Item | Reason |
|------|--------|
| x | y | z |
`, runTaskID)
	specPath, _ := arrangeGateArtifacts(t, map[string]string{
		"ingest.md":   ingestDone(runTaskID, 1),
		"research.md": researchDone(runTaskID, 1),
		"plan.md":     plan,
	})

	stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Equal(t, "stopped: the task waits for you", err.Error())
	assert.Contains(t, stdout, "| x | y | z |")
	assert.Contains(t, stdout, "The original text:")
	assert.Contains(t, stdout, `pear cannot read this section. plan.md: section "Not planned": row "x" has 3 cells, want 2`)
	assert.Contains(t, stdout, `Warning: plan.md: field "steps" is 2, but the section "Phases and steps" has 1`)
	assert.True(t, strings.HasSuffix(stdout, "  1) approve\n  2) give feedback with pear-plan\n  o) open plan.md in your editor\n  q) quit\n"), stdout)
}

func arrangeGateArtifacts(t *testing.T, files map[string]string) (specPath, dir string) {
	t.Helper()

	root := setupRunRepo(t)
	specPath = writeSpec(t)
	dir = runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	for name, content := range files {
		writeArtifact(t, filepath.Join(dir, name), content)
	}
	newFakePi(t)
	return specPath, dir
}
