package command_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/command"
)

func TestRootWithoutArgumentsPrintsUsage(t *testing.T) {
	stdout, stderr, err := run(t)

	require.NoError(t, err)
	assert.Contains(t, stdout, "Usage:\n  pear")
	assert.Contains(t, stdout, "Without arguments, pear opens the list of tasks in a terminal.")
	assert.Empty(t, stderr)
}

func TestRootRejectsUnknownArgument(t *testing.T) {
	stdout, stderr, err := run(t, "unknown")

	require.Error(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, `unknown command "unknown"`)
}

// run executes pear with args and returns what it wrote.
func run(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	var out, errOut bytes.Buffer
	root := command.NewRoot()
	// Cobra reads os.Args when the arguments are nil.
	root.SetArgs(append([]string{}, args...))
	root.SetOut(&out)
	root.SetErr(&errOut)
	err = root.Execute()

	return out.String(), errOut.String(), err
}

func TestOpenTasksFromSubfolder(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".git"), 0o755))
	for _, id := range []string{"task-a", "task-b", "task-c"} {
		dir := filepath.Join(root, ".agents", "work", id)
		require.NoError(t, os.MkdirAll(dir, 0o755))
		content := fmt.Sprintf("---\ntask_id: %s\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\nblocking_questions: 0\ntask_title: \"Task %s\"\n---\n", id, id)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "ingest.md"), []byte(content), 0o644))
	}
	sub := filepath.Join(root, "sub", "folder")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	t.Chdir(sub)

	inReader, inWriter := io.Pipe()
	defer func() { _ = inReader.Close() }()
	defer func() { _ = inWriter.Close() }()
	var out lockedBuffer
	done := make(chan error, 1)
	go func() {
		done <- command.OpenTasks(context.Background(), inReader, &out, tea.WithWindowSize(80, 24))
	}()
	require.Eventually(t, func() bool {
		text := out.String()
		return strings.Contains(text, "task-a") &&
			strings.Contains(text, "task-b") &&
			strings.Contains(text, "task-c")
	}, 2*time.Second, 10*time.Millisecond)
	_, err := io.WriteString(inWriter, "q")
	require.NoError(t, err)
	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(5 * time.Second):
		t.Fatal("task list did not quit")
	}
}

func TestOpenTasksOutsideRepository(t *testing.T) {
	t.Chdir(t.TempDir())
	var out bytes.Buffer

	err := command.OpenTasks(context.Background(), strings.NewReader("q"), &out)

	require.Error(t, err)
	assert.Empty(t, out.String())
	assert.NotContains(t, err.Error(), "\n")
	assert.Contains(t, err.Error(), ".git")
}
