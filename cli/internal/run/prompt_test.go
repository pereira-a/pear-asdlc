package run

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestPromptKeepsFeedback(t *testing.T) {
	feedback := "@start\n\n\"quotes\" and $HOME"
	result := prompt(promptInput{
		TaskID:   "task-one",
		Phase:    artifact.PhasePlan,
		Headless: true,
		Feedback: feedback,
	})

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
			in: promptInput{
				TaskID: "task-one", Phase: artifact.PhasePR, Headless: true, PR: true,
			},
			want: "/skill:pear-pr Task ID: task-one\n" +
				"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
				"The user approves the pull request in pear, not in this session. Write it in pr.md with status prepared. Do not push and do not open a pull request.\n" +
				"The user reviewed the change and wants the pull request.\n",
		},
		{
			name: "feedback run in a new session",
			in: promptInput{
				TaskID: "task-one", Phase: artifact.PhasePR, Headless: true, PR: true,
				Feedback: "make it shorter",
			},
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
			in: promptInput{
				TaskID: "task-one", Phase: artifact.PhasePR, Headless: true,
				Open: true, Commit: "f7a8b9c0123456789abcdef0123456789abcdef0",
			},
			want: "/skill:pear-pr Task ID: task-one\n" +
				"No user is in this session. Do not wait for an answer. Write each question in the artifact.\n" +
				"The user approved pr.md in pear. Push the branch and open the pull request with exactly the content of pr.md.\n" +
				"The approved commit is f7a8b9c0123456789abcdef0123456789abcdef0. If the branch is at a different commit, push nothing and record the failure.\n" +
				"An earlier run can have opened the pull request. Look for it before you push.\n" +
				"In pr.md, change only status, pr_url, pr_number and failure.\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, prompt(tc.in))
		})
	}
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
			result := prompt(promptInput{
				TaskID:   "task-one",
				Phase:    tc.phase,
				Headless: true,
				Feedback: tc.feedback,
			})

			if tc.wantLine {
				assert.Contains(t, result, line)
			} else {
				assert.NotContains(t, result, line)
			}
		})
	}
}
