package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

func TestPromptKeepsFeedback(t *testing.T) {
	feedback := "@start\n\n\"quotes\" and $HOME"
	result := prompt(feedbackPrompt("task-one", artifact.PhasePlan, "", feedback, false))

	want := "<feedback>\n" + feedback + "\n</feedback>\n"
	assert.Contains(t, result, want)
	assert.False(t, strings.HasPrefix(result, "@"), "prompt starts with the feedback text")
}

func TestPromptForPR(t *testing.T) {
	cases := []struct {
		name string
		in   promptInput
		want string
	}{
		{
			name: "prepare run",
			in:   preparePRPrompt("task-one"),
			want: "/skill:pear-pr Task ID: task-one\n" +
				"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
				"The user approves the pull request in pear, not in this session. Write it in pr.md with status prepared. Do not push and do not open a pull request.\n" +
				"The user reviewed the change and wants the pull request.\n",
		},
		{
			name: "feedback run in a new session",
			in:   feedbackPrompt("task-one", artifact.PhasePR, "", "make it shorter", false),
			want: "/skill:pear-pr Task ID: task-one\n" +
				"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
				"The user approves the pull request in pear, not in this session. Write it in pr.md with status prepared. Do not push and do not open a pull request.\n" +
				"Apply the feedback as a re-run of pear-pr. If it only asks a question, answer in your final message and change no file.\n" +
				"The feedback of the user is the text between the two feedback tags.\n" +
				"<feedback>\nmake it shorter\n</feedback>\n" +
				"The user reviewed the change and wants the pull request.\n",
		},
		{
			name: "open run",
			in:   openPRPrompt("task-one", "f7a8b9c0123456789abcdef0123456789abcdef0"),
			want: "/skill:pear-pr Task ID: task-one\n" +
				"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
				"The user approved pr.md in pear. Push the branch and open the pull request with exactly the content of pr.md.\n" +
				"The approved commit is f7a8b9c0123456789abcdef0123456789abcdef0. If the branch is at a different commit, push nothing and record the failure.\n" +
				"An earlier run can have opened the pull request. Look for it before you push.\n" +
				"In pr.md, change only status, pr_url, pr_number and failure.\n" +
				"The user reviewed the change and wants the pull request.\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, prompt(tc.in))
		})
	}
}

func TestPromptFirstImplement(t *testing.T) {
	cases := []struct {
		name        string
		startBranch string
		want        string
	}{
		{
			name:        "with start branch",
			startBranch: "main-cli",
			want: "/skill:pear-implement Task ID: task-one\n" +
				"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
				"The task started from the branch main-cli. Write it as base_branch in implement.md.\n" +
				"Create the branch of the task from the commit that is checked out.\n",
		},
		{
			name: "without start branch",
			want: "/skill:pear-implement Task ID: task-one\n" +
				"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
				"Create the branch of the task from the commit that is checked out.\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := promptInput{
				TaskID: "task-one", Phase: artifact.PhaseImplement, Headless: true,
				FirstImplement: true, StartBranch: tc.startBranch,
			}
			assert.Equal(t, tc.want, prompt(in))
		})
	}
}

func TestStartBranchForPromptAfterCheckoutChanges(t *testing.T) {
	setup := func(t *testing.T) (string, string) {
		root := setupSessionRepo(t)
		runGitEnv(t, root, nil, "commit", "--allow-empty", "-m", "initial")
		runGitEnv(t, root, nil, "checkout", "-b", "other")
		taskDir := filepath.Join(root, ".agents", "work", "task-one")
		require.NoError(t, os.MkdirAll(taskDir, 0o755))
		return root, taskDir
	}

	t.Run("ready worktree keeps its start branch", func(t *testing.T) {
		root, taskDir := setup(t)
		require.NoError(t, worktree.Write(taskDir, worktree.Info{
			Path: "/tmp/other-task-worktree", StartBranch: "main", StartCommit: "a1b2c3d",
			ReadyAt: time.Now().UTC(),
		}))
		r := &Runner{Root: root, Dir: taskDir, TaskID: "task-one"}

		assert.Equal(t, "main", r.startBranchForPrompt(context.Background()))
	})

	t.Run("failed preparation after a session keeps its start branch", func(t *testing.T) {
		root, taskDir := setup(t)
		require.NoError(t, worktree.Write(taskDir, worktree.Info{
			Path: "/tmp/other-task-worktree", StartBranch: "main", StartCommit: "a1b2c3d",
		}))
		logPath := filepath.Join(taskDir, "logs", "plan-20270101T000000.000Z.jsonl")
		require.NoError(t, runstate.WriteSession(runstate.SessionPath(logPath), runstate.Session{
			Phase: "plan", StartedAt: time.Now().Add(-time.Hour).UTC(),
		}))
		r := &Runner{Root: root, Dir: taskDir, TaskID: "task-one"}

		assert.Equal(t, "main", r.startBranchForPrompt(context.Background()))
	})

	t.Run("failed preparation before any session starts from checkout now", func(t *testing.T) {
		root, taskDir := setup(t)
		require.NoError(t, worktree.Write(taskDir, worktree.Info{
			Path: "/tmp/other-task-worktree", StartBranch: "main", StartCommit: "a1b2c3d",
		}))
		r := &Runner{Root: root, Dir: taskDir, TaskID: "task-one"}

		assert.Equal(t, "other", r.startBranchForPrompt(context.Background()))
	})

	t.Run("folder without record names no start", func(t *testing.T) {
		root, taskDir := setup(t)
		target, err := worktree.Dir(root, "task-one")
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(target, 0o755))
		r := &Runner{Root: root, Dir: taskDir, TaskID: "task-one"}

		assert.Empty(t, r.startBranchForPrompt(context.Background()))
	})
}

func TestPromptLimitsVerifyFeedback(t *testing.T) {
	const line = "This feedback is about the findings in verify.md. Record each decision of the user in verify.md. Do not check new code. Keep based_on_plan_version, based_on_implement_version and verified_commit."

	cases := []struct {
		name     string
		phase    artifact.Phase
		feedback string
		wantLine bool
	}{
		{name: "verify with feedback", phase: artifact.PhaseVerify, feedback: "I accept V-1", wantLine: true},
		{name: "plan with feedback", phase: artifact.PhasePlan, feedback: "I accept V-1"},
		{name: "verify without feedback", phase: artifact.PhaseVerify},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := prompt(feedbackPrompt("task-one", tc.phase, "", tc.feedback, false))

			if tc.wantLine {
				assert.Contains(t, result, line)
			} else {
				assert.NotContains(t, result, line)
			}
		})
	}
}
