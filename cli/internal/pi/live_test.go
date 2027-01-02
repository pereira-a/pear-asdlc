package pi_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
)

func TestRunKeepsLiveOutputAndRemovesUpdatesFromLog(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "logs", "implement-1.jsonl")
	livePath := strings.TrimSuffix(logPath, ".jsonl") + ".live.json"
	script := `cat <<'EVENTS'
{"type":"session","version":3,"id":"s1","cwd":"/tmp"}
{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"bash","args":{"command":"noisy"}}
EVENTS
i=0
while [ $i -lt 20 ]; do
  printf '{"type":"tool_execution_update","toolCallId":"t1","toolName":"bash","partialResult":"line %s"}\n' "$i"
  i=$((i + 1))
  sleep 0.01
done
sleep 0.15
cat <<'EVENTS'
{"type":"tool_execution_end","toolCallId":"t1","toolName":"bash","isError":false,"result":"final output"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
EVENTS
`
	writeFakePi(t, script)
	done := make(chan error, 1)
	var text string
	go func() {
		var err error
		text, err = pi.Run(context.Background(), pi.Session{
			Dir: dir, Model: "provider/model", Prompt: "prompt", LogPath: logPath,
			LiveInterval: 25 * time.Millisecond,
		})
		done <- err
	}()

	require.Eventually(t, func() bool {
		data, err := os.ReadFile(livePath)
		return err == nil && strings.Contains(string(data), `"partialResult":"line 19"`)
	}, 3*time.Second, 5*time.Millisecond, "live file has the latest update while the tool runs")

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not end")
	}
	assert.Equal(t, "done", text)
	_, err := os.Stat(livePath)
	assert.ErrorIs(t, err, os.ErrNotExist)

	logged, err := os.ReadFile(logPath)
	require.NoError(t, err)
	logText := string(logged)
	assert.NotContains(t, logText, "tool_execution_update")
	assert.Equal(t, 1, strings.Count(logText, `"type":"tool_execution_end"`))
	assert.Equal(t, 1, strings.Count(logText, `"result":"final output"`))
	assert.True(t, strings.HasPrefix(logText, `{"type":"session"`), "the session header is the first line")
	assert.Contains(t, logText, `"type":"pear_time"`)
}

func TestRunDeletesLiveFileOnEveryEnd(t *testing.T) {
	eventsWithUpdate := `cat <<'EVENTS'
{"type":"session","version":3,"id":"s1","cwd":"/tmp"}
{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"bash","args":{"command":"x"}}
{"type":"tool_execution_update","toolCallId":"t1","toolName":"bash","partialResult":"running"}
EVENTS
`
	cases := []struct {
		name   string
		script string
		code   int
		cancel bool
	}{
		{
			name: "normal end with a tool that never ends",
			script: eventsWithUpdate + `cat <<'EVENTS'
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
EVENTS
exit 0
`,
		},
		{
			name:   "failure",
			script: eventsWithUpdate + "exit 1\n",
			code:   1,
		},
		{
			name:   "cancelled in the middle of a tool",
			script: eventsWithUpdate + "sleep 10\n",
			cancel: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			logPath := filepath.Join(t.TempDir(), "logs", "x-1.jsonl")
			livePath := strings.TrimSuffix(logPath, ".jsonl") + ".live.json"
			writeFakePi(t, tc.script)
			ctx := context.Background()
			if tc.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				defer cancel()
				go func() {
					require.Eventually(t, func() bool {
						_, err := os.Stat(livePath)
						return err == nil
					}, 5*time.Second, 5*time.Millisecond)
					cancel()
				}()
			}
			_, err := pi.Run(ctx, pi.Session{
				Dir: dir, Model: "provider/model", Prompt: "prompt", LogPath: logPath,
			})
			if tc.code != 0 {
				require.Error(t, err)
			} else if tc.cancel {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			_, statErr := os.Stat(livePath)
			assert.ErrorIs(t, statErr, os.ErrNotExist)
		})
	}
}

func TestRunReportsLiveWriteErrorWithoutStopping(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "logs", "x-1.jsonl")
	livePath := strings.TrimSuffix(logPath, ".jsonl") + ".live.json"
	// Put a folder at the live file path, so writing the file fails.
	require.NoError(t, os.MkdirAll(livePath, 0o755))
	writeFakePi(t, `cat <<'EVENTS'
{"type":"session","version":3,"id":"s1","cwd":"/tmp"}
{"type":"agent_start"}
{"type":"tool_execution_update","toolCallId":"t1","toolName":"bash","partialResult":"running"}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
EVENTS
`)
	var saveErr error
	text, err := pi.Run(context.Background(), pi.Session{
		Dir: dir, Model: "provider/model", Prompt: "prompt", LogPath: logPath,
		SaveError: func(err error) { saveErr = err },
	})
	require.NoError(t, err)
	assert.Equal(t, "done", text)
	require.Error(t, saveErr)
}
