package app_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
)

const (
	taskID      = "task-one"
	specContent = "the spec\n"

	settledEvents = `cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
EVENTS
`

	failedEvents = `cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"partial"}],"stopReason":"error","errorMessage":"model failed"}}
{"type":"agent_settled","aborted":false}
EVENTS
`
)

// recorder stores one line for each event of run.Progress.
type recorder struct {
	events []string
}

func (r *recorder) PhaseStarted(phase artifact.Phase, _, _ string) {
	r.events = append(r.events, "started "+string(phase))
}

func (r *recorder) Activity(activity.Activity) {
	if n := len(r.events); n > 0 && r.events[n-1] == "activity" {
		return
	}
	r.events = append(r.events, "activity")
}

func (r *recorder) SessionEnded() {
	r.events = append(r.events, "ended")
}

func (r *recorder) PhaseFinished(phase artifact.Phase, _ string) {
	r.events = append(r.events, "finished "+string(phase))
}

func (r *recorder) PhaseFailed(err *run.PhaseError) {
	r.events = append(r.events, "failed "+string(err.Phase))
}

func (r *recorder) Retry(gateview.View) {
	r.events = append(r.events, "retry")
}

func (r *recorder) Notice(...string) {
	r.events = append(r.events, "notice")
}

func (r *recorder) Err() error { return nil }

// newRunner returns a Runner for a task with a recorder as progress.
func newRunner(t *testing.T, root, dir, specPath string, progress run.Progress) *run.Runner {
	t.Helper()
	cfg, err := config.Load(root)
	require.NoError(t, err)
	return &run.Runner{
		Root:     root,
		Dir:      dir,
		TaskID:   taskID,
		Spec:     specPath,
		Config:   cfg,
		Progress: progress,
	}
}

// newFakePi writes a fake pi executable in PATH. It answers get_commands and
// runs one script for each session.
func newFakePi(t *testing.T, scripts ...string) *fakePi {
	t.Helper()

	dir := t.TempDir()
	f := &fakePi{t: t, dir: dir}
	commands := make([]string, 0, 6)
	for _, name := range []string{"pear-ingest", "pear-research", "pear-plan", "pear-implement", "pear-verify", "pear-pr"} {
		commands = append(commands, fmt.Sprintf(`{"name":"skill:%s","source":"skill"}`, name))
	}
	skills := fmt.Sprintf(`{"id":"1","type":"response","command":"get_commands","success":true,"data":{"commands":[%s]}}`,
		strings.Join(commands, ",")) + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "skills.json"), []byte(skills), 0o644))
	for i, body := range scripts {
		path := filepath.Join(dir, fmt.Sprintf("script%d.sh", i+1))
		require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	}
	wrapper := fmt.Sprintf(`#!/bin/sh
dir=%q
if [ "$1" = "--mode" ] && [ "$2" = "rpc" ]; then
  r=$(cat "$dir/rpc-count" 2>/dev/null || echo 0)
  r=$((r + 1))
  echo "$r" > "$dir/rpc-count"
  cat >/dev/null
  cat "$dir/skills.json"
  exit 0
fi
n=$(cat "$dir/count" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "$dir/count"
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

func (f *fakePi) sessionCount() int {
	return countFile(f.t, filepath.Join(f.dir, "count"))
}

func (f *fakePi) rpcCount() int {
	return countFile(f.t, filepath.Join(f.dir, "rpc-count"))
}

func countFile(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var n int
	_, err = fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &n)
	require.NoError(t, err)
	return n
}

func setupRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	runGit(t, root, "init", "-b", "main")
	t.Chdir(root)
	return root
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func taskDir(root string) string {
	return filepath.Join(root, ".agents", "work", taskID)
}

func writeSpec(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "task-spec.txt")
	require.NoError(t, os.WriteFile(path, []byte(specContent), 0o644))
	return path
}

func writeArtifact(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func writeSessionLog(t *testing.T, path, id string, mtime time.Time) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	content := fmt.Sprintf("{\"type\":\"session\",\"version\":3,\"id\":%q,\"cwd\":\"/tmp\"}\n", id)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	require.NoError(t, os.Chtimes(path, mtime, mtime))
}

func writeScript(path, content string) string {
	return fmt.Sprintf("mkdir -p %q\ncat > %q <<'EOF'\n%sEOF\n", filepath.Dir(path), path, content)
}

func commitFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content+"\n"), 0o644))
	runGit(t, dir, "add", name)
	runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", content)
	return runGit(t, dir, "rev-parse", "HEAD")
}

func ingestDone(version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: %d\nstatus: complete\ngate: pass\nblocking_questions: 0\n---\n",
		taskID, version)
}

func researchDone(version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: research\nversion: %d\nbased_on_ingest_version: %d\nstatus: complete\ngate: pass\nblocking_questions: 0\ncontradicted_assumptions: 0\n---\n",
		taskID, version, version)
}

func planPending(version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: %d\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: pending\ndecisions_for_review: 0\n---\n\n## Summary\n\nThe plan summary.\n\n## Approach\n\nThe plan approach.\n",
		taskID, version)
}

func planApproved(version int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: plan\nversion: %d\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: approved\ndecisions_for_review: 0\n---\n\n## Summary\n\nThe plan summary.\n\n## Approach\n\nThe plan approach.\n",
		taskID, version)
}

func implementComplete() string {
	return implementCompleteBase(1, "a1b2c3d")
}

func implementCompleteBase(version int, base string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: %d\nbased_on_plan_version: 1\nstatus: complete\ngate: pass\nbranch: feat/task-one\nbase_commit: %s\ncommits: []\nsteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\n",
		taskID, version, base)
}

func verifySkipped(version, basedOnPlan int) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: %d\nbased_on_plan_version: %d\nbased_on_implement_version: 1\nstatus: complete\nverdict: SKIPPED\nskipped_by: user\n---\n",
		taskID, version, basedOnPlan)
}

func verifyNoGo(version, noGoCount, blockers int, returnsTo string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: verify\nversion: %d\nbased_on_plan_version: 1\nbased_on_implement_version: %d\nstatus: complete\nverdict: NO_GO\nreturns_to: %s\nblockers: %d\nno_go_count: %d\n---\n\n## Findings\n\n| ID | Severity | Finding | Evidence | Returns to |\n|----|----------|----------|----------|------------|\n| V-1 | blocker | fix the retry | test log | %s |\n",
		taskID, version, version, returnsTo, blockers, noGoCount, returnsTo)
}

func prPreparedContent(headCommit string) string {
	return fmt.Sprintf("---\n"+
		"task_id: %s\n"+
		"phase: pr\n"+
		"version: 1\n"+
		"based_on_verify_version: 1\n"+
		"status: prepared\n"+
		"review: pending\n"+
		"approval:\n"+
		"head_commit: %s\n"+
		"base: main\n"+
		"head: %s\n"+
		"state: draft\n"+
		"labels: []\n"+
		"reviewers: []\n"+
		"pr_url:\n"+
		"pr_number:\n"+
		"failure:\n"+
		"---\n\n"+
		"# PR: Test\n\n"+
		"## Needs attention\n\n"+
		"None.\n\n"+
		"## Changelog\n\n"+
		"| Version | Change |\n"+
		"|---------|--------|\n"+
		"| 1 | Pull request prepared |\n\n"+
		"## Title\n\n"+
		"`feat: add thing (%s)`\n\n"+
		"## Description\n\n"+
		"The description.\n",
		taskID, headCommit, "feat/task-one", taskID)
}

func writePreparedPR(t *testing.T, dir, headCommit string) {
	t.Helper()
	writeArtifact(t, filepath.Join(dir, "pr.md"), prPreparedContent(headCommit))
}

func approvePRFile(t *testing.T, dir string) {
	t.Helper()
	task, err := artifact.Load(dir)
	require.NoError(t, err)
	require.NotNil(t, task.PR)
	require.NoError(t, artifact.ApprovePR(dir, task.PR.Digest))
}

func editPR(t *testing.T, dir, old, replacement string) {
	t.Helper()
	path := filepath.Join(dir, "pr.md")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	updated := strings.Replace(string(data), old, replacement, 1)
	require.NotEqual(t, string(data), updated)
	require.NoError(t, os.WriteFile(path, []byte(updated), 0o644))
}

func sedPR(path, expr string) string {
	return fmt.Sprintf("sed -i '%s' %q\n", expr, path)
}

// setupPRTask creates a repository with a task branch and a task ready for the
// pull request review.
func setupPRTask(t *testing.T) (root, dir, tip, specPath string) {
	t.Helper()
	root = setupRepo(t)
	base := commitFile(t, root, "base.txt", "one")
	runGit(t, root, "checkout", "-b", "feat/task-one")
	tip = commitFile(t, root, "change.txt", "two")
	specPath = writeSpec(t)
	dir = taskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementCompleteBase(1, base[:7]))
	writeArtifact(t, filepath.Join(dir, "verify.md"), verifySkipped(1, 1))
	runGit(t, root, "checkout", "main")
	return root, dir, tip, specPath
}
