package pipeline

import (
	"fmt"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
)

// repeatedNoGoSummary is the summary shown for a repeated NO_GO.
const repeatedNoGoSummary = "decide how to continue after the repeated NO_GO\n" +
	"  - send it back: run pear-implement with your feedback\n" +
	"  - fix it yourself: commit the fix, then run pear-verify\n" +
	"  - overrule: ask pear-verify to record a skip\n" +
	"  - change the task: edit the task spec, then run pear-ingest"

// inputRef is one input artifact of a phase.
type inputRef struct {
	file    string
	exists  bool
	version int
	state   State
	basedOn int
}

// phaseResult is the result of evaluating one phase.
type phaseResult struct {
	version int
	state   State
	action  Action
}

// evaluateEnv holds the task and the results of the phases already evaluated.
type evaluateEnv struct {
	task      artifact.Task
	branchTip string
	states    map[artifact.Phase]State
	versions  map[artifact.Phase]int
}

// Evaluate gets the tip commit of the task branch, or "" when the branch does not exist.
func Evaluate(task artifact.Task, branchTip string) Status {
	env := evaluateEnv{
		task:      task,
		branchTip: branchTip,
		states:    map[artifact.Phase]State{},
		versions:  phaseVersions(task),
	}
	phases := make([]PhaseStatus, 0, len(artifact.Phases()))
	var next Action

	record := func(phase artifact.Phase, r phaseResult) {
		env.states[phase] = r.state
		phases = append(phases, PhaseStatus{Phase: phase, Version: r.version, State: r.state, Reason: r.action.Reason})
		if next.Kind == "" && r.state != StateDone && r.state != StateSkipped {
			next = r.action
		}
	}

	record(artifact.PhaseIngest, env.evaluateIngest())
	record(artifact.PhaseResearch, env.evaluateResearch())
	record(artifact.PhasePlan, env.evaluatePlan())
	record(artifact.PhaseImplement, env.evaluateImplement())
	record(artifact.PhaseVerify, env.evaluateVerify())
	record(artifact.PhasePR, env.evaluatePR())

	if next.Kind == "" {
		next = Action{
			Kind: ActionDone, Phase: artifact.PhasePR,
			Summary: "nothing, the task is done",
			Reason:  fmt.Sprintf("the pull request is open: %s", task.PR.URL),
		}
	}
	return Status{Phases: phases, Next: next}
}

// phaseVersions returns the version of each artifact that exists, and 0 for the others.
func phaseVersions(task artifact.Task) map[artifact.Phase]int {
	versions := make(map[artifact.Phase]int, len(artifact.Phases()))
	if task.Ingest != nil {
		versions[artifact.PhaseIngest] = task.Ingest.Version
	}
	if task.Research != nil {
		versions[artifact.PhaseResearch] = task.Research.Version
	}
	if task.Plan != nil {
		versions[artifact.PhasePlan] = task.Plan.Version
	}
	if task.Implement != nil {
		versions[artifact.PhaseImplement] = task.Implement.Version
	}
	if task.Verify != nil {
		versions[artifact.PhaseVerify] = task.Verify.Version
	}
	if task.PR != nil {
		versions[artifact.PhasePR] = task.PR.Version
	}
	return versions
}

// evaluateIngest returns the state of ingest.
func (e evaluateEnv) evaluateIngest() phaseResult {
	ingest := e.task.Ingest
	version := e.versions[artifact.PhaseIngest]
	switch {
	case ingest == nil:
		return phaseResult{state: StateNotStarted, action: runAction(artifact.PhaseIngest, "ingest.md does not exist")}
	case e.task.SpecChanged:
		return phaseResult{version: version, state: StateOutOfDate,
			action: runAction(artifact.PhaseIngest, "the task spec differs from spec.md")}
	case isOpen(ingest.Status):
		return phaseResult{version: version, state: StateInProgress,
			action: runAction(artifact.PhaseIngest, "ingest.md is not complete")}
	case ingest.Gate == artifact.GateBlock:
		return phaseResult{version: version, state: StateBlocked, action: Action{
			Kind: ActionAsk, Phase: artifact.PhaseIngest, Gate: GateQuestions,
			Summary: "answer the questions in ingest.md, then run pear-ingest",
			Reason:  fmt.Sprintf("%d blocking questions", ingest.BlockingQuestions),
		}}
	default:
		return phaseResult{version: version, state: StateDone}
	}
}

// evaluateResearch returns the state of research.
func (e evaluateEnv) evaluateResearch() phaseResult {
	r := e.task.Research
	version := e.versions[artifact.PhaseResearch]
	if r == nil {
		return phaseResult{state: StateNotStarted, action: runAction(artifact.PhaseResearch, "research.md does not exist")}
	}
	reason, out := outOfDateReason("research.md", []inputRef{e.input(artifact.PhaseIngest, r.BasedOnIngest)})
	switch {
	case out:
		return phaseResult{version: version, state: StateOutOfDate, action: runAction(artifact.PhaseResearch, reason)}
	case isOpen(r.Status):
		return phaseResult{version: version, state: StateInProgress,
			action: runAction(artifact.PhaseResearch, "research.md is not complete")}
	case r.Gate == artifact.GateBlock:
		return phaseResult{version: version, state: StateBlocked, action: Action{
			Kind: ActionAsk, Phase: artifact.PhaseResearch, Gate: GateQuestions,
			Summary: "answer the questions in research.md, then run pear-research",
			Reason: fmt.Sprintf("%d blocking questions, %d contradicted assumptions",
				r.BlockingQuestions, r.ContradictedAssumptions),
		}}
	default:
		return phaseResult{version: version, state: StateDone}
	}
}

// evaluatePlan returns the state of plan.
func (e evaluateEnv) evaluatePlan() phaseResult {
	p := e.task.Plan
	version := e.versions[artifact.PhasePlan]
	if p == nil {
		return phaseResult{state: StateNotStarted, action: runAction(artifact.PhasePlan, "plan.md does not exist")}
	}
	reason, out := outOfDateReason("plan.md", []inputRef{
		e.input(artifact.PhaseIngest, p.BasedOnIngest),
		e.input(artifact.PhaseResearch, p.BasedOnResearch),
	})
	switch {
	case out:
		return phaseResult{version: version, state: StateOutOfDate, action: runAction(artifact.PhasePlan, reason)}
	case isOpen(p.Status):
		return phaseResult{version: version, state: StateInProgress,
			action: runAction(artifact.PhasePlan, "plan.md is not complete")}
	case p.Review == artifact.ReviewPending:
		return phaseResult{version: version, state: StateNeedsReview, action: Action{
			Kind: ActionAsk, Phase: artifact.PhasePlan, Gate: GatePlanReview,
			Summary: "review plan.md, then approve it or give feedback with pear-plan",
			Reason: fmt.Sprintf("plan.md version %d waits for approval, with %d decisions for review",
				p.Version, p.DecisionsForReview),
		}}
	default:
		return phaseResult{version: version, state: StateDone}
	}
}

// evaluateImplement returns the state of implement.
func (e evaluateEnv) evaluateImplement() phaseResult {
	impl := e.task.Implement
	version := e.versions[artifact.PhaseImplement]
	if impl == nil {
		return phaseResult{state: StateNotStarted, action: runAction(artifact.PhaseImplement, "implement.md does not exist")}
	}
	reason, out := outOfDateReason("implement.md", []inputRef{e.input(artifact.PhasePlan, impl.BasedOnPlan)})
	switch {
	case out:
		return phaseResult{version: version, state: StateOutOfDate, action: runAction(artifact.PhaseImplement, reason)}
	case isOpen(impl.Status):
		return phaseResult{version: version, state: StateInProgress,
			action: runAction(artifact.PhaseImplement, "implement.md is not complete")}
	case impl.Status == artifact.StatusFailed || impl.Gate != artifact.GatePass:
		return phaseResult{version: version, state: StateFailed, action: Action{
			Kind: ActionAsk, Phase: artifact.PhaseImplement, Gate: GateFailed,
			Summary: "read implement.md and decide how to continue",
			Reason: fmt.Sprintf("implement has status %s and gate %s, with %d of %d steps done",
				impl.Status, impl.Gate, impl.StepsDone, impl.StepsTotal),
		}}
	default:
		return phaseResult{version: version, state: StateDone}
	}
}

// evaluateVerify returns the state of verify.
func (e evaluateEnv) evaluateVerify() phaseResult {
	v := e.task.Verify
	if v == nil {
		return phaseResult{state: StateNotStarted, action: runAction(artifact.PhaseVerify, "verify.md does not exist")}
	}
	reason, out := outOfDateReason("verify.md", []inputRef{
		e.input(artifact.PhasePlan, v.BasedOnPlan),
		e.input(artifact.PhaseImplement, v.BasedOnImplement),
	})
	switch {
	case out:
		return phaseResult{version: v.Version, state: StateOutOfDate, action: runAction(artifact.PhaseVerify, reason)}
	case isOpen(v.Status):
		return phaseResult{version: v.Version, state: StateInProgress,
			action: runAction(artifact.PhaseVerify, "verify.md is not complete")}
	default:
		return e.evaluateVerifyVerdict()
	}
}

// evaluateVerifyVerdict returns the state of a complete verify artifact.
func (e evaluateEnv) evaluateVerifyVerdict() phaseResult {
	v := e.task.Verify
	switch v.Verdict {
	case artifact.VerdictNoGo:
		if v.ReturnsTo != artifact.PhaseImplement {
			return phaseResult{version: v.Version, state: StateFailed, action: Action{
				Kind: ActionAsk, Phase: v.ReturnsTo, Gate: GateNoGo,
				Summary: fmt.Sprintf("read the blockers in verify.md, then run pear-%s with your feedback", v.ReturnsTo),
				Reason:  fmt.Sprintf("verify gave NO_GO with %d blockers that return to %s", v.Blockers, v.ReturnsTo),
			}}
		}
		if v.NoGoCount >= 2 {
			return phaseResult{version: v.Version, state: StateFailed, action: Action{
				Kind: ActionAsk, Phase: artifact.PhaseVerify, Gate: GateRepeatedNoGo,
				Summary: repeatedNoGoSummary,
				Reason: fmt.Sprintf("verify gave NO_GO %d times in a row for plan version %d, now with %d blockers",
					v.NoGoCount, v.BasedOnPlan, v.Blockers),
			}}
		}
		return phaseResult{version: v.Version, state: StateFailed, action: Action{
			Kind: ActionRun, Phase: artifact.PhaseImplement, Retry: true,
			Summary: "run pear-implement with the blockers in verify.md as feedback",
			Reason:  fmt.Sprintf("verify gave NO_GO with %d blockers", v.Blockers),
		}}
	case artifact.VerdictGo:
		return e.evaluateVerifyGo()
	case artifact.VerdictSkipped:
		return phaseResult{version: v.Version, state: StateSkipped}
	default:
		return phaseResult{version: v.Version, state: StateDone}
	}
}

// evaluateVerifyGo returns the state of verify when the verdict is GO.
func (e evaluateEnv) evaluateVerifyGo() phaseResult {
	v := e.task.Verify
	if prCurrent(e.task, e.branchTip) {
		return phaseResult{version: v.Version, state: StateDone}
	}
	branch := ""
	if e.task.Implement != nil {
		branch = e.task.Implement.Branch
	}
	if e.branchTip == "" {
		return phaseResult{version: v.Version, state: StateOutOfDate, action: Action{
			Kind: ActionAsk, Phase: artifact.PhaseVerify, Gate: GateBranchMissing,
			Summary: fmt.Sprintf("restore the branch %s, or correct implement.md", branch),
			Reason:  fmt.Sprintf("the branch %s in implement.md does not exist", branch),
		}}
	}
	if !strings.HasPrefix(e.branchTip, v.VerifiedCommit) {
		return phaseResult{version: v.Version, state: StateOutOfDate, action: Action{
			Kind: ActionAsk, Phase: artifact.PhaseVerify, Gate: GateFinalReview,
			Summary: "review the new commits, then run pear-verify",
			Reason: fmt.Sprintf("the branch %s is at %s, but verify checked %s",
				branch, git.ShortHash(e.branchTip), v.VerifiedCommit),
		}}
	}
	return phaseResult{version: v.Version, state: StateDone}
}

// evaluatePR returns the state of pr.
func (e evaluateEnv) evaluatePR() phaseResult {
	pr := e.task.PR
	version := e.versions[artifact.PhasePR]
	if pr == nil {
		verdict := ""
		if e.task.Verify != nil {
			verdict = string(e.task.Verify.Verdict)
		}
		return phaseResult{state: StateNotStarted, action: Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateFinalReview,
			Summary: "review the change, then run pear-pr",
			Reason:  fmt.Sprintf("verify gave %s, and there is no pull request", verdict),
		}}
	}
	if e.task.Verify == nil || e.states[artifact.PhaseVerify] == StateOutOfDate {
		reason := "verify.md is out of date"
		if e.task.Verify == nil {
			reason = "verify.md does not exist"
		}
		return phaseResult{version: version, state: StateOutOfDate, action: Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateFinalReview,
			Summary: "review the change, then update the pull request",
			Reason:  reason,
		}}
	}
	if pr.BasedOnVerify < e.task.Verify.Version {
		return phaseResult{version: version, state: StateOutOfDate, action: Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateFinalReview,
			Summary: "review the change, then update the pull request",
			Reason: fmt.Sprintf("pr.md is based on verify version %d, but verify.md is at version %d",
				pr.BasedOnVerify, e.task.Verify.Version),
		}}
	}
	if pr.Status == artifact.StatusComplete {
		return phaseResult{version: version, state: StateDone}
	}
	if pr.Status == artifact.StatusFailed && pr.HeadCommit == "" {
		return phaseResult{version: version, state: StateFailed, action: Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GatePRFailed,
			Summary: "read pr.md, correct the problem, then run pear-pr",
			Reason:  "pr.md has status failed",
		}}
	}
	if pr.HeadCommit != e.branchTip {
		reason := fmt.Sprintf("the branch %s does not exist", pr.Head)
		if e.branchTip != "" {
			reason = fmt.Sprintf("the branch %s is at %s, but pr.md is for %s",
				pr.Head, git.ShortHash(e.branchTip), git.ShortHash(pr.HeadCommit))
		}
		return phaseResult{version: version, state: StateOutOfDate, action: Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateFinalReview,
			Summary: "review the change, then prepare the pull request again",
			Reason:  reason,
		}}
	}
	if !pr.Approved() {
		return phaseResult{version: version, state: StateNeedsReview, action: Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GatePRReview,
			Summary: "review the pull request, then approve it or give feedback with pear-pr",
			Reason:  fmt.Sprintf("pr.md version %d is prepared and waits for your approval", pr.Version),
		}}
	}
	if pr.Status == artifact.StatusFailed {
		return phaseResult{version: version, state: StateFailed, action: Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateOpenFailed,
			Summary: "read the failure, then try again or give feedback",
			Reason:  fmt.Sprintf("the pull request is not open: %s", pr.Failure),
		}}
	}
	if pr.Status == artifact.StatusPrepared {
		return phaseResult{version: version, state: StateApproved, action: Action{
			Kind: ActionOpen, Phase: artifact.PhasePR,
			Summary: "run pear-pr to push the branch and open the pull request",
			Reason:  fmt.Sprintf("you approved pr.md version %d, but the pull request is not open", pr.Version),
		}}
	}
	return phaseResult{version: version, state: StateDone}
}

// input returns the inputRef of an earlier phase for outOfDateReason.
func (e evaluateEnv) input(phase artifact.Phase, basedOn int) inputRef {
	return inputRef{
		file:    phase.File(),
		exists:  e.exists(phase),
		version: e.versions[phase],
		state:   e.states[phase],
		basedOn: basedOn,
	}
}

// exists reports whether the artifact of a phase exists.
func (e evaluateEnv) exists(phase artifact.Phase) bool {
	switch phase {
	case artifact.PhaseIngest:
		return e.task.Ingest != nil
	case artifact.PhaseResearch:
		return e.task.Research != nil
	case artifact.PhasePlan:
		return e.task.Plan != nil
	case artifact.PhaseImplement:
		return e.task.Implement != nil
	case artifact.PhaseVerify:
		return e.task.Verify != nil
	case artifact.PhasePR:
		return e.task.PR != nil
	default:
		return false
	}
}

// runAction gives the action to run a phase again.
func runAction(phase artifact.Phase, reason string) Action {
	return Action{
		Kind: ActionRun, Phase: phase,
		Summary: "run pear-" + string(phase),
		Reason:  reason,
	}
}

// outOfDateReason reports why a phase is out of date because of its inputs.
func outOfDateReason(phaseFile string, inputs []inputRef) (string, bool) {
	for _, in := range inputs {
		if !in.exists {
			return in.file + " does not exist", true
		}
		if in.basedOn < in.version {
			name := strings.TrimSuffix(in.file, ".md")
			return fmt.Sprintf("%s is based on %s version %d, but %s is at version %d",
				phaseFile, name, in.basedOn, in.file, in.version), true
		}
		if in.state == StateOutOfDate {
			return in.file + " is out of date", true
		}
	}
	return "", false
}

// prCurrent reports whether pr.md is current for the verify version and branch.
func prCurrent(task artifact.Task, branchTip string) bool {
	if task.PR == nil || task.Verify == nil || task.PR.BasedOnVerify != task.Verify.Version {
		return false
	}
	if task.PR.Status == artifact.StatusComplete {
		return true
	}
	return task.PR.HeadCommit != "" && task.PR.HeadCommit == branchTip
}

// isOpen reports whether a status is a work in progress.
func isOpen(status artifact.Status) bool {
	return status == artifact.StatusDraft || status == artifact.StatusInProgress
}
