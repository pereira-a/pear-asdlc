package command_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/command"
	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	runpkg "github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// lockedBuffer is a buffer that is safe for the terminal display goroutine.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func TestRunnerErasesLiveAreaAfterPhase(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init", "-b", "main")
	specPath := filepath.Join(t.TempDir(), "task-spec.txt")
	require.NoError(t, os.WriteFile(specPath, []byte("the spec\n"), 0o644))
	taskID := "task-one"
	dir := filepath.Join(root, ".agents", "work", taskID)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	script := fmt.Sprintf(`cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_update","assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"working message"}}
EVENTS
sleep 0.3
mkdir -p %q
cp %q %q
cat > %q <<'EOF'
---
task_id: %s
phase: ingest
version: 1
status: complete
gate: block
blocking_questions: 1
---
EOF
cat <<'EVENTS'
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"working message"}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
EVENTS
`, dir, specPath, filepath.Join(dir, "spec.md"), filepath.Join(dir, "ingest.md"), taskID)
	fake := newFakePi(t, script)

	buf := &lockedBuffer{}
	printer := ui.NewTerminal(buf, buf, func() (int, int, error) { return 80, 24, nil })
	runner := newTerminalRunner(t, root, dir, taskID, specPath)
	err := command.RunInTerminal(context.Background(), runner, printer, strings.NewReader("q\n"))
	require.Error(t, err)
	require.Equal(t, 1, fake.sessionCount())

	output := buf.String()
	idx := strings.LastIndex(output, ansi.EraseScreenBelow)
	require.GreaterOrEqual(t, idx, 0)
	tail := output[idx+len(ansi.EraseScreenBelow):]
	assert.Contains(t, tail, "ingest  done")
	assert.Contains(t, tail, "working message")
	assert.NotContains(t, tail, "running")
}

func TestRunnerErasesLiveAreaAfterInterrupt(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init", "-b", "main")
	specPath := filepath.Join(t.TempDir(), "task-spec.txt")
	require.NoError(t, os.WriteFile(specPath, []byte("the spec\n"), 0o644))
	taskID := "task-one"
	dir := filepath.Join(root, ".agents", "work", taskID)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	script := `cat <<'EVENTS'
{"type":"agent_start"}
{"type":"message_update","assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"working message"}}
EVENTS
trap 'exit 0' TERM
while true; do sleep 0.05; done
`
	fake := newFakePi(t, script)

	buf := &lockedBuffer{}
	printer := ui.NewTerminal(buf, buf, func() (int, int, error) { return 80, 24, nil })
	runner := newTerminalRunner(t, root, dir, taskID, specPath)
	done := make(chan error, 1)
	go func() {
		done <- command.RunInTerminal(context.Background(), runner, printer, strings.NewReader(""))
	}()
	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), "working message")
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGINT))
	select {
	case runErr := <-done:
		require.Error(t, runErr)
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not stop after SIGINT")
	}
	require.Equal(t, 1, fake.sessionCount())

	output := buf.String()
	idx := strings.LastIndex(output, ansi.EraseScreenBelow)
	require.GreaterOrEqual(t, idx, 0)
	tail := output[idx+len(ansi.EraseScreenBelow):]
	assert.Contains(t, tail, "ingest  failed")
	assert.NotContains(t, tail, "running")
	assert.NotContains(t, output, "\x1b[?")
}

// newTerminalRunner returns a Runner for a task without input or output.
func newTerminalRunner(t *testing.T, root, dir, taskID, specPath string) *runpkg.Runner {
	t.Helper()
	cfg, err := config.Load(root)
	require.NoError(t, err)
	return &runpkg.Runner{
		Root:   root,
		Dir:    dir,
		TaskID: taskID,
		Spec:   specPath,
		Config: cfg,
	}
}
