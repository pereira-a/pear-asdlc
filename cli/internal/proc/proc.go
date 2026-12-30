// Package proc builds errors for failed child processes.
package proc

import (
	"errors"
	"fmt"
	"strings"
)

// CommandError gives an error with the command name, the cause and the stderr text.
// With a nil cause, the error has only the name and the stderr text.
func CommandError(name string, cause error, stderr string) error {
	msg := strings.TrimSpace(stderr)
	switch {
	case msg != "" && cause != nil:
		return fmt.Errorf("%s: %w: %s", name, cause, msg)
	case msg != "":
		return fmt.Errorf("%s: %s", name, msg)
	case cause != nil:
		return fmt.Errorf("%s: %w", name, cause)
	default:
		return errors.New(name)
	}
}
