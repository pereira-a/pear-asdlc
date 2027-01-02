// Package pi starts pi sessions and reads their events.
package pi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/proc"
)

// Session holds what pear gives to one pi process.
type Session struct {
	Dir          string // project root where pi starts
	Model        string
	SessionID    string // ID of the session to continue; empty starts a new session
	Prompt       string
	LogPath      string                  // file for the event stream; empty writes no log
	Activity     func(activity.Activity) // receives each activity; nil reports nothing
	LockFile     *os.File                // open task lock passed to pi, so that it keeps the lock if pear dies
	Started      func(pid int)           // called with the process number after pi starts
	LiveInterval time.Duration           // minimum time between live output writes; zero means one second
	SaveError    func(error)             // called once after the stream when another file could not be written
	TrustFolder  string                  // checkout folder for pi trust; empty disables the trust option
	Notice       func(string)            // called when the trust file cannot be read
}

// LogError is returned when pear cannot open the event log of a session.
type LogError struct{ Err error }

// Error returns the text of the error that stopped the log from opening.
func (e *LogError) Error() string { return e.Err.Error() }

// Unwrap returns the error that stopped the log from opening.
func (e *LogError) Unwrap() error { return e.Err }

// Skills returns the skill names that pi lists in the project root.
func Skills(ctx context.Context, dir string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "pi", "--mode", "rpc", "--no-session")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(`{"id":"1","type":"get_commands"}` + "\n")
	stdout, err := cmd.Output()
	if err != nil {
		stderr := ""
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = string(exitErr.Stderr)
		}
		return nil, proc.CommandError("pi get_commands", err, stderr)
	}
	return parseSkills(stdout)
}

// commandResponse is one record of the RPC response of get_commands.
type commandResponse struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Data    struct {
		Commands []struct {
			Name   string `json:"name"`
			Source string `json:"source"`
		} `json:"commands"`
	} `json:"data"`
}

// parseSkills returns the skill names of the get_commands response.
func parseSkills(data []byte) ([]string, error) {
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		var r commandResponse
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			continue
		}
		if r.Type != "response" || r.Command != "get_commands" {
			continue
		}
		if !r.Success {
			if r.Error != "" {
				return nil, fmt.Errorf("pi get_commands: %s", r.Error)
			}
			return nil, errors.New("pi get_commands: the response failed")
		}
		var skills []string
		for _, c := range r.Data.Commands {
			if name, ok := strings.CutPrefix(c.Name, "skill:"); ok && c.Source == "skill" {
				skills = append(skills, name)
			}
		}
		return skills, nil
	}
	return nil, errors.New("pi get_commands: no response in the output")
}

// Run runs one headless phase in JSON mode and returns the text of the last
// assistant message, together with any error. It fails when the stream does
// not settle with a stop. pi can exit with code 0 after a failed response, so
// the event stream decides the result.
func Run(ctx context.Context, s Session) (string, error) {
	var log io.Writer
	if s.LogPath != "" {
		file, err := openLog(s.LogPath)
		if err != nil {
			return "", &LogError{Err: err}
		}
		defer func() { _ = file.Close() }()
		log = file
	}
	var reader *activityReader
	if s.Activity != nil {
		reader = newActivityReader(s.Dir, s.Activity)
	}
	var live *liveWriter
	if s.LogPath != "" {
		live = newLiveWriter(livePath(s.LogPath), s.LiveInterval, nil)
	}
	events := newStreamWriter(log, reader, live)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	args := runArgs(s)
	if option := trustArg(s); option != "" {
		args = insertBeforePrompt(args, option)
	}
	cmd := exec.CommandContext(ctx, "pi", args...)
	cmd.Dir = s.Dir
	cmd.Env = reflogEnv()
	cmd.Stdout = events
	var stderr strings.Builder
	cmd.Stderr = &stderr
	cmd.Cancel = func() error {
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = 10 * time.Second
	if s.LockFile != nil {
		cmd.ExtraFiles = []*os.File{s.LockFile}
	}
	runErr := cmd.Start()
	if runErr == nil {
		if s.Started != nil && cmd.Process != nil {
			s.Started(cmd.Process.Pid)
		}
		runErr = cmd.Wait()
	}
	events.Close()
	if s.SaveError != nil {
		if err := events.saveError(); err != nil {
			s.SaveError(err)
		}
	}
	if s.SessionID != "" && events.sessionID == "" && sessionMissing(stderr.String()) {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return events.text, fmt.Errorf("%w: %s", ErrSessionNotFound, msg)
		}
		return events.text, ErrSessionNotFound
	}
	if runErr != nil {
		return events.text, proc.CommandError("pi", runErr, stderr.String())
	}
	if err := events.logError(); err != nil {
		return events.text, err
	}
	return events.result(stderr.String())
}

// livePath returns the path of the live tool output file for a log file.
func livePath(logPath string) string {
	return strings.TrimSuffix(logPath, ".jsonl") + ".live.json"
}

// reflogEnv returns the environment for pi with GIT_REFLOG_ACTION set, so
// that every git commit of the agent is marked in the reflog.
func reflogEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(item string) bool {
		return strings.HasPrefix(item, "GIT_REFLOG_ACTION=")
	})
	return append(env, "GIT_REFLOG_ACTION="+git.ReflogAction)
}

// runArgs returns the arguments of a headless pi session.
func runArgs(s Session) []string {
	args := []string{"--mode", "json", "--model", s.Model}
	if s.SessionID != "" {
		args = append(args, "--session", s.SessionID)
	}
	return append(args, s.Prompt)
}

// trustArg returns --approve or --no-approve when pi runs in a worktree and
// the checkout has a trust decision. A trust file that cannot be read adds no
// option and gives one notice.
func trustArg(s Session) string {
	if s.TrustFolder == "" || filepath.Clean(s.Dir) == filepath.Clean(s.TrustFolder) {
		return ""
	}
	option, err := ReadTrust(s.TrustFolder)
	if err != nil {
		if s.Notice != nil {
			s.Notice("pear could not read the pi trust file: " + err.Error())
		}
		return ""
	}
	return option
}

// insertBeforePrompt puts flags before the last argument, the prompt.
func insertBeforePrompt(args []string, flags ...string) []string {
	if len(args) == 0 {
		return flags
	}
	out := make([]string, 0, len(args)+len(flags))
	out = append(out, args[:len(args)-1]...)
	out = append(out, flags...)
	return append(out, args[len(args)-1])
}

// sessionMissing reports whether the stderr text says that pi cannot find the session.
func sessionMissing(stderr string) bool {
	return strings.Contains(stderr, "No session found matching") ||
		strings.Contains(stderr, "Session found in different project")
}

// openLog creates the log file and its folder.
func openLog(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create log folder for %s: %w", path, err)
	}
	file, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create log file %s: %w", path, err)
	}
	return file, nil
}
