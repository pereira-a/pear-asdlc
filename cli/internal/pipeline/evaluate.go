package pipeline

import (
	"fmt"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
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

// Evaluate gets the tip commit of the task branch, or "" when the branch does not exist.
func Evaluate(task artifact.Task, branchTip string) Status {
	states := map[artifact.Phase]State{}
	phases := make([]PhaseStatus, 0, 6)
	var next Action

	record := func(phase artifact.Phase, version int, state State, action Action) {
		states[phase] = state
		phases = append(phases, PhaseStatus{Phase: phase, Version: version, State: state, Reason: action.Reason})
		if next.Kind == "" && state != StateDone && state != StateSkipped {
			next = action
		}
	}

	ingestVersion := 0
	if task.Ingest != nil {
		ingestVersion = task.Ingest.Version
	}
	researchVersion := 0
	if task.Research != nil {
		researchVersion = task.Research.Version
	}
	planVersion := 0
	if task.Plan != nil {
		planVersion = task.Plan.Version
	}
	implementVersion := 0
	if task.Implement != nil {
		implementVersion = task.Implement.Version
	}

	// Ingest.
	if task.Ingest == nil {
		record(artifact.PhaseIngest, 0, StateNotStarted, runAction(artifact.PhaseIngest, "ingest.md does not exist"))
	} else if task.SpecChanged {
		record(artifact.PhaseIngest, ingestVersion, StateOutOfDate, runAction(artifact.PhaseIngest, "the task spec differs from spec.md"))
	} else if isOpen(task.Ingest.Status) {
		record(artifact.PhaseIngest, ingestVersion, StateInProgress, runAction(artifact.PhaseIngest, "ingest.md is not complete"))
	} else if task.Ingest.Gate == artifact.GateBlock {
		record(artifact.PhaseIngest, ingestVersion, StateBlocked, Action{
			Kind: ActionAsk, Phase: artifact.PhaseIngest, Gate: GateQuestions,
			Summary: "answer the questions in ingest.md, then run pear-ingest",
			Reason:  fmt.Sprintf("%d blocking questions", task.Ingest.BlockingQuestions),
		})
	} else {
		record(artifact.PhaseIngest, ingestVersion, StateDone, Action{})
	}

	// Research.
	if task.Research == nil {
		record(artifact.PhaseResearch, 0, StateNotStarted, runAction(artifact.PhaseResearch, "research.md does not exist"))
	} else if reason, out := outOfDateReason("research.md", []inputRef{{
		file: "ingest.md", exists: task.Ingest != nil, version: ingestVersion,
		state: states[artifact.PhaseIngest], basedOn: task.Research.BasedOnIngest,
	}}); out {
		record(artifact.PhaseResearch, researchVersion, StateOutOfDate, runAction(artifact.PhaseResearch, reason))
	} else if isOpen(task.Research.Status) {
		record(artifact.PhaseResearch, researchVersion, StateInProgress, runAction(artifact.PhaseResearch, "research.md is not complete"))
	} else if task.Research.Gate == artifact.GateBlock {
		record(artifact.PhaseResearch, researchVersion, StateBlocked, Action{
			Kind: ActionAsk, Phase: artifact.PhaseResearch, Gate: GateQuestions,
			Summary: "answer the questions in research.md, then run pear-research",
			Reason: fmt.Sprintf("%d blocking questions, %d contradicted assumptions",
				task.Research.BlockingQuestions, task.Research.ContradictedAssumptions),
		})
	} else {
		record(artifact.PhaseResearch, researchVersion, StateDone, Action{})
	}

	// Plan.
	if task.Plan == nil {
		record(artifact.PhasePlan, 0, StateNotStarted, runAction(artifact.PhasePlan, "plan.md does not exist"))
	} else if reason, out := outOfDateReason("plan.md", []inputRef{
		{
			file: "ingest.md", exists: task.Ingest != nil, version: ingestVersion,
			state: states[artifact.PhaseIngest], basedOn: task.Plan.BasedOnIngest,
		},
		{
			file: "research.md", exists: task.Research != nil, version: researchVersion,
			state: states[artifact.PhaseResearch], basedOn: task.Plan.BasedOnResearch,
		},
	}); out {
		record(artifact.PhasePlan, planVersion, StateOutOfDate, runAction(artifact.PhasePlan, reason))
	} else if isOpen(task.Plan.Status) {
		record(artifact.PhasePlan, planVersion, StateInProgress, runAction(artifact.PhasePlan, "plan.md is not complete"))
	} else if task.Plan.Review == artifact.ReviewPending {
		record(artifact.PhasePlan, planVersion, StateNeedsReview, Action{
			Kind: ActionAsk, Phase: artifact.PhasePlan, Gate: GatePlanReview,
			Summary: "review plan.md, then approve it or give feedback with pear-plan",
			Reason: fmt.Sprintf("plan.md version %d waits for approval, with %d decisions for review",
				task.Plan.Version, task.Plan.DecisionsForReview),
		})
	} else {
		record(artifact.PhasePlan, planVersion, StateDone, Action{})
	}

	// Implement.
	if task.Implement == nil {
		record(artifact.PhaseImplement, 0, StateNotStarted, runAction(artifact.PhaseImplement, "implement.md does not exist"))
	} else if reason, out := outOfDateReason("implement.md", []inputRef{{
		file: "plan.md", exists: task.Plan != nil, version: planVersion,
		state: states[artifact.PhasePlan], basedOn: task.Implement.BasedOnPlan,
	}}); out {
		record(artifact.PhaseImplement, implementVersion, StateOutOfDate, runAction(artifact.PhaseImplement, reason))
	} else if isOpen(task.Implement.Status) {
		record(artifact.PhaseImplement, implementVersion, StateInProgress, runAction(artifact.PhaseImplement, "implement.md is not complete"))
	} else if task.Implement.Status == artifact.StatusFailed || task.Implement.Gate != artifact.GatePass {
		record(artifact.PhaseImplement, implementVersion, StateFailed, Action{
			Kind: ActionAsk, Phase: artifact.PhaseImplement, Gate: GateFailed,
			Summary: "read implement.md and decide how to continue",
			Reason: fmt.Sprintf("implement has status %s and gate %s, with %d of %d steps done",
				task.Implement.Status, task.Implement.Gate, task.Implement.StepsDone, task.Implement.StepsTotal),
		})
	} else {
		record(artifact.PhaseImplement, implementVersion, StateDone, Action{})
	}

	// Verify.
	if task.Verify == nil {
		record(artifact.PhaseVerify, 0, StateNotStarted, runAction(artifact.PhaseVerify, "verify.md does not exist"))
	} else if reason, out := outOfDateReason("verify.md", []inputRef{
		{
			file: "plan.md", exists: task.Plan != nil, version: planVersion,
			state: states[artifact.PhasePlan], basedOn: task.Verify.BasedOnPlan,
		},
		{
			file: "implement.md", exists: task.Implement != nil, version: implementVersion,
			state: states[artifact.PhaseImplement], basedOn: task.Verify.BasedOnImplement,
		},
	}); out {
		record(artifact.PhaseVerify, task.Verify.Version, StateOutOfDate, runAction(artifact.PhaseVerify, reason))
	} else if isOpen(task.Verify.Status) {
		record(artifact.PhaseVerify, task.Verify.Version, StateInProgress, runAction(artifact.PhaseVerify, "verify.md is not complete"))
	} else {
		recordVerify(task, branchTip, record)
	}

	// PR.
	if task.PR == nil {
		verdict := ""
		if task.Verify != nil {
			verdict = string(task.Verify.Verdict)
		}
		record(artifact.PhasePR, 0, StateNotStarted, Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateFinalReview,
			Summary: "review the change, then run pear-pr",
			Reason:  fmt.Sprintf("verify gave %s, and there is no pull request", verdict),
		})
	} else if task.Verify == nil || states[artifact.PhaseVerify] == StateOutOfDate {
		reason := "verify.md is out of date"
		if task.Verify == nil {
			reason = "verify.md does not exist"
		}
		record(artifact.PhasePR, task.PR.Version, StateOutOfDate, Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateFinalReview,
			Summary: "review the change, then update the pull request",
			Reason:  reason,
		})
	} else if task.PR.BasedOnVerify < task.Verify.Version {
		record(artifact.PhasePR, task.PR.Version, StateOutOfDate, Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateFinalReview,
			Summary: "review the change, then update the pull request",
			Reason: fmt.Sprintf("pr.md is based on verify version %d, but verify.md is at version %d",
				task.PR.BasedOnVerify, task.Verify.Version),
		})
	} else if task.PR.Status == artifact.StatusComplete {
		record(artifact.PhasePR, task.PR.Version, StateDone, Action{})
	} else if task.PR.Status == artifact.StatusFailed && task.PR.HeadCommit == "" {
		record(artifact.PhasePR, task.PR.Version, StateFailed, Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GatePRFailed,
			Summary: "read pr.md, correct the problem, then run pear-pr",
			Reason:  "pr.md has status failed",
		})
	} else if task.PR.HeadCommit != branchTip {
		reason := fmt.Sprintf("the branch %s does not exist", task.PR.Head)
		if branchTip != "" {
			reason = fmt.Sprintf("the branch %s is at %s, but pr.md is for %s",
				task.PR.Head, firstSeven(branchTip), firstSeven(task.PR.HeadCommit))
		}
		record(artifact.PhasePR, task.PR.Version, StateOutOfDate, Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateFinalReview,
			Summary: "review the change, then prepare the pull request again",
			Reason:  reason,
		})
	} else if !task.PR.Approved() {
		record(artifact.PhasePR, task.PR.Version, StateNeedsReview, Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GatePRReview,
			Summary: "review the pull request, then approve it or give feedback with pear-pr",
			Reason:  fmt.Sprintf("pr.md version %d is prepared and waits for your approval", task.PR.Version),
		})
	} else if task.PR.Status == artifact.StatusFailed {
		record(artifact.PhasePR, task.PR.Version, StateFailed, Action{
			Kind: ActionAsk, Phase: artifact.PhasePR, Gate: GateOpenFailed,
			Summary: "read the failure, then try again or give feedback",
			Reason:  fmt.Sprintf("the pull request is not open: %s", task.PR.Failure),
		})
	} else if task.PR.Status == artifact.StatusPrepared {
		record(artifact.PhasePR, task.PR.Version, StateApproved, Action{
			Kind: ActionOpen, Phase: artifact.PhasePR,
			Summary: "run pear-pr to push the branch and open the pull request",
			Reason:  fmt.Sprintf("you approved pr.md version %d, but the pull request is not open", task.PR.Version),
		})
	} else {
		record(artifact.PhasePR, task.PR.Version, StateDone, Action{})
	}

	if next.Kind == "" {
		next = Action{
			Kind: ActionDone, Phase: artifact.PhasePR,
			Summary: "nothing, the task is done",
			Reason:  fmt.Sprintf("the pull request is open: %s", task.PR.URL),
		}
	}
	return Status{Phases: phases, Next: next}
}

// recordVerify records the state of a complete verify artifact.
func recordVerify(task artifact.Task, branchTip string, record func(artifact.Phase, int, State, Action)) {
	v := task.Verify
	switch v.Verdict {
	case artifact.VerdictNoGo:
		if v.ReturnsTo != artifact.PhaseImplement {
			record(artifact.PhaseVerify, v.Version, StateFailed, Action{
				Kind: ActionAsk, Phase: v.ReturnsTo, Gate: GateNoGo,
				Summary: fmt.Sprintf("read the blockers in verify.md, then run pear-%s with your feedback", v.ReturnsTo),
				Reason:  fmt.Sprintf("verify gave NO_GO with %d blockers that return to %s", v.Blockers, v.ReturnsTo),
			})
			return
		}
		if v.NoGoCount >= 2 {
			record(artifact.PhaseVerify, v.Version, StateFailed, Action{
				Kind: ActionAsk, Phase: artifact.PhaseVerify, Gate: GateRepeatedNoGo,
				Summary: repeatedNoGoSummary,
				Reason: fmt.Sprintf("verify gave NO_GO %d times in a row for plan version %d, now with %d blockers",
					v.NoGoCount, v.BasedOnPlan, v.Blockers),
			})
			return
		}
		record(artifact.PhaseVerify, v.Version, StateFailed, Action{
			Kind: ActionRun, Phase: artifact.PhaseImplement, Retry: true,
			Summary: "run pear-implement with the blockers in verify.md as feedback",
			Reason:  fmt.Sprintf("verify gave NO_GO with %d blockers", v.Blockers),
		})
	case artifact.VerdictGo:
		if prCurrent(task, branchTip) {
			record(artifact.PhaseVerify, v.Version, StateDone, Action{})
			return
		}
		branch := ""
		if task.Implement != nil {
			branch = task.Implement.Branch
		}
		if branchTip == "" {
			record(artifact.PhaseVerify, v.Version, StateOutOfDate, Action{
				Kind: ActionAsk, Phase: artifact.PhaseVerify, Gate: GateBranchMissing,
				Summary: fmt.Sprintf("restore the branch %s, or correct implement.md", branch),
				Reason:  fmt.Sprintf("the branch %s in implement.md does not exist", branch),
			})
			return
		}
		if !strings.HasPrefix(branchTip, v.VerifiedCommit) {
			record(artifact.PhaseVerify, v.Version, StateOutOfDate, Action{
				Kind: ActionAsk, Phase: artifact.PhaseVerify, Gate: GateFinalReview,
				Summary: "review the new commits, then run pear-verify",
				Reason: fmt.Sprintf("the branch %s is at %s, but verify checked %s",
					branch, firstSeven(branchTip), v.VerifiedCommit),
			})
			return
		}
		record(artifact.PhaseVerify, v.Version, StateDone, Action{})
	case artifact.VerdictSkipped:
		record(artifact.PhaseVerify, v.Version, StateSkipped, Action{})
	default:
		record(artifact.PhaseVerify, v.Version, StateDone, Action{})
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

// firstSeven returns the first 7 characters of s.
func firstSeven(s string) string {
	if len(s) < 7 {
		return s
	}
	return s[:7]
}
