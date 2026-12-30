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
