package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

type noticeRecorder struct {
	*recorder
	notices []string
}

func (n *noticeRecorder) Notice(lines ...string) {
	n.notices = append(n.notices, lines...)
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
			var saveNotices []string
			for _, notice := range rec.notices {
				if strings.Contains(notice, "pear could not save the session: ") {
					saveNotices = append(saveNotices, notice)
				}
			}
			require.Len(t, saveNotices, 1)
			last := len(rec.events) - 1
			assert.Equal(t, "notice", rec.events[last])
			var ended int
			for i, event := range rec.events {
				if event == "ended" {
					ended = i
				}
			}
			assert.Less(t, ended, last, "the notice comes after SessionEnded")
		})
	}
}

func TestSessionRecordsFailureWhenPiIsNotInPath(t *testing.T) {
	root, dir, specPath := setupPlanTask(t)
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "--mode" ] && [ "$2" = "rpc" ]; then
  /bin/cat >/dev/null
  printf '%s\n' '{"id":"1","type":"response","command":"get_commands","success":true,"data":{"commands":[{"name":"skill:pear-ingest","source":"skill"},{"name":"skill:pear-research","source":"skill"},{"name":"skill:pear-plan","source":"skill"},{"name":"skill:pear-implement","source":"skill"},{"name":"skill:pear-verify","source":"skill"},{"name":"skill:pear-pr","source":"skill"}]}}'
  /bin/rm -- "$0"
  exit 0
fi
exit 99
`
	require.NoError(t, os.WriteFile(filepath.Join(bin, "pi"), []byte(script), 0o755))
	gitPath, err := exec.LookPath("git")
	require.NoError(t, err)
	require.NoError(t, os.Symlink(gitPath, filepath.Join(bin, "git")))
	t.Setenv("PATH", bin)
	rec := &noticeRecorder{recorder: &recorder{}}
	a := app.New(newRunner(t, root, dir, specPath, rec))

	gate, err := a.Run(context.Background())

	require.Error(t, err)
	assert.Nil(t, gate)
	sessions, err := runstate.Sessions(dir)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	assert.Equal(t, runstate.SessionFailed, sessions[0].Result)
	assert.Contains(t, sessions[0].Reason, "executable file not found")
	live, err := filepath.Glob(filepath.Join(dir, "logs", "*.live.json"))
	require.NoError(t, err)
	assert.Empty(t, live)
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
	for _, notice := range rec.notices {
		assert.NotContains(t, notice, "pear could not save the session:")
	}
}
