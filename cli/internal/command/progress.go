package command

import (
	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// progress prints the events of one run through the terminal printer.
type progress struct {
	ui    *ui.Printer
	phase *ui.Phase
}

// PhaseStarted prints the start of one phase.
func (p *progress) PhaseStarted(phase artifact.Phase, model, note string) {
	p.phase = p.ui.StartPhase(string(phase), model, note)
}

// Activity adds one activity to the live area.
func (p *progress) Activity(a activity.Activity) {
	p.phase.Activity(a)
}

// SessionEnded stops the live area.
func (p *progress) SessionEnded() {
	p.phase.Stop()
}

// PhaseFinished prints the finished phase and its message.
func (p *progress) PhaseFinished(_ artifact.Phase, message string) {
	p.phase.Done(message)
}

// PhaseFailed prints the failed phase and its error.
func (p *progress) PhaseFailed(err *run.PhaseError) {
	p.phase.Fail(err.Cause.Error(), err.LogPath, err.LastMessage)
}

// Retry shows the view that comes before a retry run.
func (p *progress) Retry(view gateview.View) {
	p.ui.View(view)
}

// Notice prints lines of pear text.
func (p *progress) Notice(lines ...string) {
	p.ui.Info(lines...)
}

// Err returns the first write error of the printer.
func (p *progress) Err() error {
	return p.ui.Err()
}
