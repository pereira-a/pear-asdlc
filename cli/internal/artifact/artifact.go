// Package artifact reads and validates the frontmatter of the task artifacts.
package artifact

import (
	"fmt"
	"slices"
)

// Phase names one phase of the pipeline.
type Phase string

// The phases of the pipeline, in order.
const (
	PhaseIngest    Phase = "ingest"
	PhaseResearch  Phase = "research"
	PhasePlan      Phase = "plan"
	PhaseImplement Phase = "implement"
	PhaseVerify    Phase = "verify"
	PhasePR        Phase = "pr"
)

// File returns the artifact file name of the phase.
func (p Phase) File() string {
	return string(p) + ".md"
}

// phases lists the phases in pipeline order. Nothing changes it.
var phases = []Phase{
	PhaseIngest, PhaseResearch, PhasePlan,
	PhaseImplement, PhaseVerify, PhasePR,
}

// Phases returns the six phases in pipeline order.
func Phases() []Phase {
	return slices.Clone(phases)
}

// ParsePhase returns the phase with the given name.
func ParsePhase(name string) (Phase, error) {
	if phase := Phase(name); slices.Contains(phases, phase) {
		return phase, nil
	}
	return "", fmt.Errorf("unknown phase %q, want %s", name, joinOptions(phases))
}

// Status is the lifecycle status of an artifact.
type Status string

// The status values of the artifacts.
const (
	StatusDraft      Status = "draft"
	StatusInProgress Status = "in_progress"
	StatusComplete   Status = "complete"
	StatusFailed     Status = "failed"
	StatusPrepared   Status = "prepared"
)

// Gate is the gate result of an artifact.
type Gate string

// The gate values of the artifacts.
const (
	GatePass   Gate = "pass"
	GateBlock  Gate = "block"
	GateFail   Gate = "fail"
	GateNotRun Gate = "not_run"
)

// Review is the review state of a plan.
type Review string

// The review values of a plan.
const (
	ReviewPending  Review = "pending"
	ReviewApproved Review = "approved"
)

// Verdict is the verdict of a verification.
type Verdict string

// The verdict values of a verification.
const (
	VerdictGo      Verdict = "GO"
	VerdictNoGo    Verdict = "NO_GO"
	VerdictSkipped Verdict = "SKIPPED"
)

// Ingest holds the fields of ingest.md.
type Ingest struct {
	Version           int
	Source            string
	Status            Status
	Gate              Gate
	BlockingQuestions int
}

// Research holds the fields of research.md.
type Research struct {
	Version                 int
	BasedOnIngest           int
	Status                  Status
	Gate                    Gate
	BlockingQuestions       int
	ContradictedAssumptions int
}

// Plan holds the fields of plan.md.
type Plan struct {
	Version            int
	BasedOnIngest      int
	BasedOnResearch    int
	Status             Status
	Review             Review
	DecisionsForReview int
}

// Implement holds the fields of implement.md.
type Implement struct {
	Version     int
	BasedOnPlan int
	Status      Status
	Gate        Gate
	Branch      string
	BaseCommit  string
	BaseBranch  string
	Commits     []string
	StepsTotal  int
	StepsDone   int
}

// Verify holds the fields of verify.md.
type Verify struct {
	Version          int
	BasedOnPlan      int
	BasedOnImplement int
	Status           Status
	Verdict          Verdict
	ReturnsTo        Phase
	Blockers         int
	NoGoCount        int // 0 unless the verdict is NO_GO
	VerifiedCommit   string
}

// PR holds the fields of pr.md.
type PR struct {
	Version       int
	BasedOnVerify int
	Status        Status
	URL           string
	Review        Review
	Approval      string
	HeadCommit    string
	Base          string
	Head          string
	State         string
	Failure       string
	Title         string
	Description   string
	Digest        string
	Labels        []string
	Reviewers     []string
}

// Task holds the artifacts of one task. A nil artifact does not exist on disk.
type Task struct {
	ID          string
	Ingest      *Ingest
	Research    *Research
	Plan        *Plan
	Implement   *Implement
	Verify      *Verify
	PR          *PR
	Documents   Documents // the files that the typed structs were built from
	SpecChanged bool      // true when spec.md differs from the task spec
}
