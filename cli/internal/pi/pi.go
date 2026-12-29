// Package pi starts pi sessions and reads their events.
package pi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
)

// Session holds what pear gives to one pi process.
type Session struct {
	Dir       string // project root where pi starts
	Model     string
	SessionID string // ID of the session to continue; empty starts a new session
	Prompt    string
	LogPath   string                  // file for the event stream; empty writes no log
	Activity  func(activity.Activity) // receives each activity; nil reports nothing
}

// Skills returns the skill names that pi lists in the project root.
func Skills(ctx context.Context, dir string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "pi", "--mode", "rpc", "--no-session")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(`{"id":"1","type":"get_commands"}` + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, commandError("pi get_commands", err, stderr.String())
	}
	return parseSkills(stdout.Bytes())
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
	for _, line := range strings.Split(string(data), "\n") {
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
			if c.Source == "skill" && strings.HasPrefix(c.Name, "skill:") {
				skills = append(skills, strings.TrimPrefix(c.Name, "skill:"))
			}
		}
		return skills, nil
	}
	return nil, errors.New("pi get_commands: no response in the output")
}

// Run runs one headless phase in JSON mode and returns the text of the last
// assistant message, together with any error. It fails when the stream does
// not settle with a stop.
func Run(ctx context.Context, s Session) (string, error) {
	var log io.Writer
	if s.LogPath != "" {
		file, err := openLog(s.LogPath)
		if err != nil {
			return "", err
		}
		defer func() { _ = file.Close() }()
		log = file
	}
	var reader *activityReader
	if s.Activity != nil {
		reader = newActivityReader(s.Dir, s.Activity)
	}
	events := newStreamWriter(log, reader)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	cmd := exec.CommandContext(ctx, "pi", runArgs(s)...)
	cmd.Dir = s.Dir
	cmd.Stdout = events
	var stderr strings.Builder
	cmd.Stderr = &stderr
	cmd.Cancel = func() error {
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = 10 * time.Second
	runErr := cmd.Run()
	if s.SessionID != "" && events.sessionID == "" && sessionMissing(stderr.String()) {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return events.text, fmt.Errorf("%w: %s", ErrSessionNotFound, msg)
		}
		return events.text, ErrSessionNotFound
	}
	if runErr != nil {
		return events.text, commandError("pi", runErr, stderr.String())
	}
	return events.result(stderr.String())
}

// runArgs returns the arguments of a headless pi session.
func runArgs(s Session) []string {
	args := []string{"--mode", "json", "--model", s.Model}
	if s.SessionID != "" {
		args = append(args, "--session", s.SessionID)
	}
	return append(args, s.Prompt)
}

// sessionMissing reports whether the stderr text says that pi cannot find the session.
func sessionMissing(stderr string) bool {
	return strings.Contains(stderr, "No session found matching") ||
		strings.Contains(stderr, "Session found in different project")
}

// Open runs pi in an interactive session in the project root and waits for it to exit.
func Open(ctx context.Context, s Session) error {
	// pi reacts to SIGINT itself. pear catches SIGINT and does nothing.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer func() {
		signal.Stop(sig)
		close(sig)
	}()
	go func() {
		for range sig {
		}
	}()

	cmd := exec.CommandContext(ctx, "pi", "--model", s.Model, s.Prompt)
	cmd.Dir = s.Dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return commandError("pi", err, "")
	}
	return nil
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

// commandError gives an error with the command name and the stderr text.
func commandError(name string, err error, stderr string) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("%s: %w: %s", name, err, msg)
	}
	return fmt.Errorf("%s: %w", name, err)
}
