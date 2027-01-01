package run

import (
	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
)

// Progress receives what happens while pear runs the phases of a task.
type Progress interface {
	// PhaseStarted comes before each pi session.
	PhaseStarted(phase artifact.Phase, model, note string)
	// Activity comes only between PhaseStarted and SessionEnded. It runs in another goroutine.
	Activity(a activity.Activity)
	// SessionEnded comes when pi stopped, before pear checks the result.
	SessionEnded()
	// PhaseFinished comes after SessionEnded when the result is valid.
	PhaseFinished(phase artifact.Phase, message string)
	// PhaseFailed comes after SessionEnded, one time for each PhaseError.
	PhaseFailed(err *PhaseError)
	// Retry comes before implement runs again after a NO_GO.
	Retry(view gateview.View)
	// Notice gives lines of pear text.
	Notice(lines ...string)
	// Err returns the first error of the receiver. After an error, no new phase starts.
	Err() error
}
