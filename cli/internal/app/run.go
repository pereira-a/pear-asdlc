package app

import (
	"fmt"

	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

// RunLine returns the text of the running session for pear status. It returns
// false when no agent works on the task.
func (a *App) RunLine() (string, bool, error) {
	held, err := runstate.Held(a.runner.Dir)
	if err != nil {
		return "", false, err
	}
	if !held {
		return "", false, nil
	}
	state, exists, err := runstate.Read(a.runner.Dir)
	if err != nil {
		exists = false
	}
	if exists && !state.EndedAt.IsZero() {
		return "", false, nil
	}
	if !exists {
		return "unknown phase", true, nil
	}
	phase := state.Phase
	if phase == "" {
		phase = "starting"
	}
	if state.StartedAt.IsZero() {
		return phase, true, nil
	}
	return fmt.Sprintf("%s, since %s", phase, run.FormatTime(state.StartedAt)), true, nil
}
