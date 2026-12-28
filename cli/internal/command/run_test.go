package command_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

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
		writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1))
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
	assert.Contains(t, stderr, "ingest:")
	assert.Contains(t, stderr, "plan:")
}

func TestRunContinuesAfterApprovalWithoutModel(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1))

	implement := settledEvents +
		writeScript(filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1))
	verify := settledEvents +
		writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1))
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
		setupRunRepo(t)
		specPath := writeSpec(t)
		failed := `cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":"provider failed"}}
{"type":"agent_settled","aborted":false}
EVENTS
`
		fake := newFakePi(t, failed)

		_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "provider failed")
		assert.Equal(t, 1, fake.sessionCount())
	})

	t.Run("same artifact", func(t *testing.T) {
		root := setupRunRepo(t)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDraft(runTaskID))
		fake := newFakePi(t, settledEvents)

		_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "did not change")
		assert.Contains(t, err.Error(), "done")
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
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "verify.md"), verifyNoGo(runTaskID, 1, 1, 2, "implement"))

	retry := settledEvents +
		writeScript(filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 2))
	verify := settledEvents +
		writeScript(filepath.Join(dir, "verify.md"), verifyNoGo(runTaskID, 2, 2, 3, "implement"))
	fake := newFakePi(t, retry, verify)

	stdout, _, err := runPear(t, "", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 2, fake.sessionCount())
	assert.Equal(t, "/skill:pear-implement Task ID: task-one\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n"+
		"The blockers in the Findings section of .agents/work/task-one/verify.md are feedback.\n",
		fake.args(1)[4])
	assert.Contains(t, fake.args(2)[4], "/skill:pear-verify Task ID: task-one\n")
	assert.Equal(t, 2, strings.Count(stdout, "V-1 blocker: fix the retry"))
}

func TestRunContinuesInterruptedTask(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementInProgress(runTaskID))

	implement := settledEvents +
		writeScript(filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1))
	verify := settledEvents +
		writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1))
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
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1))

	ingest := settledEvents +
		copyScript(specPath, filepath.Join(dir, "spec.md")) +
		writeScript(filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 2))
	research := settledEvents +
		writeScript(filepath.Join(dir, "research.md"), researchDone(runTaskID, 2))
	plan := settledEvents +
		writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2))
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
				"plan.md":     planPending(runTaskID, 1),
			},
		},
		{
			name: "failed gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1),
				"implement.md": implementFailed(runTaskID),
			},
		},
		{
			name: "no go gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1),
				"implement.md": implementComplete(runTaskID, 1),
				"verify.md":    verifyNoGo(runTaskID, 1, 1, 2, "plan"),
			},
		},
		{
			name: "repeated no go gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1),
				"implement.md": implementComplete(runTaskID, 1),
				"verify.md":    verifyNoGo(runTaskID, 1, 2, 3, "implement"),
			},
		},
		{
			name: "branch missing gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1),
				"implement.md": implementComplete(runTaskID, 1),
				"verify.md":    verifyGo(runTaskID, 1),
			},
		},
		{
			name: "final review gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1),
				"implement.md": implementComplete(runTaskID, 1),
				"verify.md":    verifySkipped(runTaskID, 1),
			},
		},
		{
			name: "pr failed gate",
			files: map[string]string{
				"ingest.md":    ingestDone(runTaskID, 1),
				"research.md":  researchDone(runTaskID, 1),
				"plan.md":      planApproved(runTaskID, 1),
				"implement.md": implementComplete(runTaskID, 1),
				"verify.md":    verifySkipped(runTaskID, 1),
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

func planPending(taskID string, version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: %d\nbased_on_ingest_version: %d\nbased_on_research_version: %d\nstatus: complete\nreview: pending\ndecisions_for_review: 0\n---\n\n## Summary\n\nThe plan summary.\n\n## Approach\n\nThe plan approach.\n",
		taskID, version, version, version)
}

func planApproved(taskID string, version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: %d\nbased_on_ingest_version: %d\nbased_on_research_version: %d\nstatus: complete\nreview: approved\ndecisions_for_review: 0\n---\n\n## Summary\n\nThe plan summary.\n\n## Approach\n\nThe plan approach.\n",
		taskID, version, version, version)
}

func implementComplete(taskID string, version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: %d\nbased_on_plan_version: 1\nstatus: complete\ngate: pass\nbranch: feat/task-one\nbase_commit: a1b2c3d\ncommits: []\nsteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\n",
		taskID, version)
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

func verifySkipped(taskID string, version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: %d\nbased_on_plan_version: 1\nbased_on_implement_version: 1\nstatus: complete\nverdict: SKIPPED\nskipped_by: user\n---\n",
		taskID, version)
}

func verifyNoGo(taskID string, version, noGoCount, blockers int, returnsTo string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: %d\nbased_on_plan_version: 1\nbased_on_implement_version: %d\nstatus: complete\nverdict: NO_GO\nreturns_to: %s\nblockers: %d\nno_go_count: %d\n---\n\n## Findings\n\nV-1 blocker: fix the retry\n",
		taskID, version, version, returnsTo, blockers, noGoCount)
}

func prFailed(taskID string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: pr\nversion: 1\nbased_on_verify_version: 1\nstatus: failed\n---\n", taskID)
}
