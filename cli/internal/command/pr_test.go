package command_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

// prPreparedContent returns a valid prepared pr.md.
func prPreparedContent(_ string, _ string, headCommit string) string {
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
		runTaskID, headCommit, "feat/task-one", runTaskID)
}

// setupPRRepo creates a git repo with a task that is ready for the final review.
func setupPRRepo(t *testing.T) (root, dir, tip, specPath string) {
	t.Helper()

	root = setupRunRepo(t)
	base := commitRunFile(t, root, "base.txt", "one")
	runGit(t, root, "checkout", "-b", "feat/task-one")
	tip = commitRunFile(t, root, "change.txt", "two")
	specPath = writeSpec(t)
	dir = runTaskDir(root)
	writeArtifact(t, filepath.Join(dir, "spec.md"), specContent)
	writeArtifact(t, filepath.Join(dir, "ingest.md"), ingestDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "research.md"), researchDone(runTaskID, 1))
	writeArtifact(t, filepath.Join(dir, "plan.md"), planApproved(runTaskID, 1, 1))
	writeArtifact(t, filepath.Join(dir, "implement.md"), implementCompleteBase(runTaskID, 1, 1, base[:7]))
	writeArtifact(t, filepath.Join(dir, "verify.md"), verifySkipped(runTaskID, 1, 1, 1))
	runGit(t, root, "checkout", "main")
	return root, dir, tip, specPath
}

// writePreparedPR writes a valid prepared pr.md into dir.
func writePreparedPR(t *testing.T, dir, _ string, headCommit string) {
	t.Helper()
	writeArtifact(t, filepath.Join(dir, "pr.md"), prPreparedContent(runTaskID, "feat/task-one", headCommit))
}

// approvePRFile sets the approval of pr.md to its current digest.
func approvePRFile(t *testing.T, dir string) string {
	t.Helper()
	task, err := artifact.Load(dir)
	require.NoError(t, err)
	require.NotNil(t, task.PR)
	require.NoError(t, artifact.ApprovePR(dir, task.PR.Digest))
	return task.PR.Digest
}

// editPR replaces one text in pr.md.
func editPR(t *testing.T, dir, old, replacement string) {
	t.Helper()
	path := filepath.Join(dir, "pr.md")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	updated := strings.Replace(string(data), old, replacement, 1)
	require.NotEqual(t, string(data), updated)
	require.NoError(t, os.WriteFile(path, []byte(updated), 0o644))
}

// sedPR returns shell commands that replace one pattern in pr.md.
func sedPR(path, expr string) string {
	return fmt.Sprintf("sed -i '%s' %q\n", expr, path)
}

func TestRunPreparesPR(t *testing.T) {
	root, dir, tip, specPath := setupPRRepo(t)
	title := "feat: retry failed orders (task-one)"
	description := "The intro.\n\n## Changes\n\n- One change."
	content := prPreparedContent(runTaskID, "feat/task-one", tip)
	content = strings.Replace(content, "`feat: add thing (task-one)`", "`"+title+"`", 1)
	content = strings.Replace(content, "The description.", description, 1)
	prepare := settledEvents + writeScript(filepath.Join(dir, "pr.md"), content)
	fake := newFakePi(t, prepare)

	stdout, _, err := runPear(t, "1\nq\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped: the task waits for you")
	require.Equal(t, 1, fake.sessionCount())
	args := fake.args(1)
	assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash"}, args[:4])
	promptText := args[4]
	assert.True(t, strings.HasPrefix(promptText, "/skill:pear-pr Task ID: task-one\n"+
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n"+
		"The user approves the pull request in pear, not in this session. Write it in pr.md with status prepared. Do not push and do not open a pull request.\n"), promptText)
	assert.Contains(t, stdout, "review the pull request, then approve it or give feedback with pear-pr")
	assert.Contains(t, stdout, title)
	assert.Contains(t, stdout, "The intro.")
	assert.Contains(t, stdout, "Changes")
	assert.Contains(t, stdout, "- One change.")
	assert.Contains(t, stdout, "main")
	assert.Contains(t, stdout, "feat/task-one")
	assert.Contains(t, stdout, tip)
	assert.Contains(t, stdout, "draft")
	assert.Contains(t, stdout, "1) approve")
	assert.Contains(t, stdout, "2) give feedback with pear-pr")
	data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "status: prepared")

	_ = root
}

func TestRunPRFeedbackShowsGateAgain(t *testing.T) {
	t.Run("after prepare", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		writeSessionLog(t, filepath.Join(dir, "logs", "pr-20261228T150000Z.jsonl"), "s-prep", time.Now().Add(time.Hour))
		updated := prPreparedContent(runTaskID, "feat/task-one", tip)
		updated = strings.Replace(updated, "\nversion: 1\n", "\nversion: 2\n", 1)
		updated = strings.Replace(updated, "`feat: add thing (task-one)`", "`feat: changed thing (task-one)`", 1)
		feedback := settledEvents + writeScript(filepath.Join(dir, "pr.md"), updated)
		fake := newFakePi(t, feedback)

		stdout, _, err := runPear(t, "2\nchange the title\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Equal(t, 1, fake.sessionCount())
		args := fake.args(1)
		assert.Contains(t, args, "--session")
		assert.Contains(t, args, "s-prep")
		promptText := args[len(args)-1]
		assert.Contains(t, promptText, "The user gives feedback on your work in this session. Phase: pear-pr. Task ID: task-one\n")
		assert.Contains(t, promptText, "The user approves the pull request in pear, not in this session. Write it in pr.md with status prepared. Do not push and do not open a pull request.\n")
		assert.Contains(t, promptText, "change the title")
		assert.Contains(t, stdout, "feat: changed thing (task-one)")
		assert.Equal(t, 2, strings.Count(stdout, "review the pull request, then approve it or give feedback with pear-pr"))
	})

	t.Run("after a failed open session", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		approvePRFile(t, dir)
		editPR(t, dir, "status: prepared", "status: failed")
		editPR(t, dir, `failure: ""`, `failure: "the push was rejected"`)
		writeSessionLog(t, filepath.Join(dir, "logs", "pr-20261228T150000Z.jsonl"), "s-prep", time.Now().Add(-time.Hour))
		writeSessionLog(t, filepath.Join(dir, "logs", "open-pr-20261228T160000Z.jsonl"), "s-open", time.Now())
		updated := prPreparedContent(runTaskID, "feat/task-one", tip)
		updated = strings.Replace(updated, "\nversion: 1\n", "\nversion: 2\n", 1)
		updated = strings.Replace(updated, "`feat: add thing (task-one)`", "`feat: fixed thing (task-one)`", 1)
		feedback := settledEvents + writeScript(filepath.Join(dir, "pr.md"), updated)
		fake := newFakePi(t, feedback)

		stdout, _, err := runPear(t, "2\nchange the title\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Equal(t, 1, fake.sessionCount())
		args := fake.args(1)
		assert.Contains(t, args, "--session")
		assert.Contains(t, args, "s-prep")
		assert.NotContains(t, args, "s-open")
		assert.Contains(t, stdout, "feat: fixed thing (task-one)")
		assert.Equal(t, 1, strings.Count(stdout, "review the pull request, then approve it or give feedback with pear-pr"))
	})
}

func TestRunOpensApprovedPR(t *testing.T) {
	_, dir, tip, specPath := setupPRRepo(t)
	writePreparedPR(t, dir, "feat/task-one", tip)
	path := filepath.Join(dir, "pr.md")
	open := settledEvents +
		sedPR(path, "s|^status: .*|status: complete|") +
		sedPR(path, "s|^pr_url:.*|pr_url: https://example.com/pr/7|")
	fake := newFakePi(t, open)

	stdout, _, err := runPear(t, "1\n", "run", runTaskID, specPath)

	require.NoError(t, err)
	require.Equal(t, 1, fake.sessionCount())
	args := fake.args(1)
	assert.Equal(t, []string{"--mode", "json", "--model", "deepseek/deepseek-flash"}, args[:4])
	want := "/skill:pear-pr Task ID: task-one\n" +
		"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
		"The user approved pr.md in pear. Push the branch and open the pull request with exactly the content of pr.md.\n" +
		"The approved commit is " + tip + ". If the branch is at a different commit, push nothing and record the failure.\n" +
		"An earlier run can have opened the pull request. Look for it before you push.\n" +
		"In pr.md, change only status, pr_url, pr_number and failure.\n" +
		"The user reviewed the change and wants the pull request.\n"
	assert.Equal(t, want, args[4])
	assert.Contains(t, stdout, "The pull request is open: https://example.com/pr/7")
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "status: complete")
	assert.Contains(t, string(data), "pr_url: https://example.com/pr/7")
}

func TestRunRejectsAgentPRApproval(t *testing.T) {
	const message = "The agent approved or opened the pull request in pr.md. pear removed that, because only you approve a pull request."

	t.Run("first prepare run writes review approved", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		content := prPreparedContent(runTaskID, "feat/task-one", tip)
		content = strings.Replace(content, "review: pending", "review: approved", 1)
		prepare := settledEvents + writeScript(filepath.Join(dir, "pr.md"), content)
		fake := newFakePi(t, prepare)

		stdout, _, err := runPear(t, "1\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, stdout, message)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		assert.Contains(t, string(data), "review: pending")
		assert.NotContains(t, string(data), "review: approved")
	})

	t.Run("feedback run writes review approved", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		writeSessionLog(t, filepath.Join(dir, "logs", "pr-20261228T150000Z.jsonl"), "s-prep", time.Now().Add(time.Hour))
		content := prPreparedContent(runTaskID, "feat/task-one", tip)
		content = strings.Replace(content, "\nversion: 1\n", "\nversion: 2\n", 1)
		content = strings.Replace(content, "review: pending", "review: approved", 1)
		feedback := settledEvents + writeScript(filepath.Join(dir, "pr.md"), content)
		fake := newFakePi(t, feedback)

		stdout, _, err := runPear(t, "2\nfeedback text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, stdout, message)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		assert.Contains(t, string(data), "review: pending")
		assert.NotContains(t, string(data), "review: approved")
	})

	t.Run("prepare run writes status complete", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		content := prPreparedContent(runTaskID, "feat/task-one", tip)
		content = strings.Replace(content, "status: prepared", "status: complete", 1)
		content = strings.Replace(content, "pr_url:\n", "pr_url: https://example.com/pr/9\n", 1)
		prepare := settledEvents + writeScript(filepath.Join(dir, "pr.md"), content)
		fake := newFakePi(t, prepare)

		stdout, _, err := runPear(t, "1\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, stdout, message)
		data, readErr := os.ReadFile(filepath.Join(dir, "pr.md"))
		require.NoError(t, readErr)
		assert.Contains(t, string(data), "status: failed")
		assert.Contains(t, string(data), "review: pending")
		assert.Contains(t, string(data), "https://example.com/pr/9")
	})
}

func TestRunAsksAgainAfterPRChange(t *testing.T) {
	t.Run("changed description after approval", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		approvePRFile(t, dir)
		editPR(t, dir, "The description.", "The new description.")
		fake := newFakePi(t)

		stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Equal(t, 0, fake.sessionCount())
		assert.Contains(t, stdout, "review the pull request, then approve it or give feedback with pear-pr")
		assert.Contains(t, stdout, "Reason: pr.md version 1 is prepared and waits for your approval")
	})

	t.Run("new commit after approval", func(t *testing.T) {
		root, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		approvePRFile(t, dir)
		runGit(t, root, "checkout", "feat/task-one")
		newTip := commitRunFile(t, root, "later.txt", "three")
		runGit(t, root, "checkout", "main")
		fake := newFakePi(t)

		stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Equal(t, 0, fake.sessionCount())
		assert.Contains(t, stdout, "review the change, then prepare the pull request again")
		assert.Contains(t, stdout, "Reason: the branch feat/task-one is at "+newTip[:7]+", but pr.md is for "+tip[:7])
	})

	t.Run("changed description during the open session", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		path := filepath.Join(dir, "pr.md")
		open := settledEvents +
			sedPR(path, "s|^status: .*|status: complete|") +
			sedPR(path, "s|^pr_url:.*|pr_url: https://example.com/pr/8|") +
			sedPR(path, "s|The description.|The changed description.|") +
			"sed -i 's/status: failed/status: complete/' /dev/null\n"
		fake := newFakePi(t, open)

		stdout, _, err := runPear(t, "1\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, stdout, "The agent approved or opened the pull request in pr.md. pear removed that, because only you approve a pull request.")
		assert.NotContains(t, stdout, "The pull request is open:")
		data, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		assert.Contains(t, string(data), "status: failed")
		assert.Contains(t, string(data), "https://example.com/pr/8")
	})
}

func TestRunShowsPRFailure(t *testing.T) {
	failScript := func(path string) string {
		return settledEvents +
			sedPR(path, "s|^status: .*|status: failed|") +
			sedPR(path, "s|^failure:.*|failure: \"the push was rejected\"|")
	}
	successScript := func(path string) string {
		return settledEvents +
			sedPR(path, "s|^status: .*|status: complete|") +
			sedPR(path, "s|^pr_url:.*|pr_url: https://example.com/pr/1|")
	}

	t.Run("agent records status failed", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		path := filepath.Join(dir, "pr.md")
		fake := newFakePi(t, failScript(path))

		stdout, _, err := runPear(t, "1\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 1, fake.sessionCount())
		assert.Contains(t, stdout, "the push was rejected")
		assert.Contains(t, stdout, "read the failure, then try again or give feedback")
		assert.Contains(t, stdout, "1) try again")
		data, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		assert.Contains(t, string(data), "status: failed")
		assert.Contains(t, string(data), "the push was rejected")
	})

	t.Run("same failure two times", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		path := filepath.Join(dir, "pr.md")
		fake := newFakePi(t, failScript(path), failScript(path))

		stdout, _, err := runPear(t, "1\n1\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		assert.Equal(t, 2, fake.sessionCount())
		assert.GreaterOrEqual(t, strings.Count(stdout, "the push was rejected"), 2)
	})

	t.Run("second try succeeds", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		path := filepath.Join(dir, "pr.md")
		fake := newFakePi(t, failScript(path), successScript(path))

		stdout, _, err := runPear(t, "1\n1\n", "run", runTaskID, specPath)

		require.NoError(t, err)
		assert.Equal(t, 2, fake.sessionCount())
		assert.Contains(t, stdout, "The pull request is open: https://example.com/pr/1")
	})

	t.Run("pi error", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		fake := newFakePi(t, failedEvents)

		_, _, err := runPear(t, "1\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "model failed")
		assert.Equal(t, 1, fake.sessionCount())
	})
}

func TestRunKeepsPRInOtherPhaseSession(t *testing.T) {
	const message = "The agent approved or opened the pull request in pr.md. pear removed that, because only you approve a pull request."

	t.Run("finished old task after implement feedback", func(t *testing.T) {
		src, err := filepath.Abs(filepath.Join("..", "artifact", "testdata", "finished-task", "pr.md"))
		require.NoError(t, err)
		root, commit := setupTaskRepo(t)
		editTaskFile(t, root, "implement.md", "base_commit: a1b2c3d", "base_commit: "+commit[:7])
		prPath := filepath.Join(root, ".agents", "work", "finished-task", "pr.md")
		data, err := os.ReadFile(src)
		require.NoError(t, err)
		writeArtifact(t, prPath, string(data))
		fake := newFakePi(t, settledEvents)

		stdout, _, err := runPear(t, "feedback text\n", "feedback", "finished-task", "implement")

		require.NoError(t, err)
		require.Equal(t, 1, fake.sessionCount())
		assert.NotContains(t, stdout, message)
		after, readErr := os.ReadFile(prPath)
		require.NoError(t, readErr)
		assert.Equal(t, string(data), string(after))
	})

	t.Run("failed open after implement feedback", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		digest := approvePRFile(t, dir)
		editPR(t, dir, "status: prepared", "status: failed")
		editPR(t, dir, `failure: ""`, `failure: "the push was rejected"`)
		prPath := filepath.Join(dir, "pr.md")
		before, err := os.ReadFile(prPath)
		require.NoError(t, err)
		fake := newFakePi(t, settledEvents)

		stdout, _, err := runPear(t, "3\nfeedback text\nq\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped: the task waits for you")
		require.Equal(t, 1, fake.sessionCount())
		assert.NotContains(t, stdout, message)
		after, readErr := os.ReadFile(prPath)
		require.NoError(t, readErr)
		assert.Equal(t, string(before), string(after))
		assert.Contains(t, string(after), "review: approved")
		assert.Contains(t, string(after), "approval: "+digest)
	})
}

func TestRunContinuesPR(t *testing.T) {
	t.Run("prepared file shows the gate with zero sessions", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		fake := newFakePi(t)

		stdout, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

		require.Error(t, err)
		assert.Equal(t, 0, fake.sessionCount())
		assert.Contains(t, stdout, "review the pull request, then approve it or give feedback with pear-pr")
		assert.Contains(t, stdout, "feat: add thing (task-one)")
	})

	t.Run("approved file starts the open session", func(t *testing.T) {
		_, dir, tip, specPath := setupPRRepo(t)
		writePreparedPR(t, dir, "feat/task-one", tip)
		approvePRFile(t, dir)
		path := filepath.Join(dir, "pr.md")
		open := settledEvents +
			sedPR(path, "s|^status: .*|status: complete|") +
			sedPR(path, "s|^pr_url:.*|pr_url: https://example.com/pr/2|")
		fake := newFakePi(t, open)

		stdout, _, err := runPear(t, "", "run", runTaskID, specPath)

		require.NoError(t, err)
		require.Equal(t, 1, fake.sessionCount())
		promptText := fake.args(1)[4]
		assert.Contains(t, promptText, "An earlier run can have opened the pull request. Look for it before you push.")
		assert.Contains(t, promptText, "The approved commit is "+tip+".")
		assert.Contains(t, stdout, "The pull request is open: https://example.com/pr/2")
	})
}

func TestRunOpensPRAfterUserCommits(t *testing.T) {
	successScript := func(path string) string {
		return settledEvents +
			sedPR(path, "s|^status: .*|status: complete|") +
			sedPR(path, "s|^pr_url:.*|pr_url: https://example.com/pr/7|")
	}

	t.Run("open prompt states the user reviewed and wants no new verification", func(t *testing.T) {
		root, _, _, user := setupCommitTask(t, true)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		path := filepath.Join(dir, "pr.md")
		prepare := settledEvents + writeScript(path, prPreparedContent(runTaskID, "feat/task-one", user))
		fake := newFakePi(t, prepare, successScript(path))

		stdout, _, err := runPear(t, "1\n1\n", "run", runTaskID, specPath)

		require.NoError(t, err)
		require.Equal(t, 2, fake.sessionCount())
		openPrompt := fake.args(2)[4]
		assert.Contains(t, openPrompt, "The user reviewed the change and wants the pull request.")
		assert.Contains(t, openPrompt, "The user wants no new verification.")
		assert.Contains(t, stdout, "The pull request is open: https://example.com/pr/7")
	})

	t.Run("retry open prompt states the user reviewed and wants no new verification", func(t *testing.T) {
		root, _, _, user := setupCommitTask(t, true)
		specPath := writeSpec(t)
		dir := runTaskDir(root)
		path := filepath.Join(dir, "pr.md")
		prepare := settledEvents + writeScript(path, prPreparedContent(runTaskID, "feat/task-one", user))
		failOpen := settledEvents +
			sedPR(path, "s|^status: .*|status: failed|") +
			sedPR(path, "s|^failure:.*|failure: \"the push was rejected\"|")
		fake := newFakePi(t, prepare, failOpen, successScript(path))

		stdout, _, err := runPear(t, "1\n1\n1\n", "run", runTaskID, specPath)

		require.NoError(t, err)
		require.Equal(t, 3, fake.sessionCount())
		assert.Contains(t, fake.args(2)[4], "The user reviewed the change and wants the pull request.")
		assert.Contains(t, fake.args(2)[4], "The user wants no new verification.")
		assert.Contains(t, fake.args(3)[4], "The user reviewed the change and wants the pull request.")
		assert.Contains(t, fake.args(3)[4], "The user wants no new verification.")
		assert.Contains(t, stdout, "The pull request is open: https://example.com/pr/7")
	})
}
