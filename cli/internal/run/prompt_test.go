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
