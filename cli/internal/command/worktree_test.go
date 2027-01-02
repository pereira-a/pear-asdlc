package command_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

func TestTwoTasksRunAtTheSameTime(t *testing.T) {
	root := setupRunRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".agents/work/\n"), 0o644))
	commitRunFile(t, root, "base.txt", "one")
	runGit(t, root, "add", ".gitignore")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "ignore tasks")
	base := runGit(t, root, "rev-parse", "HEAD")
	dirs := map[string]string{}
	specs := map[string]string{}
	for _, id := range []string{"M9", "M10"} {
		dir := filepath.Join(root, ".agents", "work", id)
		dirs[id] = dir
		writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
		writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestFor(id))
		writeArtifact(t, filepath.Join(dir, "research.md"), researchFor(id))
		writeArtifact(t, filepath.Join(dir, "plan.md"), planApprovedFor(id, 1))
		writeArtifact(t, filepath.Join(dir, "verify.md"), verifySkippedFor(id, 1))
		specs[id] = writeSpec(t)
	}
	script := concurrentPiScript(map[string]string{
		"M9":  dirs["M9"],
		"M10": dirs["M10"],
	}, base[:7])
	bin := filepath.Join(t.TempDir(), "bin")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "pi"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	before := snapshotCheckout(t, root)

	first := startPearProcess(t, root, "q\n", "run", "M9", specs["M9"])
	second := startPearProcess(t, root, "q\n", "run", "M10", specs["M10"])
	_ = first.wait(t, 20*time.Second)
	_ = second.wait(t, 20*time.Second)

	assert.Equal(t, before, snapshotCheckout(t, root))
	assert.Equal(t, "main", runGit(t, root, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.Equal(t, []string{"M9 work"}, commitSubjects(t, root, base, "feat/m9"))
	assert.Equal(t, []string{"M10 work"}, commitSubjects(t, root, base, "feat/m10"))
	assert.Contains(t, runGit(t, root, "ls-tree", "-r", "--name-only", "feat/m9"), "m9.txt")
	assert.NotContains(t, runGit(t, root, "ls-tree", "-r", "--name-only", "feat/m9"), "m10.txt")
	assert.Contains(t, runGit(t, root, "ls-tree", "-r", "--name-only", "feat/m10"), "m10.txt")
	assert.NotContains(t, runGit(t, root, "ls-tree", "-r", "--name-only", "feat/m10"), "m9.txt")
	data, err := os.ReadFile(filepath.Join(dirs["M9"], "implement.md"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "branch: feat/m9")
	data, err = os.ReadFile(filepath.Join(dirs["M10"], "implement.md"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "branch: feat/m10")
}

func TestRunKeepsCheckoutChanges(t *testing.T) {
	root := setupRunRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".agents/work/\n"), 0o644))
	commitRunFile(t, root, "base.txt", "one")
	runGit(t, root, "add", ".gitignore")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "ignore tasks")
	specPath := writeSpec(t)
	dir := filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	require.NoError(t, os.WriteFile(filepath.Join(root, "base.txt"), []byte("changed\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "staged.txt"), []byte("staged\n"), 0o644))
	runGit(t, root, "add", "staged.txt")
	require.NoError(t, os.WriteFile(filepath.Join(root, "new.txt"), []byte("new\n"), 0o644))
	newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 2, 1)))
	statusBefore := runGit(t, root, "status", "--porcelain")
	headBefore := runGit(t, root, "rev-parse", "HEAD")
	branchBefore := runGit(t, root, "rev-parse", "--abbrev-ref", "HEAD")

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Equal(t, statusBefore, runGit(t, root, "status", "--porcelain"))
	assert.Equal(t, headBefore, runGit(t, root, "rev-parse", "HEAD"))
	assert.Equal(t, branchBefore, runGit(t, root, "rev-parse", "--abbrev-ref", "HEAD"))
	data, err := os.ReadFile(filepath.Join(root, "base.txt"))
	require.NoError(t, err)
	assert.Equal(t, "changed\n", string(data))
	data, err = os.ReadFile(filepath.Join(root, "staged.txt"))
	require.NoError(t, err)
	assert.Equal(t, "staged\n", string(data))
	data, err = os.ReadFile(filepath.Join(root, "new.txt"))
	require.NoError(t, err)
	assert.Equal(t, "new\n", string(data))
}

func TestSetupFailureStopsTheRunAndNextStartWorks(t *testing.T) {
	root := setupRunRepo(t)
	marker := filepath.Join(t.TempDir(), "marker")
	setupScript := fmt.Sprintf(`#!/bin/sh
if [ ! -e %q ]; then
  touch %q
  echo "setup line one"
  echo "setup line two"
  exit 3
fi
exit 0
`, marker, marker)
	writeExecutable(t, filepath.Join(root, "scripts", "setup.sh"), setupScript)
	require.NoError(t, os.WriteFile(filepath.Join(root, "pear.yaml"), []byte("worktree:\n  setup: ./scripts/setup.sh\n"), 0o644))
	runGit(t, root, "add", "scripts/setup.sh", "pear.yaml")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	specPath := writeSpec(t)
	dir := filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	fake := newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1)))

	stdout, stderr, runErr := runPear(t, "", "run", runTaskID, specPath)

	require.Error(t, runErr)
	assert.Equal(t, 0, fake.sessionCount())
	msg := stdout + stderr + runErr.Error()
	assert.Contains(t, msg, "setup command: ./scripts/setup.sh")
	assert.Contains(t, msg, "exit code 3")
	assert.Contains(t, msg, "setup line two")
	assert.Contains(t, msg, "logs/setup-")
	logs, err := filepath.Glob(filepath.Join(dir, "logs", "setup-*.log"))
	require.NoError(t, err)
	require.Len(t, logs, 1)
	lines := strings.Split(runErr.Error(), "\n")
	require.Len(t, lines, 5, runErr.Error())
	assert.Contains(t, lines[0], "setup command: ./scripts/setup.sh")
	assert.Contains(t, lines[0], "exit code 3")
	assert.Equal(t, "setup line one", lines[1])
	assert.Equal(t, "setup line two", lines[2])
	assert.Equal(t, "Run pear run task-one <spec> to try again.", lines[3])
	assert.Equal(t, "Log: "+logs[0], lines[4])
	idxSuffix := strings.Index(stderr, "Run pear run task-one <spec> to try again.")
	idxLog := strings.Index(stderr, "Log: "+logs[0])
	assert.Greater(t, idxLog, idxSuffix, stderr)
	state, ok, readErr := runstate.Read(dir)
	require.NoError(t, readErr)
	require.True(t, ok)
	assert.Empty(t, state.Phase)
	assert.Equal(t, runstate.ResultFailed, state.Result)
	assert.Contains(t, state.Reason, "setup command")
	assert.True(t, strings.HasSuffix(state.Reason, "Log: "+logs[0]), state.Reason)
	assert.Less(t, strings.Index(state.Reason, "Run pear run task-one <spec> to try again."), strings.Index(state.Reason, "Log: "+logs[0]))
	info, ok, readErr := worktree.Read(dir)
	require.NoError(t, readErr)
	require.True(t, ok)
	assert.True(t, info.ReadyAt.IsZero())

	_, _, err = runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	assert.Equal(t, 1, fake.sessionCount())
	info, ok, readErr = worktree.Read(dir)
	require.NoError(t, readErr)
	require.True(t, ok)
	assert.False(t, info.ReadyAt.IsZero())
	data, err := os.ReadFile(filepath.Join(dir, "plan.md"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "phase: plan")
}

func TestStartCutOffDuringSetupBeginsAgain(t *testing.T) {
	root := setupRunRepo(t)
	stateDir := t.TempDir()
	marker := filepath.Join(stateDir, "marker")
	started := filepath.Join(stateDir, "started")
	setupScript := fmt.Sprintf(`#!/bin/sh
if [ ! -e %q ]; then
  touch %q %q
  sleep 30
fi
exit 0
`, marker, marker, started)
	writeExecutable(t, filepath.Join(root, "setup.sh"), setupScript)
	require.NoError(t, os.WriteFile(filepath.Join(root, "pear.yaml"), []byte("worktree:\n  setup: ./setup.sh\n"), 0o644))
	runGit(t, root, "add", "setup.sh", "pear.yaml")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	specPath := writeSpec(t)
	dir := filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	fake := newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1)))

	p := startPearProcess(t, root, "", "run", runTaskID, specPath)
	waitForFile(t, started)
	require.NoError(t, syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL))
	_ = p.wait(t, 5*time.Second)
	require.Eventually(t, func() bool {
		held, err := runstate.Held(dir)
		return err == nil && !held
	}, 3*time.Second, 10*time.Millisecond)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	assert.Equal(t, 1, fake.sessionCount())
	info, ok, err := worktree.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.False(t, info.ReadyAt.IsZero())
	assert.Equal(t, 1, strings.Count(runGit(t, root, "worktree", "list", "--porcelain"), "worktree "+info.Path))
	data, err := os.ReadFile(filepath.Join(dir, "spec.md"))
	require.NoError(t, err)
	assert.Equal(t, specContent, string(data))
}

func TestStopDuringSetupHasNoRetryMessage(t *testing.T) {
	root := setupRunRepo(t)
	stateDir := t.TempDir()
	started := filepath.Join(stateDir, "started")
	setupScript := fmt.Sprintf(`#!/bin/sh
trap 'exit 0' TERM
touch %q
while true; do sleep 0.05; done
`, started)
	writeExecutable(t, filepath.Join(root, "setup.sh"), setupScript)
	require.NoError(t, os.WriteFile(filepath.Join(root, "pear.yaml"), []byte("worktree:\n  setup: ./setup.sh\n"), 0o644))
	runGit(t, root, "add", "setup.sh", "pear.yaml")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	specPath := writeSpec(t)
	dir := filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	newFakePi(t, settledEvents)

	p := startPearProcess(t, root, "", "run", runTaskID, specPath)
	waitForFile(t, started)
	require.NoError(t, p.cmd.Process.Signal(syscall.SIGINT))
	_ = p.wait(t, 10*time.Second)

	assert.NotContains(t, p.out.String()+p.errOut.String(), "to try again.")
}

func TestTaskBranchWorktreeAndErrors(t *testing.T) {
	root := setupRunRepo(t)
	base := commitRunFile(t, root, "base.txt", "one")
	runGit(t, root, "checkout", "-b", "feat/task-one")
	commitRunFile(t, root, "agent.txt", "two")
	specPath := writeSpec(t)
	dir := filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementCompleteBase(runTaskID, 1, 1, base[:7]))
	fake := newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1)))

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Your checkout is on feat/task-one. Switch it to another branch, then run pear run task-one <spec> again.")
	assert.NotContains(t, err.Error(), "to try again.")
	assert.Equal(t, 0, fake.sessionCount())

	runGit(t, root, "checkout", "main")
	_, _, err = runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 1, fake.sessionCount())
	info, ok, err := worktree.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Empty(t, info.StartBranch)
	branch, err := worktreeBranch(t, info.Path)
	require.NoError(t, err)
	assert.Equal(t, "feat/task-one", branch)

	missingDir := filepath.Join(root, ".agents", "work", "missing-branch")
	missingSpec := writeSpec(t)
	writeArtifact(t, filepath.Join(missingDir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(missingDir, "ingest.md"), ingestFor("missing-branch"))
	writeArtifact(t, filepath.Join(missingDir, "research.md"), researchFor("missing-branch"))
	writeArtifact(t, filepath.Join(missingDir, "plan.md"), planApprovedFor("missing-branch", 1))
	writeArtifact(t, filepath.Join(missingDir, "implement.md"), implementForBranch("missing-branch", "feat/missing"))

	_, _, err = runPear(t, "q\n", "run", "missing-branch", missingSpec)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "The branch feat/missing does not exist.")
	assert.Equal(t, 1, fake.sessionCount())
	_, statErr := os.Stat(worktree.InfoPath(missingDir))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestNoCommitRunsInCheckoutWithNotice(t *testing.T) {
	root := setupRunRepo(t)
	specPath := writeSpec(t)
	dir := filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	fake := newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1)))

	stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Equal(t, 1, fake.sessionCount())
	assert.Equal(t, 1, strings.Count(stdout, "The project has no commit yet, so the agents work in your checkout."))
	_, statErr := os.Stat(worktree.InfoPath(dir))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestPearInsideItsWorktree(t *testing.T) {
	root := setupRunRepo(t)
	commitRunFile(t, root, "base.txt", "one")
	specPath := writeSpec(t)
	dir := filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1)))

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	info, ok, err := worktree.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)

	statusIn := func(cwd string) string {
		t.Helper()
		p := startPearProcess(t, cwd, "", "status", runTaskID)
		require.NoError(t, p.wait(t, 10*time.Second))
		return p.out.String()
	}
	assert.Contains(t, statusIn(info.Path), "Task: task-one")
	sub := filepath.Join(info.Path, "pkg", "deep")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	assert.Contains(t, statusIn(sub), "Task: task-one")

	manual := filepath.Join(t.TempDir(), "manual")
	runGit(t, root, "worktree", "add", "--detach", manual, "HEAD")
	manualID := "manual-task"
	manualDir := filepath.Join(manual, ".agents", "work", manualID)
	manualSpec := writeSpec(t)
	writeArtifact(t, filepath.Join(manualDir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(manualDir, "ingest.md"), ingestFor(manualID))
	writeArtifact(t, filepath.Join(manualDir, "research.md"), researchFor(manualID))
	newFakePi(t, settledEvents+writeScript(filepath.Join(manualDir, "plan.md"),
		strings.ReplaceAll(planPending(runTaskID, 1, 1), runTaskID, manualID)))

	p := startPearProcess(t, manual, "q\n", "run", manualID, manualSpec)
	_ = p.wait(t, 20*time.Second)
	manualInfo, ok, err := worktree.Read(manualDir)
	require.NoError(t, err)
	require.True(t, ok)
	status := startPearProcess(t, manualInfo.Path, "", "status", manualID)
	require.NoError(t, status.wait(t, 10*time.Second))
	assert.Contains(t, status.out.String(), "Task: manual-task")
	assert.Contains(t, status.out.String(), "plan")
}

func concurrentPiScript(taskDirs map[string]string, base string) string {
	skills := `{"id":"1","type":"response","command":"get_commands","success":true,"data":{"commands":[` +
		`{"name":"skill:pear-ingest","source":"skill"},` +
		`{"name":"skill:pear-research","source":"skill"},` +
		`{"name":"skill:pear-plan","source":"skill"},` +
		`{"name":"skill:pear-implement","source":"skill"},` +
		`{"name":"skill:pear-verify","source":"skill"},` +
		`{"name":"skill:pear-pr","source":"skill"}]}}`
	return fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--mode" ] && [ "$2" = "rpc" ]; then
  cat >/dev/null
  printf '%%s\n' %q
  exit 0
fi
case "$*" in
  *"Task ID: M9"*) id=M9; branch=feat/m9; file=m9.txt; taskdir=%q ;;
  *"Task ID: M10"*) id=M10; branch=feat/m10; file=m10.txt; taskdir=%q ;;
  *) echo "unexpected task" >&2; exit 1 ;;
esac
sleep 0.3
git switch -c "$branch" >/dev/null
echo "$id" > "$file"
git add "$file"
git -c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false commit -m "$id work" >/dev/null
sha=$(git rev-parse HEAD)
cat > "$taskdir/implement.md" <<EOF
---
task_id: $id
phase: implement
version: 1
based_on_plan_version: 1
status: complete
gate: pass
branch: $branch
base_commit: %s
commits: [$sha]
steps_total: 1
steps_done: 1
deviations: 0
---
EOF
cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
EVENTS
`, skills, taskDirs["M9"], taskDirs["M10"], base)
}

func snapshotCheckout(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if entry.IsDir() {
			if rel == ".git" || rel == ".agents" {
				return filepath.SkipDir
			}
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		files[rel] = string(data)
		return nil
	})
	require.NoError(t, err)
	return files
}

func commitSubjects(t *testing.T, root, from, branch string) []string {
	t.Helper()
	out := runGit(t, root, "log", "--format=%s", from+"..refs/heads/"+branch)
	var subjects []string
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if line != "" {
			subjects = append(subjects, line)
		}
	}
	return subjects
}

func worktreeBranch(t *testing.T, dir string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o755))
}

func ingestFor(id string) string {
	return strings.ReplaceAll(ingestDone(id, 1), runTaskID, id)
}

func researchFor(id string) string {
	return strings.ReplaceAll(researchDone(id, 1), runTaskID, id)
}

func planApprovedFor(id string, version int) string {
	return strings.ReplaceAll(planApproved(id, version, 1), runTaskID, id)
}

func verifySkippedFor(id string, version int) string {
	return strings.ReplaceAll(verifySkipped(id, version, version, version), runTaskID, id)
}

func implementForBranch(id, branch string) string {
	return fmt.Sprintf("---\ntask_id: %s\nphase: implement\nversion: 1\nbased_on_plan_version: 1\nstatus: complete\ngate: pass\nbranch: %s\nbase_commit: a1b2c3d\ncommits: []\nsteps_total: 1\nsteps_done: 1\ndeviations: 0\n---\n", id, branch)
}

func commitInWorktree(t *testing.T, dir, file, content, message string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644))
	cmd := exec.Command("git", "-C", dir, "add", file)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	cmd = exec.Command("git", "-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", message)
	cmd.Env = append(os.Environ(), "GIT_REFLOG_ACTION=pear-agent")
	out, err = cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return runGit(t, dir, "rev-parse", "HEAD")
}

func TestSessionCommitsReadFromWorktreeReflog(t *testing.T) {
	root := setupRunRepo(t)
	commitRunFile(t, root, "base.txt", "one")
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	hashes := filepath.Join(t.TempDir(), "hashes")
	script := `echo work > agent.txt
git add agent.txt
git -c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false commit -m "agent work" >/dev/null
git rev-parse HEAD > ` + hashes + `
` + writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	newFakePi(t, settledEvents+script)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	hashData, err := os.ReadFile(hashes)
	require.NoError(t, err)
	hash := strings.TrimSpace(string(hashData))
	sessions, err := runstate.Sessions(dir)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.Len(t, sessions[0].Commits, 1)
	assert.Equal(t, hash, sessions[0].Commits[0].Hash)
	assert.True(t, sessions[0].Commits[0].Agent)
}

func TestWorkCompleteInterruptedReadsWorktreeReflog(t *testing.T) {
	root := setupRunRepo(t)
	commitRunFile(t, root, "base.txt", "one")
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1))
	folder, err := worktree.Ensure(context.Background(), worktree.Options{
		Root: root, Dir: dir, TaskID: runTaskID,
	})
	require.NoError(t, err)
	logPath := filepath.Join(dir, "logs", "plan-20270102T080000.000Z.jsonl")
	require.NoError(t, runstate.WriteSession(runstate.SessionPath(logPath), runstate.Session{
		Phase: "plan", StartedAt: time.Now().Add(-time.Minute).UTC(),
	}))
	hash := commitInWorktree(t, folder, "agent.txt", "work\n", "agent work")
	newFakePi(t)

	_, _, err = runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	session, ok, err := runstate.ReadSession(runstate.SessionPath(logPath))
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, session.Commits, 1)
	assert.Equal(t, hash, session.Commits[0].Hash)
	assert.True(t, session.Commits[0].Agent)
}

func TestPearRunGivesLockFileToSetup(t *testing.T) {
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		t.Skip("needs /proc/self/fd")
	}
	root := setupRunRepo(t)
	script := `#!/bin/sh
if [ -e /proc/self/fd/3 ]; then
  readlink /proc/self/fd/3 > fd3.txt
fi
`
	writeExecutable(t, filepath.Join(root, "setup.sh"), script)
	require.NoError(t, os.WriteFile(filepath.Join(root, "pear.yaml"), []byte("worktree:\n  setup: ./setup.sh\n"), 0o644))
	runGit(t, root, "add", "setup.sh", "pear.yaml")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1)))

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	info, ok, err := worktree.Read(dir)
	require.NoError(t, err)
	require.True(t, ok)
	data, err := os.ReadFile(filepath.Join(info.Path, "fd3.txt"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "run.lock"), strings.TrimSpace(string(data)))
}

func TestImplementPromptUsesRecordedStartAfterCheckoutChanges(t *testing.T) {
	root := setupRunRepo(t)
	commitRunFile(t, root, "base.txt", "one")
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	newFakePi(t, settledEvents+writeScript(filepath.Join(dir, "plan.md"), planPending(runTaskID, 1, 1)))
	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)
	require.Error(t, err)
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	runGit(t, root, "checkout", "-b", "other")
	fake := newFakePi(t, settledEvents)

	_, _, err = runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	require.Equal(t, 1, fake.sessionCount())
	args := fake.args(1)
	promptText := args[len(args)-1]
	assert.Contains(t, promptText, "The task started from the branch main. Write it as base_branch in implement.md.")
	assert.NotContains(t, promptText, "The task started from the branch other.")
}

func TestSetupFailureNamesPearRunEvenWhenOutputDoesToo(t *testing.T) {
	root := setupRunRepo(t)
	script := `#!/bin/sh
echo "use pear run now"
exit 4
`
	writeExecutable(t, filepath.Join(root, "setup.sh"), script)
	require.NoError(t, os.WriteFile(filepath.Join(root, "pear.yaml"), []byte("worktree:\n  setup: ./setup.sh\n"), 0o644))
	runGit(t, root, "add", "setup.sh", "pear.yaml")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	specPath := writeSpec(t)
	dir := runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	newFakePi(t, settledEvents)

	_, _, err := runPear(t, "", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "Run pear run task-one <spec> to try again.")
}
