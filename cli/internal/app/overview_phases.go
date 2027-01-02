package app

import (
	"fmt"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// phaseResults returns the six phase states with their result texts.
func phaseResults(task artifact.Task, status pipeline.Status) []PhaseResult {
	results := make([]PhaseResult, 0, len(status.Phases))
	for _, phase := range status.Phases {
		results = append(results, PhaseResult{
			PhaseStatus: phase,
			Result:      phaseResultText(task, status, phase),
		})
	}
	return results
}

// phaseResultText returns the result text of one phase.
func phaseResultText(task artifact.Task, status pipeline.Status, phase pipeline.PhaseStatus) string {
	if phase.State == pipeline.StateOutOfDate {
		return "out of date: " + phase.Reason
	}
	if phase.State == pipeline.StateNotStarted {
		if status.Next.Kind == pipeline.ActionRun && status.Next.Phase == phase.Phase {
			return "ready to start"
		}
		return "not started"
	}
	var parts []string
	switch phase.Phase {
	case artifact.PhaseIngest:
		doc := task.Documents[artifact.PhaseIngest]
		parts = appendCountField(parts, doc, "open_questions", "open question")
		parts = appendCountField(parts, doc, "assumptions", "assumption")
	case artifact.PhaseResearch:
		doc := task.Documents[artifact.PhaseResearch]
		parts = appendCountField(parts, doc, "blocking_questions", "blocking question")
		parts = appendCountField(parts, doc, "contradicted_assumptions", "contradicted assumption")
	case artifact.PhasePlan:
		parts = appendPlanParts(parts, task)
	case artifact.PhaseImplement:
		parts = appendImplementParts(parts, task)
	case artifact.PhaseVerify:
		parts = appendVerifyParts(parts, task)
	case artifact.PhasePR:
		if task.PR != nil {
			switch task.PR.Status {
			case artifact.StatusPrepared:
				parts = append(parts, "prepared, not open yet")
			case artifact.StatusComplete:
				parts = append(parts, "pull request open")
			case artifact.StatusFailed:
				parts = append(parts, "failed")
			}
		}
	}
	if len(parts) == 0 {
		return string(phase.State)
	}
	return strings.Join(parts, " · ")
}

// appendCountField adds a count phrase, or a read problem, when it is not zero.
func appendCountField(parts []string, doc *artifact.Document, field, noun string) []string {
	if doc == nil {
		return parts
	}
	n, err := doc.Count(field)
	if err != nil {
		return append(parts, "cannot read "+field)
	}
	if phrase := countPhrase(n, noun); phrase != "" {
		parts = append(parts, phrase)
	}
	return parts
}

// appendPlanParts adds the result parts of plan.
func appendPlanParts(parts []string, task artifact.Task) []string {
	doc := task.Documents[artifact.PhasePlan]
	if task.Plan != nil && task.Plan.Review == artifact.ReviewApproved {
		parts = append(parts, "approved")
	} else {
		parts = appendCountField(parts, doc, "decisions_for_review", "open decision")
	}
	parts = appendCountField(parts, doc, "phases", "phase")
	parts = appendCountField(parts, doc, "steps", "step")
	return parts
}

// appendImplementParts adds the result parts of implement.
func appendImplementParts(parts []string, task artifact.Task) []string {
	impl := task.Implement
	if impl == nil {
		return parts
	}
	if impl.StepsTotal > 0 {
		parts = append(parts, fmt.Sprintf("%d of %d steps", impl.StepsDone, impl.StepsTotal))
	}
	if phrase := countPhrase(len(impl.Commits), "commit"); phrase != "" {
		parts = append(parts, phrase)
	}
	switch impl.Gate {
	case artifact.GatePass:
		parts = append(parts, "gate passes")
	case artifact.GateFail:
		parts = append(parts, "gate fails")
	case artifact.GateNotRun:
		parts = append(parts, "gate not run")
	}
	return parts
}

// appendVerifyParts adds the result parts of verify.
func appendVerifyParts(parts []string, task artifact.Task) []string {
	verify := task.Verify
	if verify == nil {
		return parts
	}
	if verify.Verdict != "" {
		parts = append(parts, string(verify.Verdict))
	}
	if verify.Status == artifact.StatusComplete && verify.Verdict != artifact.VerdictSkipped {
		parts = appendCriteriaPart(parts, task.Documents[artifact.PhaseVerify])
	}
	doc := task.Documents[artifact.PhaseVerify]
	parts = appendCountField(parts, doc, "blockers", "blocker")
	parts = appendCountField(parts, doc, "notes", "note")
	return parts
}

// appendCriteriaPart adds how many acceptance criteria are met.
func appendCriteriaPart(parts []string, doc *artifact.Document) []string {
	if doc == nil {
		return append(parts, "cannot read the criteria")
	}
	section := doc.Items("Acceptance criteria")
	if section.Problem != nil {
		return append(parts, "cannot read the criteria")
	}
	total, met := 0, 0
	for _, item := range section.Items {
		verdict := item.Verdict()
		if verdict == artifact.CriterionGone {
			continue
		}
		total++
		if verdict == artifact.CriterionMet {
			met++
		}
	}
	if total == 0 {
		return parts
	}
	return append(parts, fmt.Sprintf("%d of %d criteria met", met, total))
}
