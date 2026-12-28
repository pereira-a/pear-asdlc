package run_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/config"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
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
	initGit(t, root)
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
	runner, err := newRunner(t, root, dir, taskID, specPath, buf, "q\n")
	require.NoError(t, err)
	err = runner.Run(context.Background())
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
	initGit(t, root)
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
	runner, err := newRunner(t, root, dir, taskID, specPath, buf, "")
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		done <- runner.Run(context.Background())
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

// newRunner returns a Runner that writes to buf in terminal mode.
func newRunner(t *testing.T, root, dir, taskID, specPath string, buf *lockedBuffer, input string) (*run.Runner, error) {
	t.Helper()
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	return &run.Runner{
		Root:   root,
		Dir:    dir,
		TaskID: taskID,
		Spec:   specPath,
		Config: cfg,
		In:     strings.NewReader(input),
		UI:     ui.NewTerminal(buf, buf, func() (int, int, error) { return 80, 24, nil }),
	}, nil
}

func initGit(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "init", "-b", "main")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

type fakePi struct {
	t   *testing.T
	dir string
}

func newFakePi(t *testing.T, scripts ...string) *fakePi {
	t.Helper()
	dir := t.TempDir()
	f := &fakePi{t: t, dir: dir}
	commands := make([]string, 0, 6)
	for _, name := range []string{"pear-ingest", "pear-research", "pear-plan", "pear-implement", "pear-verify", "pear-pr"} {
		commands = append(commands, fmt.Sprintf(`{"name":"skill:%s","source":"skill"}`, name))
	}
	skills := fmt.Sprintf(`{"id":"1","type":"response","command":"get_commands","success":true,"data":{"commands":[%s]}}`,
		strings.Join(commands, ",")) + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "skills.json"), []byte(skills), 0o644))
	for i, body := range scripts {
		path := filepath.Join(dir, fmt.Sprintf("script%d.sh", i+1))
		require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	}
	wrapper := fmt.Sprintf(`#!/bin/sh
dir=%q
if [ "$1" = "--mode" ] && [ "$2" = "rpc" ]; then
  cat >/dev/null
  cat "$dir/skills.json"
  exit 0
fi
n=$(cat "$dir/count" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "$dir/count"
script="$dir/script$n.sh"
if [ ! -f "$script" ]; then
  echo "fake pi: unexpected session $n" >&2
  exit 1
fi
exec /bin/sh "$script" "$@"
`, dir)
	bin := filepath.Join(dir, "bin")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "pi"), []byte(wrapper), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return f
}

func (f *fakePi) sessionCount() int {
	data, err := os.ReadFile(filepath.Join(f.dir, "count"))
	if err != nil {
		return 0
	}
	var n int
	_, err = fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &n)
	require.NoError(f.t, err)
	return n
}
