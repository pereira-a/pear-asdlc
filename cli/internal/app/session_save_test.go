package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

type noticeRecorder struct {
	*recorder
	notices []string
}

func (n *noticeRecorder) Notice(lines ...string) {
	for _, line := range lines {
		n.notices = append(n.notices, line)
	}
	n.recorder.Notice(lines...)
}

func TestRunGoesOnWhenSessionFilesCannotBeWritten(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "the session file cannot be written at the end",
			body: `{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
`,
		},
		{
			name: "the live file also cannot be written",
			body: `{"type":"agent_start"}
{"type":"tool_execution_update","toolCallId":"t1","toolName":"bash","partialResult":"running"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, dir, specPath := setupPlanTask(t)
			logsDir := filepath.Join(dir, "logs")
			script := "chmod 0555 " + logsDir + "\n" +
				"cat <<'EVENTS'\n" + tc.body + "EVENTS\n" +
				writeScript(filepath.Join(dir, "plan.md"), planPending(1))
			newFakePi(t, script)
			rec := &noticeRecorder{recorder: &recorder{}}
			a := app.New(newRunner(t, root, dir, specPath, rec))
			t.Cleanup(func() { _ = os.Chmod(logsDir, 0o755) })

			gate, err := a.Run(context.Background())

			require.NoError(t, err)
			require.NotNil(t, gate)
			assert.Equal(t, pipeline.GatePlanReview, gate.Action.Gate)
			require.Len(t, rec.notices, 1)
			assert.Contains(t, rec.notices[0], "pear could not save the session: ")
			var ended, notice int
			for i, event := range rec.events {
				if event == "ended" {
					ended = i
				}
				if event == "notice" && notice == 0 {
					notice = i
				}
			}
			assert.Less(t, ended, notice, "the notice comes after SessionEnded")
		})
	}
}

func TestRunHasNoNoticeWhenLogCannotBeOpened(t *testing.T) {
	root, dir, specPath := setupPlanTask(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "logs"), []byte("not a folder"), 0o644))
	newFakePi(t, settledEvents)
	rec := &noticeRecorder{recorder: &recorder{}}
	a := app.New(newRunner(t, root, dir, specPath, rec))

	gate, err := a.Run(context.Background())

	require.Error(t, err)
	assert.Nil(t, gate)
	assert.Empty(t, rec.notices)
}
