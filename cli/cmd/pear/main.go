// Command pear runs the pear-* skills in order and stops at the human gates.
package main

import (
	"os"

	"github.com/pereira-a/pear-asdlc/cli/internal/command"
)

func main() {
	// Cobra prints the error to stderr.
	if err := command.NewRoot().Execute(); err != nil {
		os.Exit(1)
	}
}
