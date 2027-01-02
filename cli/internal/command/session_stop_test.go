package command_test

import (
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
			script := `trap 'exit 0' TERM INT HUP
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
		})
	}
}
