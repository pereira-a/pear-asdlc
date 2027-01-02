package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/outline"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// outlineQuestionOpen reports whether an outline question item is open.
func outlineQuestionOpen(item outline.Item) bool {
	fields := make(map[string]string, len(item.Fields))
	for _, field := range item.Fields {
		fields[field.Name] = field.Value
	}
	return !artifact.Item{ID: item.ID, Remark: item.Remark, Fields: fields}.Resolved()
}

// phaseResults returns the six phase states with their result texts.
func phaseResults(task artifact.Task, status pipeline.Status, outlines map[artifact.Phase]outline.Outline) []PhaseResult {
	results := make([]PhaseResult, 0, len(status.Phases))
	for _, phase := range status.Phases {
		results = append(results, PhaseResult{
			PhaseStatus: phase,
			Result:      phaseResultText(task, status, phase, outlines),
		})
	}
	return results
}

// phaseResultText returns the result text of one phase.
func phaseResultText(task artifact.Task, status pipeline.Status, phase pipeline.PhaseStatus, outlines map[artifact.Phase]outline.Outline) string {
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
		out := outlines[artifact.PhaseIngest]
		parts = appendOutlineCount(parts, out, "criteria", "criterion", "criteria", nil, "Acceptance criteria")
		parts = appendOutlineCount(parts, out, "open_questions", "open question", "open questions",
			outlineQuestionOpen, "Blocking questions", "Other questions")
		parts = appendOutlineCount(parts, out, "assumptions", "assumption", "assumptions", nil, "Assumptions")
	case artifact.PhaseResearch:
		out := outlines[artifact.PhaseResearch]
		parts = appendOutlineCount(parts, out, "blocking_questions", "blocking question", "blocking questions",
			outlineQuestionOpen, "Blocking questions")
		parts = appendOutlineCount(parts, out, "contradicted_assumptions", "contradicted assumption",
			"contradicted assumptions", nil, "Contradicted assumptions")
		parts = appendOutlineCount(parts, out, "constraints", "constraint", "constraints", nil, "Constraints")
		parts = appendOutlineCount(parts, out, "risks", "risk", "risks", nil, "Risks")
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

// appendOutlineCount adds the count of the items that are not None and match
// keep in the sections with the given titles. A section or count that cannot
// be read gives the old cannot read message.
func appendOutlineCount(parts []string, out outline.Outline, field, singular, plural string,
	keep func(outline.Item) bool, titles ...string) []string {
	total := 0
	for _, section := range out.Sections {
		if !slices.Contains(titles, section.Title) {
			continue
		}
		if sectionProblemNamesField(section.Problem, field) {
			return append(parts, "cannot read "+field)
		}
		for _, item := range section.Items {
			if item.None || keep != nil && !keep(item) {
				continue
			}
			total++
		}
	}
	if total == 0 {
		return parts
	}
	if total == 1 {
		return append(parts, "1 "+singular)
	}
	return append(parts, fmt.Sprintf("%d %s", total, plural))
}

// sectionProblemNamesField reports whether a section problem is about field or
// makes the whole section unreadable.
func sectionProblemNamesField(problem error, field string) bool {
	if problem == nil {
		return false
	}
	if !strings.Contains(problem.Error(), `field "`) {
		return true
	}
	return strings.Contains(problem.Error(), `field "`+field+`"`)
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
