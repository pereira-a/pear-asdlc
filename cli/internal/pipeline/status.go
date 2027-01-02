// Package pipeline decides the state of a task and its next action.
package pipeline

import "github.com/pereira-a/pear-asdlc/cli/internal/artifact"

// State is the state of one phase.
type State string

// The states of a phase.
const (
	StateNotStarted  State = "not started"
	StateRunning     State = "running"
	StateOutOfDate   State = "out of date"
	StateInProgress  State = "in progress"
	StateBlocked     State = "blocked"
	StateNeedsReview State = "needs review"
	StateFailed      State = "failed"
	StateSkipped     State = "skipped"
	StateApproved    State = "approved"
	StateDone        State = "done"
)

// ActionKind tells who can do the next action.
type ActionKind string

// The kinds of the next action.
const (
	ActionRun  ActionKind = "run"  // an agent can do it
	ActionAsk  ActionKind = "ask"  // the user must act
	ActionOpen ActionKind = "open" // pear starts the open run
	ActionDone ActionKind = "done" // nothing is left
)

// PhaseStatus is the state of one phase.
type PhaseStatus struct {
	Phase   artifact.Phase
	Version int // 0 when the artifact does not exist
	State   State
	Reason  string
}

// Action is the next action of a task.
type Action struct {
	Kind    ActionKind
	Phase   artifact.Phase
	Gate    GateKind // set when Kind is ActionAsk
	Retry   bool     // true for the run of implement after a NO_GO
	Summary string
	Reason  string
}

// Status is the state of a task.
type Status struct {
	Phases []PhaseStatus // always six, in pipeline order
	Next   Action
}
