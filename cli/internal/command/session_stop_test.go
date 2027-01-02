package command_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestStoppedSessionKeepsAgentCommit(t *testing.T) {
	for _, tc := range []struct {
		name string
		sig  syscall.Signal
	}{
		{name: "SIGINT", sig: syscall.SIGINT},
		{name: "SIGTERM", sig: syscall.SIGTERM},
		{name: "SIGHUP", sig: syscall.SIGHUP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, dir, specPath := setupPlanRunTask(t)
			stateDir := t.TempDir()
			hashFile := filepath.Join(stateDir, "hash")
			ready := filepath.Join(stateDir, "ready")
			script := `cat <<'EVENTS'
{"type":"session","version":3,"id":"s1","cwd":"/tmp"}
{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"bash","args":{"command":"git commit"}}
{"type":"tool_execution_update","toolCallId":"t1","toolName":"bash","partialResult":"working"}
EVENTS
trap 'exit 0' TERM INT HUP
echo work > work.txt
git add work.txt
git -c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false commit -m "agent: work"
git rev-parse HEAD > ` + hashFile + `
echo ready > ` + ready + `
while true; do sleep 0.05; done
`
			newFakePi(t, script)
			p := startPearProcess(t, root, "", "run", runTaskID, specPath)
			waitForFile(t, ready)
			require.Eventually(t, func() bool {
				matches, err := filepath.Glob(filepath.Join(dir, "logs", "*.live.json"))
				return err == nil && len(matches) == 1
			}, 3*time.Second, 10*time.Millisecond)
			require.NoError(t, p.cmd.Process.Signal(tc.sig))
			_ = p.wait(t, 10*time.Second)
			require.Eventually(t, func() bool {
				held, err := runstate.Held(dir)
				return err == nil && !held
			}, 3*time.Second, 10*time.Millisecond)

			hashData, err := os.ReadFile(hashFile)
			require.NoError(t, err)
			hash := strings.TrimSpace(string(hashData))
			sessions, err := runstate.Sessions(dir)
			require.NoError(t, err)
			require.Len(t, sessions, 1)
			got := sessions[0]
			assert.Equal(t, runstate.SessionStopped, got.Result)
			require.Len(t, got.Commits, 1)
			assert.Equal(t, hash, got.Commits[0].Hash)
			assert.True(t, got.Commits[0].Agent)
			live, err := filepath.Glob(filepath.Join(dir, "logs", "*.live.json"))
			require.NoError(t, err)
			assert.Empty(t, live)
		})
	}
}

func TestSessionFailsWhenLogWriteFails(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("needs /dev/full")
	}
	root, dir, specPath := setupPlanRunTask(t)
	logDir := filepath.Join(dir, "logs")
	require.NoError(t, os.MkdirAll(logDir, 0o755))
	base := time.Now().UTC().Truncate(time.Millisecond).Add(-500 * time.Millisecond)
	for i := range 3500 {
		name := fmt.Sprintf("plan-%s.jsonl", base.Add(time.Duration(i)*time.Millisecond).Format("20060102T150405.000Z"))
		require.NoError(t, os.Symlink("/dev/full", filepath.Join(logDir, name)))
	}
	newFakePi(t, `set -e
printf '{"type":"session","version":3,"id":"s1","cwd":"/tmp"}\n'
i=0
while [ $i -lt 60 ]; do
  /bin/echo '{"type":"agent_start"}'
  i=$((i + 1))
  sleep 0.05
done
`)
	start := time.Now()

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	assert.Less(t, time.Since(start), 2*time.Second)
	sessions, err := runstate.Sessions(dir)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	assert.Equal(t, runstate.SessionFailed, sessions[0].Result)
	live, err := filepath.Glob(filepath.Join(logDir, "*.live.json"))
	require.NoError(t, err)
	assert.Empty(t, live)
	_ = root
}

func TestFailedSessionKeepsAgentCommitAndRemovesLiveOutput(t *testing.T) {
	root, dir, specPath := setupPlanRunTask(t)
	hashFile := filepath.Join(t.TempDir(), "hash")
	script := `cat <<'EVENTS'
{"type":"session","version":3,"id":"s1","cwd":"/tmp"}
{"type":"agent_start"}
{"type":"tool_execution_start","toolCallId":"t1","toolName":"bash","args":{"command":"git commit"}}
{"type":"tool_execution_update","toolCallId":"t1","toolName":"bash","partialResult":"working"}
EVENTS
echo work > work.txt
git add work.txt
git -c user.name=Test -c user.email=test@example.com -c commit.gpgsign=false commit -m "agent: work"
git rev-parse HEAD > ` + hashFile + `
exit 1
`
	newFakePi(t, script)

	_, _, err := runPear(t, "q\n", "run", runTaskID, specPath)

	require.Error(t, err)
	hashData, err := os.ReadFile(hashFile)
	require.NoError(t, err)
	hash := strings.TrimSpace(string(hashData))
	sessions, err := runstate.Sessions(dir)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	got := sessions[0]
	assert.Equal(t, runstate.SessionFailed, got.Result)
	assert.Contains(t, got.Reason, "exit status 1")
	require.Len(t, got.Commits, 1)
	assert.Equal(t, hash, got.Commits[0].Hash)
	assert.True(t, got.Commits[0].Agent)
	live, err := filepath.Glob(filepath.Join(dir, "logs", "*.live.json"))
	require.NoError(t, err)
	assert.Empty(t, live)
	_ = root
}
