package worktree

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// SetupError is the error of a failed setup command. The log path is always
// the last line of its text.
type SetupError struct {
	head    string
	logPath string
}

func (e *SetupError) Error() string { return e.head + "\nLog: " + e.logPath }

// withPrefix adds a step name at the start of the error text.
func (e *SetupError) withPrefix(prefix string) *SetupError {
	return &SetupError{head: prefix + e.head, logPath: e.logPath}
}

// WithHint adds a line before the log path.
func (e *SetupError) WithHint(hint string) *SetupError {
	return &SetupError{head: e.head + "\n" + hint, logPath: e.logPath}
}

// RunSetup runs the setup command of the project in target. Its output goes to
// a setup log in the logs folder of the task.
func RunSetup(ctx context.Context, opts Options, target string) error {
	if len(opts.Worktree.Setup) == 0 {
		return nil
	}
	logPath := filepath.Join(opts.Dir, "logs", "setup-"+time.Now().UTC().Format("20060102T150405.000Z")+".log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return fmt.Errorf("create setup log folder: %w", err)
	}
	file, err := os.Create(logPath)
	if err != nil {
		return fmt.Errorf("create setup log %s: %w", logPath, err)
	}
	cmd := exec.CommandContext(ctx, opts.Worktree.Setup[0], opts.Worktree.Setup[1:]...)
	cmd.Dir = target
	cmd.Stdout = file
	cmd.Stderr = file
	if opts.LockFile != nil {
		cmd.ExtraFiles = []*os.File{opts.LockFile}
	}
	configureCancel(cmd)
	runErr := cmd.Run()
	closeErr := file.Close()
	if runErr == nil && closeErr != nil {
		return fmt.Errorf("close setup log %s: %w", logPath, closeErr)
	}
	if runErr == nil {
		return nil
	}
	return setupFailure(opts.Worktree.Setup, logPath, runErr)
}

// configureCancel stops a child with SIGTERM, waits 10 seconds, then kills it.
func configureCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = 10 * time.Second
}

// setupFailure builds the error of a failed setup command with the command,
// its exit code, the last 10 lines of the log and the log path.
func setupFailure(args []string, logPath string, runErr error) error {
	command := strings.Join(args, " ")
	var b strings.Builder
	if exitErr, ok := errors.AsType[*exec.ExitError](runErr); ok {
		fmt.Fprintf(&b, "%s ended with exit code %d", command, exitErr.ExitCode())
	} else {
		fmt.Fprintf(&b, "%s: %s", command, runErr)
	}
	if lines := lastLines(logPath, 10); lines != "" {
		b.WriteString("\n" + lines)
	}
	return &SetupError{head: b.String(), logPath: logPath}
}

// lastLines returns the last n lines of the file at path.
func lastLines(path string, n int) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	reader := bufio.NewReader(file)
	lines := make([]string, 0, n)
	for {
		line, err := reader.ReadString('\n')
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if line != "" {
			if len(lines) == n {
				copy(lines, lines[1:])
				lines[n-1] = line
			} else {
				lines = append(lines, line)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ""
		}
	}
	return strings.Join(lines, "\n")
}
