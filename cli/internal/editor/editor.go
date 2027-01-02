// Package editor starts the editor of the user.
package editor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
)

// noEditor is the error text when no editor is available.
const noEditor = "no editor is available: install nvim, or set $VISUAL or $EDITOR to a command in your PATH"

// Command returns the editor command for path without its streams.
func Command(ctx context.Context, path string) (*exec.Cmd, error) {
	program, args, ok := findEditor()
	if !ok {
		return nil, errors.New(noEditor)
	}
	return exec.CommandContext(ctx, program, append(args, path)...), nil
}

// Open runs the editor of the user on path and waits until the editor closes.
func Open(ctx context.Context, path string) error {
	cmd, err := Command(ctx, path)
	if err != nil {
		return err
	}

	// The editor reacts to SIGINT itself. pear catches SIGINT and does nothing.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor: %w", err)
	}
	return nil
}

// findEditor returns the first editor that exists in PATH.
func findEditor() (program string, args []string, ok bool) {
	if path, err := exec.LookPath("nvim"); err == nil {
		return path, nil, true
	}
	for _, variable := range []string{"VISUAL", "EDITOR"} {
		fields := strings.Fields(os.Getenv(variable))
		if len(fields) == 0 {
			continue
		}
		path, err := exec.LookPath(fields[0])
		if err != nil {
			continue
		}
		return path, fields[1:], true
	}
	return "", nil, false
}
