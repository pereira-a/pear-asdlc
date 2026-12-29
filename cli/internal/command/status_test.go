package command_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func TestStatusReportsCommitsAfterVerification(t *testing.T) {
	root, commit := setupTaskRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(root, "change.txt"), []byte("two\n"), 0o644))
	runGit(t, root, "add", "change.txt")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "second")
	newCommit := runGit(t, root, "rev-parse", "HEAD")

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
			root, dir := setupStatusTask(t, spec, "")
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
	root, dir := setupStatusTask(t, spec, "")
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
			root, _ := setupStatusTask(t, spec, "")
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
func setupStatusTask(t *testing.T, spec, source string) (root, dir string) {
	t.Helper()

	root = t.TempDir()
	runGit(t, root, "init", "-b", "feat/task-one")
	t.Chdir(root)
	dir = filepath.Join(root, ".agents", "work", runTaskID)
	writeArtifact(t, filepath.Join(dir, "spec.md"), spec)
	ingest := ingestDone(runTaskID, 1)
	if source != "" {
		ingest = withSource(ingest, source)
	}
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingest)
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
