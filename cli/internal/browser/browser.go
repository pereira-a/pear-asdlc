// Package browser opens a web link in the browser of the user.
package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
)

// messageError is an error with a fixed text.
type messageError string

func (e messageError) Error() string { return string(e) }

// ErrNoProgram is returned when no browser program is available.
var ErrNoProgram error = messageError("No browser program found. Copy the link.")

// ErrNotWeb is returned when a link is not an http or https address.
var ErrNotWeb error = messageError("The link is not a web address.")

// Open opens an http or https link in the browser of the user.
func Open(ctx context.Context, link string) error {
	parsed, err := url.Parse(link)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ErrNotWeb
	}
	program := "xdg-open"
	if runtime.GOOS == "darwin" {
		program = "open"
	}
	path, err := exec.LookPath(program)
	if err != nil {
		return ErrNoProgram
	}
	cmd := exec.CommandContext(ctx, path, link)
	if err := cmd.Run(); err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() == 3 {
			return ErrNoProgram
		}
		return fmt.Errorf("browser: %w", err)
	}
	return nil
}
