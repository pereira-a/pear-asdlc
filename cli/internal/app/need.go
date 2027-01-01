package app

import (
	"fmt"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// classify returns the group and the short text that says what a task needs.
func classify(task artifact.Task, status pipeline.Status) (TaskGroup, string) {
	next := status.Next
	switch next.Kind {
	case pipeline.ActionRun:
		return GroupReady, string(next.Phase) + " is next"
	case pipeline.ActionOpen:
		return GroupReady, "pull request is next"
	case pipeline.ActionDone:
		return GroupDone, "pull request open"
	case pipeline.ActionAsk:
		return groupForGate(task, next)
	default:
		return GroupNeedsYou, string(next.Gate)
	}
}

// groupForGate returns the group and the need text of a gate.
func groupForGate(task artifact.Task, next pipeline.Action) (TaskGroup, string) {
	switch next.Gate {
	case pipeline.GateQuestions:
		return GroupNeedsYou, questionsNeed(task, next.Phase)
	case pipeline.GatePlanReview:
		decisions := 0
		if task.Plan != nil {
			decisions = task.Plan.DecisionsForReview
		}
		return GroupNeedsYou, "plan review, " + alwaysCountPhrase(decisions, "decision")
	case pipeline.GateFailed:
		return GroupNeedsYou, "implement failed"
	case pipeline.GateNoGo:
		return GroupNeedsYou, "NO_GO, back to " + string(next.Phase)
	case pipeline.GateRepeatedNoGo:
		return GroupNeedsYou, "repeated NO_GO"
	case pipeline.GateBranchMissing:
		return GroupNeedsYou, "branch missing"
	case pipeline.GateFinalReview:
		return GroupNeedsYou, "your review"
	case pipeline.GatePRFailed:
		return GroupNeedsYou, "pull request failed"
	case pipeline.GatePRReview:
		return GroupNeedsYou, "approve pull request"
	case pipeline.GateOpenFailed:
		return GroupNeedsYou, "pull request not opened"
	default:
		return GroupNeedsYou, string(next.Gate)
	}
}

// questionsNeed returns the need text of a questions gate.
func questionsNeed(task artifact.Task, phase artifact.Phase) string {
	parts := []string{string(phase)}
	switch phase {
	case artifact.PhaseIngest:
		if task.Ingest != nil {
			parts = append(parts, countPhrase(task.Ingest.BlockingQuestions, "question"))
		}
	case artifact.PhaseResearch:
		if task.Research != nil {
			parts = append(parts,
				countPhrase(task.Research.BlockingQuestions, "question"),
				countPhrase(task.Research.ContradictedAssumptions, "contradicted assumption"))
		}
	}
	return strings.Join(nonEmpty(parts), ", ")
}

// nonEmpty returns the texts that are not empty.
func nonEmpty(texts []string) []string {
	var out []string
	for _, text := range texts {
		if text != "" {
			out = append(out, text)
		}
	}
	return out
}

// countPhrase returns the count with a singular or plural noun, or an empty
// text when the count is 0.
func countPhrase(n int, noun string) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "1 " + noun
	default:
		return fmt.Sprintf("%d %ss", n, noun)
	}
}

// alwaysCountPhrase returns the count with a singular or plural noun, also for 0.
func alwaysCountPhrase(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
