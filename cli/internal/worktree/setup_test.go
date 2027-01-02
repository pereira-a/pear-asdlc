package worktree

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/config"
)

func TestSetupCommand(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\n", "#!/bin/sh\n")
	script := `#!/bin/sh
echo "out $1"
echo "err $2" >&2
pwd > where.txt
if [ "$3" = "fd3" ]; then
  if [ -e /proc/self/fd/3 ]; then readlink /proc/self/fd/3 > fd3.txt; fi
fi
if [ "$3" = "fail" ]; then
  i=1
  while [ $i -le 15 ]; do echo "line $i"; i=$((i + 1)); done
  exit 7
fi
`
	writeExecutable(t, root, "setup.sh", script)
	runGit(t, root, "add", "setup.sh")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	lockPath := filepath.Join(t.TempDir(), "run.lock")
	lock, err := os.Create(lockPath)
	require.NoError(t, err)
	defer func() { _ = lock.Close() }()

	folder, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9", LockFile: lock,
		Worktree: config.Worktree{Setup: []string{"./setup.sh", "one two", `"quo ted"`, "fd3"}},
	})

	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(folder, "where.txt"))
	require.NoError(t, err)
	assert.Equal(t, folder+"\n", string(data))
	fd3, err := os.ReadFile(filepath.Join(folder, "fd3.txt"))
	require.NoError(t, err)
	assert.Equal(t, lockPath, strings.TrimSpace(string(fd3)))
	info, ok, err := Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.False(t, info.ReadyAt.IsZero())
	logs, err := filepath.Glob(filepath.Join(taskDir, "logs", "setup-*.log"))
	require.NoError(t, err)
	require.Len(t, logs, 1)
	logData, err := os.ReadFile(logs[0])
	require.NoError(t, err)
	assert.Contains(t, string(logData), "out one two\n")
	assert.Contains(t, string(logData), "err \"quo ted\"\n")
}

func TestSetupFailureAndRetry(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\n", "#!/bin/sh\n")
	script := `#!/bin/sh
if [ "$1" = "fail" ]; then
  i=1
  while [ $i -le 15 ]; do echo "line $i"; i=$((i + 1)); done
  exit 7
fi
echo ok > setup-ok.txt
`
	writeExecutable(t, root, "setup.sh", script)
	runGit(t, root, "add", "setup.sh")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	_, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Setup: []string{"./setup.sh", "fail"}},
	})

	require.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, "setup command:")
	assert.Contains(t, msg, "./setup.sh fail")
	assert.Contains(t, msg, "exit code 7")
	assert.Contains(t, msg, "line 15")
	assert.Contains(t, msg, "line 6")
	assert.NotContains(t, msg, "line 5")
	logs, err := filepath.Glob(filepath.Join(taskDir, "logs", "setup-*.log"))
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Contains(t, msg, logs[0])
	info, ok, err := Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, info.ReadyAt.IsZero())

	folder, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Setup: []string{"./setup.sh", "ok"}},
	})

	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(folder, "setup-ok.txt"))
	require.NoError(t, err)
	assert.Equal(t, "ok\n", string(data))
	info, ok, err = Read(taskDir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.False(t, info.ReadyAt.IsZero())
}

func TestSetupNoticesPythonEnvironmentOnlyWithoutSetup(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\n.venv/\n", "#!/bin/sh\n")
	writeFileMode(t, filepath.Join(root, ".venv", "pyvenv.cfg"), "home = /usr/bin\n", 0o644)
	writeExecutable(t, root, "setup.sh", "#!/bin/sh\nexit 0\n")
	runGit(t, root, "add", "setup.sh")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var notices []string

	_, err := Ensure(context.Background(), Options{
		Root: root, Dir: taskDir, TaskID: "M9",
		Worktree: config.Worktree{Setup: []string{"./setup.sh"}},
		Notice:   func(lines ...string) { notices = append(notices, lines...) },
	})

	require.NoError(t, err)
	require.Len(t, notices, 1)
	assert.True(t, strings.HasPrefix(notices[0], "pear makes a worktree for M9 in "))
}

func TestSetupStopsWithContext(t *testing.T) {
	root := newCopyProject(t, ".agents/work/\n", "#!/bin/sh\n")
	writeExecutable(t, root, "setup.sh", "#!/bin/sh\ntrap 'exit 0' TERM\necho started > started.txt\nwhile true; do sleep 0.05; done\n")
	runGit(t, root, "add", "setup.sh")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "commit", "-m", "setup")
	taskDir := makeTask(t, root, "M9")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	target, err := Dir(root, "M9")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := Ensure(ctx, Options{
			Root: root, Dir: taskDir, TaskID: "M9",
			Worktree: config.Worktree{Setup: []string{"./setup.sh"}},
		})
		done <- err
	}()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(target, "started.txt"))
		return err == nil
	}, 3*time.Second, 10*time.Millisecond)
	cancel()
	select {
	case err := <-done:
		require.Error(t, err)
		assert.Contains(t, err.Error(), "setup command")
		assert.Less(t, time.Since(start), 5*time.Second)
	case <-time.After(5 * time.Second):
		t.Fatal("setup did not stop with the context")
	}
}
