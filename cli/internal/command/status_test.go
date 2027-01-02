package command_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

const wantFinishedStatus = `Task: finished-task

PHASE      VERSION  STATE
ingest     1        done
research   1        done
plan       1        done
implement  1        done
verify     1        done
pr         -        not started

Next:   needs you: review the change, then run pear-pr
Reason: verify gave GO, and there is no pull request
Spec:   not compared: the source "jira:PROJ-123" is not a file
`

func TestStatusPrintsPhasesNextActionAndReason(t *testing.T) {
	setupTaskRepo(t)

	stdout, stderr, err := run(t, "status", "finished-task")

	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Equal(t, wantFinishedStatus, stdout)
}

func TestStatusShowsRunningSession(t *testing.T) {
	_, dir := setupStatusTask(t, "---\nstatus: open\n---\n# Task\n")
	started := time.Now().Truncate(time.Minute)

	t.Run("running phase", func(t *testing.T) {
		lock, err := runstate.Acquire(context.Background(), dir)
		require.NoError(t, err)
		defer func() { _ = lock.Release() }()
		require.NoError(t, runstate.Write(dir, runstate.State{
			Phase: "implement", PID: 4242, StartedAt: started,
		}))

		stdout, stderr, err := run(t, "status", runTaskID)

		require.NoError(t, err)
		assert.Empty(t, stderr)
		lines := strings.Split(stdout, "\n")
		require.GreaterOrEqual(t, len(lines), 3)
		assert.Equal(t, "Task: task-one", lines[0])
		assert.Equal(t, "Runs:   implement, since "+started.Local().Format("15:04"), lines[1])
		assert.Equal(t, "", lines[2])
	})

	t.Run("starting", func(t *testing.T) {
		lock, err := runstate.Acquire(context.Background(), dir)
		require.NoError(t, err)
		defer func() { _ = lock.Release() }()
		require.NoError(t, runstate.Write(dir, runstate.State{PID: 4242, StartedAt: started}))

		stdout, stderr, err := run(t, "status", runTaskID)

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Contains(t, stdout, "Task: task-one\nRuns:   starting, since "+started.Local().Format("15:04")+"\n")
	})

	t.Run("no record", func(t *testing.T) {
		require.NoError(t, os.Remove(filepath.Join(dir, "run.json")))
		lock, err := runstate.Acquire(context.Background(), dir)
		require.NoError(t, err)
		defer func() { _ = lock.Release() }()

		stdout, stderr, err := run(t, "status", runTaskID)

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Contains(t, stdout, "Task: task-one\nRuns:   unknown phase\n")
	})

	t.Run("record with an end is not running", func(t *testing.T) {
		require.NoError(t, runstate.Write(dir, runstate.State{
			Phase: "implement", StartedAt: started,
			EndedAt: started.Add(time.Minute), Result: runstate.ResultEnded,
		}))
		lock, err := runstate.Acquire(context.Background(), dir)
		require.NoError(t, err)
		defer func() { _ = lock.Release() }()

		stdout, _, err := run(t, "status", runTaskID)

		require.NoError(t, err)
		assert.NotContains(t, stdout, "Runs:")
		assert.True(t, strings.HasPrefix(stdout, "Task: task-one\n\nPHASE"))
	})

	t.Run("free lock is not running", func(t *testing.T) {
		require.NoError(t, runstate.Write(dir, runstate.State{
			Phase: "implement", PID: 4242, StartedAt: started,
		}))
		lock, err := runstate.Acquire(context.Background(), dir)
		require.NoError(t, err)
		require.NoError(t, lock.Release())

		stdout, _, err := run(t, "status", runTaskID)

		require.NoError(t, err)
		assert.NotContains(t, stdout, "Runs:")
	})
}

func TestStatusShowsPRState(t *testing.T) {
	writePrepared := func(t *testing.T, root, commit, _ string, failure string) string {
		t.Helper()
		dir := filepath.Join(root, ".agents", "work", "finished-task")
		content := "---\n" +
			"task_id: finished-task\n" +
			"phase: pr\n" +
			"version: 1\n" +
			"based_on_verify_version: 1\n" +
			"status: prepared\n" +
			"review: pending\n" +
			"approval:\n" +
			"head_commit: " + commit + "\n" +
			"base: main\n" +
			"head: feat/finished-task\n" +
			"state: draft\n" +
			"labels: []\n" +
			"reviewers: []\n" +
			"pr_url:\n" +
			"pr_number:\n" +
			"failure: " + failure + "\n" +
			"---\n\n" +
			"# PR: Test\n\n" +
			"## Needs attention\n\nNone.\n\n" +
			"## Title\n\n`feat: finished task (finished-task)`\n\n" +
			"## Description\n\nThe description.\n"
		writeArtifact(t, filepath.Join(dir, "pr.md"), content)
		return dir
	}

	t.Run("old finished pr", func(t *testing.T) {
		src, err := filepath.Abs(filepath.Join("..", "artifact", "testdata", "finished-task", "pr.md"))
		require.NoError(t, err)
		root, _ := setupTaskRepo(t)
		data, err := os.ReadFile(src)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(
			filepath.Join(root, ".agents", "work", "finished-task", "pr.md"), data, 0o644))

		stdout, stderr, err := run(t, "status", "finished-task")

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Contains(t, stdout, "pr         1        done")
		assert.Contains(t, stdout, "Next:   nothing, the task is done")
		assert.Contains(t, stdout, "Reason: the pull request is open: https://github.com/owner/repo/pull/42")
	})

	t.Run("waits for approval", func(t *testing.T) {
		root, commit := setupTaskRepo(t)
		writePrepared(t, root, commit, "prepared", "")

		stdout, stderr, err := run(t, "status", "finished-task")

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Contains(t, stdout, "pr         1        needs review")
		assert.Contains(t, stdout, "Next:   needs you: review the pull request, then approve it or give feedback with pear-pr")
		assert.Contains(t, stdout, "Reason: pr.md version 1 is prepared and waits for your approval")
	})

	t.Run("approved", func(t *testing.T) {
		root, commit := setupTaskRepo(t)
		dir := writePrepared(t, root, commit, "prepared", "")
		task, err := artifact.Load(dir)
		require.NoError(t, err)
		require.NotNil(t, task.PR)
		require.NoError(t, artifact.ApprovePR(dir, task.PR.Digest))

		stdout, stderr, err := run(t, "status", "finished-task")

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Contains(t, stdout, "pr         1        approved")
		assert.Contains(t, stdout, "Next:   run pear-pr to push the branch and open the pull request")
		assert.Contains(t, stdout, "Reason: you approved pr.md version 1, but the pull request is not open")
	})

	t.Run("failed", func(t *testing.T) {
		root, commit := setupTaskRepo(t)
		dir := writePrepared(t, root, commit, "prepared", "")
		task, err := artifact.Load(dir)
		require.NoError(t, err)
		require.NotNil(t, task.PR)
		require.NoError(t, artifact.ApprovePR(dir, task.PR.Digest))
		path := filepath.Join(dir, "pr.md")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		updated := strings.Replace(string(data), "status: prepared", "status: failed", 1)
		updated = strings.Replace(updated, `failure: ""`, `failure: "the push failed"`, 1)
		require.NoError(t, os.WriteFile(path, []byte(updated), 0o644))

		stdout, stderr, err := run(t, "status", "finished-task")

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Contains(t, stdout, "pr         1        failed")
		assert.Contains(t, stdout, "Next:   needs you: read the failure, then try again or give feedback")
		assert.Contains(t, stdout, "Reason: the pull request is not open: the push failed")
	})
}

func TestStatusReportsCommitsAfterVerification(t *testing.T) {
	root, commit := setupTaskRepo(t)
	runGit(t, root, "checkout", "feat/finished-task")
	require.NoError(t, os.WriteFile(filepath.Join(root, "change.txt"), []byte("two\n"), 0o644))
	runGit(t, root, "add", "change.txt")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "second")
	newCommit := runGit(t, root, "rev-parse", "HEAD")
	runGit(t, root, "checkout", "main")

	stdout, stderr, err := run(t, "status", "finished-task")

	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "verify     1        out of date")
	assert.Contains(t, stdout, "Next:   needs you: review the new commits, then run pear-verify")
	assert.Contains(t, stdout, "Reason: the branch feat/finished-task is at "+newCommit[:7]+", but verify checked "+commit)
}

func TestStatusReportsInvalidArtifact(t *testing.T) {
	root, _ := setupTaskRepo(t)
	ingestPath := filepath.Join(root, ".agents", "work", "finished-task", "ingest.md")
	data, err := os.ReadFile(ingestPath)
	require.NoError(t, err)
	modified := strings.Replace(string(data), "gate: pass                   # pass | block", "gate: maybe", 1)
	require.NotEqual(t, string(data), modified)
	require.NoError(t, os.WriteFile(ingestPath, []byte(modified), 0o644))

	stdout, stderr, err := run(t, "status", "finished-task")

	require.Error(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "ingest.md")
	assert.Contains(t, stderr, `"gate"`)
}

func TestStatusChangesNothingOnDisk(t *testing.T) {
	root, _ := setupTaskRepo(t)
	before := snapshot(t, root)

	_, _, err := run(t, "status", "finished-task")
	require.NoError(t, err)

	after := snapshot(t, root)
	assert.Equal(t, before, after)
}

func TestStatusRejectsInvalidArguments(t *testing.T) {
	t.Run("no argument", func(t *testing.T) {
		stdout, stderr, err := run(t, "status")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "accepts 1 arg(s), received 0")
	})

	t.Run("task ID that leaves the work folder", func(t *testing.T) {
		setupTaskRepo(t)

		stdout, stderr, err := run(t, "status", "../other")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "../other")
	})
}

func TestStatusAgreesWithRunAboutSpec(t *testing.T) {
	const spec = "---\nstatus: open\ndescription: task\n---\n# Task\n\n1. Criterion one.\n"
	cases := []struct {
		name       string
		link       string
		wantStatus []string
		wantPhase  string
		runScript  func(linkPath, dir string) string
	}{
		{
			name: "content",
			link: "---\nstatus: open\ndescription: task\n---\n# Task\n\n1. Criterion two.\n",
			wantStatus: []string{
				"ingest     1        out of date",
				"Next:   run pear-ingest",
				"Reason: the task spec differs from spec.md",
			},
			wantPhase: "pear-ingest",
			runScript: func(linkPath, dir string) string {
				return settledEvents +
					copyScript(linkPath, filepath.Join(dir, "spec.md")) +
					writeScript(filepath.Join(dir, "ingest.md"), ingestBlocked(runTaskID))
			},
		},
		{
			name: "metadata",
			link: "---\nstatus: in-progress\ndescription: task\ndateModified: 2026-12-30\ncompletedDate: 2026-12-31\n---\n# Task\n\n1. Criterion one.\n",
			wantStatus: []string{
				"Next:   run pear-verify",
			},
			wantPhase: "pear-verify",
			runScript: func(linkPath, dir string) string {
				return settledEvents +
					writeScript(filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, dir := setupStatusTask(t, spec)
			linkPath := filepath.Join(root, "task.md")
			writeArtifact(t, linkPath, tc.link)
			writeArtifact(t, filepath.Join(dir, "ingest.md"), withSource(ingestDone(runTaskID, 1), "file:"+linkPath))

			stdout, stderr, err := run(t, "status", runTaskID)

			require.NoError(t, err)
			assert.Empty(t, stderr)
			for _, want := range tc.wantStatus {
				assert.Contains(t, stdout, want)
			}

			fake := newFakePi(t, tc.runScript(linkPath, dir))
			_, _, runErr := runPear(t, "q\n", "run", runTaskID, linkPath)

			require.Error(t, runErr)
			assert.Contains(t, runErr.Error(), "stopped: the task waits for you")
			require.Equal(t, 1, fake.sessionCount())
			assert.True(t, strings.HasPrefix(fake.args(1)[4], "/skill:"+tc.wantPhase+" Task ID: task-one\n"), "prompt:\n%s", fake.args(1)[4])
		})
	}
}

func TestStatusFindsRelativeSource(t *testing.T) {
	const spec = "---\nstatus: open\n---\n# Task\n\nThe spec.\n"
	root, dir := setupStatusTask(t, spec)
	writeArtifact(t, filepath.Join(root, "task.md"), "---\nstatus: open\n---\n# Task\n\nOther text.\n")
	writeArtifact(t, filepath.Join(dir, "ingest.md"), withSource(ingestDone(runTaskID, 1), "file:task.md"))
	sub := filepath.Join(root, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	t.Chdir(sub)

	stdout, stderr, err := run(t, "status", runTaskID)

	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "ingest     1        out of date")
	assert.Contains(t, stdout, "Next:   run pear-ingest")
}

func TestStatusReportsSpecNotCompared(t *testing.T) {
	const spec = "---\nstatus: open\n---\n# Task\n\nThe spec.\n"
	cases := []struct {
		name       string
		source     string
		prepare    func(t *testing.T, root string)
		wantReason string
	}{
		{
			name:       "missing file",
			source:     "file:missing.md",
			wantReason: "no such file or directory",
		},
		{
			name:   "folder at the path",
			source: "file:folder",
			prepare: func(t *testing.T, root string) {
				require.NoError(t, os.Mkdir(filepath.Join(root, "folder"), 0o755))
			},
			wantReason: "is a directory",
		},
		{
			name:   "empty file",
			source: "file:empty.md",
			prepare: func(t *testing.T, root string) {
				writeArtifact(t, filepath.Join(root, "empty.md"), "")
			},
			wantReason: "empty file",
		},
		{
			name:       "source is not a file",
			source:     "jira:PROJ-1",
			wantReason: `the source "jira:PROJ-1" is not a file`,
		},
		{
			name:       "no source",
			wantReason: "ingest.md has no source",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := setupStatusTask(t, spec)
			if tc.source != "" {
				writeArtifact(t, filepath.Join(root, ".agents", "work", runTaskID, "ingest.md"), withSource(ingestDone(runTaskID, 1), tc.source))
			}
			if tc.prepare != nil {
				tc.prepare(t, root)
			}

			stdout, stderr, err := run(t, "status", runTaskID)

			require.NoError(t, err)
			assert.Empty(t, stderr)
			assert.Contains(t, stdout, "PHASE      VERSION  STATE")
			assert.Contains(t, stdout, "Spec:   not compared: ")
			assert.Contains(t, stdout, tc.wantReason)
		})
	}
}

// setupStatusTask creates a git repo with a task that has a complete implement and no verify.
func setupStatusTask(t *testing.T, spec string) (root, dir string) {
	t.Helper()

	root = t.TempDir()
	runGit(t, root, "init", "-b", "feat/task-one")
	t.Chdir(root)
	dir = filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), spec)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementComplete(runTaskID, 1, 1))
	return root, dir
}

// setupTaskRepo creates a git repo in a temp folder, changes into it, and adds the task fixture without pr.md.
func setupTaskRepo(t *testing.T) (root, commit string) {
	t.Helper()

	root = t.TempDir()
	runGit(t, root, "init", "-b", "feat/finished-task")
	require.NoError(t, os.WriteFile(filepath.Join(root, "file.txt"), []byte("one\n"), 0o644))
	runGit(t, root, "add", "file.txt")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "initial")
	commit = runGit(t, root, "rev-parse", "HEAD")
	runGit(t, root, "branch", "main")
	runGit(t, root, "checkout", "main")

	workDir := filepath.Join(root, ".agents", "work")
	require.NoError(t, os.MkdirAll(workDir, 0o755))
	taskDir := filepath.Join(workDir, "finished-task")
	src := filepath.Join("..", "artifact", "testdata", "finished-task")
	require.NoError(t, os.CopyFS(taskDir, os.DirFS(src)))
	require.NoError(t, os.Remove(filepath.Join(taskDir, "pr.md")))

	verifyPath := filepath.Join(taskDir, "verify.md")
	data, err := os.ReadFile(verifyPath)
	require.NoError(t, err)
	replaced := strings.Replace(string(data), "f7a8b9c", commit, 1)
	require.NotEqual(t, string(data), replaced)
	require.NoError(t, os.WriteFile(verifyPath, []byte(replaced), 0o644))

	t.Chdir(root)
	return root, commit
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

type fileState struct {
	mode    os.FileMode
	modTime time.Time
	content string
}

func snapshot(t *testing.T, root string) map[string]fileState {
	t.Helper()

	states := map[string]fileState{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		state := fileState{mode: info.Mode(), modTime: info.ModTime()}
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			state.content = string(data)
		}
		states[rel] = state
		return nil
	})
	require.NoError(t, err)
	return states
}

func TestStatusIgnoresRunJSON(t *testing.T) {
	_, dir := setupStatusTask(t, "---\nstatus: open\n---\n# Task\n")
	before, _, err := run(t, "status", runTaskID)
	require.NoError(t, err)

	ended := time.Now().UTC()
	require.NoError(t, runstate.Write(dir, runstate.State{
		Phase: "plan", StartedAt: ended.Add(-time.Minute),
		EndedAt: ended, Result: runstate.ResultEnded,
	}))

	after, _, err := run(t, "status", runTaskID)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestStatusPrintsTaskAndRunLineBeforeError(t *testing.T) {
	_, dir := setupStatusTask(t, "---\nstatus: open\n---\n# Task\n")
	lock, err := runstate.Acquire(context.Background(), dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = lock.Release() })
	started := time.Now().Truncate(time.Minute)
	require.NoError(t, runstate.Write(dir, runstate.State{
		Phase: "implement", PID: 4242, StartedAt: started,
	}))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.md"), []byte("---\ntask_id: task-one\n"), 0o644))

	stdout, stderr, err := run(t, "status", runTaskID)

	require.Error(t, err)
	assert.Equal(t, "Task: task-one\nRuns:   implement, since "+started.Local().Format("15:04")+"\n", stdout)
	assert.Contains(t, stderr, "plan.md")

	require.NoError(t, lock.Release())
	stdout, stderr, err = run(t, "status", runTaskID)
	require.Error(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "plan.md")
}

func TestStatusIgnoresUnreadableLock(t *testing.T) {
	_, dir := setupStatusTask(t, "---\nstatus: open\n---\n# Task\n")
	require.NoError(t, os.Symlink("run.lock", filepath.Join(dir, "run.lock")))

	stdout, stderr, err := run(t, "status", runTaskID)

	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "Task: task-one")
	assert.NotContains(t, stdout, "Runs:")
}
