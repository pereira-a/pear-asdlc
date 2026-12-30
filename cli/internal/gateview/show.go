package gateview

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// Show builds the view of one phase for pear show.
func Show(in Input, status pipeline.PhaseStatus) View {
	b := newShowBuilder(in, status)
	switch status.Phase {
	case artifact.PhaseIngest:
		b.buildQuestions()
		b.view.More = append(b.view.More, b.proseGroups(artifact.PhaseIngest, "Acceptance criteria")...)
		b.view.More = append(b.view.More, b.assumptionsGroups()...)
	case artifact.PhaseResearch:
		b.buildQuestions()
		b.view.More = append(b.view.More, b.proseGroups(artifact.PhaseResearch, "Constraints")...)
		b.view.More = append(b.view.More, b.proseGroups(artifact.PhaseResearch, "Risks")...)
	case artifact.PhasePlan:
		b.buildPlanReview()
	case artifact.PhaseImplement:
		b.buildFailed()
		b.view.More = append(b.view.More, b.proseGroups(artifact.PhaseImplement, "Gate")...)
	case artifact.PhaseVerify:
		b.buildShowVerify()
	case artifact.PhasePR:
		b.buildShowPR()
	}
	b.moveNeedsForState(status)
	return b.view
}

// Full builds the complete view of one phase for pear show.
func Full(in Input, status pipeline.PhaseStatus) View {
	b := newShowBuilder(in, status)
	for _, section := range b.in.Documents[status.Phase].Sections() {
		b.view.More = append(b.view.More, Group{
			Title: cmp.Or(section.Heading, "Text"), Agent: true, Text: section.Text,
		})
	}
	return b.view
}

// newShowBuilder returns a builder with the shared parts of a show view.
func newShowBuilder(in Input, status pipeline.PhaseStatus) *builder {
	b := &builder{in: in, checked: map[string]bool{}}
	b.in.Action = pipeline.Action{Phase: status.Phase}
	b.view.Title = fmt.Sprintf("%s: %s", status.Phase, status.State)
	b.view.Artifact = filepath.Join(in.Dir, status.Phase.File())
	if status.State == pipeline.StateOutOfDate {
		b.view.Warnings = append(b.view.Warnings,
			fmt.Sprintf("%s is out of date: %s", status.Phase, status.Reason))
	}
	b.view.Fields = b.frontmatterGroups(status.Phase)
	return b
}

// moveNeedsForState keeps Needs only for the states that ask the user.
func (b *builder) moveNeedsForState(status pipeline.PhaseStatus) {
	switch status.State {
	case pipeline.StateBlocked, pipeline.StateNeedsReview, pipeline.StateFailed:
		return
	}
	b.view.More = slices.Concat(b.view.Needs, b.view.More)
	b.view.Needs = nil
}

// buildShowVerify adds the groups of verify to a show view.
func (b *builder) buildShowVerify() {
	verify := b.in.Task.Verify
	if verify != nil && verify.Verdict == artifact.VerdictSkipped {
		b.view.More = append(b.view.More, b.summaryGroups(artifact.PhaseVerify)...)
		return
	}
	blockers, notes := b.findingGroups()
	b.view.Needs = append(b.view.Needs, blockers...)
	b.view.More = append(b.view.More, b.summaryGroups(artifact.PhaseVerify)...)
	b.view.More = append(b.view.More,
		b.criteriaGroups("Acceptance criteria", nil)...)
	b.view.More = append(b.view.More, notes...)
	b.view.More = append(b.view.More, b.proseGroups(artifact.PhaseVerify, "Gate (re-run)")...)
}

// buildShowPR adds the groups of pr to a show view.
func (b *builder) buildShowPR() {
	if _, problem := b.in.Documents[artifact.PhasePR].Text("Needs attention"); problem == nil {
		b.view.Needs = append(b.view.Needs, b.needsAttentionGroups()...)
	}
	b.view.More = append(b.view.More, b.proseGroups(artifact.PhasePR, "Title")...)
	b.view.More = append(b.view.More, b.descriptionGroups()...)
}

// proseGroups returns a group of prose, a problem group, or nil.
func (b *builder) proseGroups(phase artifact.Phase, heading string) []Group {
	text, problem := b.sectionText(phase, heading)
	if problem != nil {
		return []Group{textProblemGroup(heading, problem)}
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return []Group{{Title: heading, Agent: true, Text: text}}
}

// descriptionGroups joins the submitted description and the sections below it.
func (b *builder) descriptionGroups() []Group {
	doc := b.in.Documents[artifact.PhasePR]
	if text, ok := doc.PRDescription(); ok {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return []Group{{Title: titleDescription, Agent: true, Text: text}}
	}
	sections := doc.Sections()
	start := slices.IndexFunc(sections, func(s artifact.TextSection) bool {
		return s.Heading == "Description (as submitted)"
	})
	if start < 0 {
		_, problem := doc.Text("Description (as submitted)")
		return []Group{textProblemGroup(titleDescription, problem)}
	}
	end := len(sections)
	if end > start+1 && sections[end-1].Heading == "Changelog" {
		end--
	}
	var parts []string
	for i := start; i < end; i++ {
		section := sections[i]
		text := strings.TrimSpace(section.Text)
		if i == start {
			if text != "" {
				parts = append(parts, text)
			}
			continue
		}
		part := "## " + section.Heading
		if text != "" {
			part += "\n\n" + text
		}
		parts = append(parts, part)
	}
	joined := strings.Join(parts, "\n\n")
	if strings.TrimSpace(joined) == "" {
		return nil
	}
	return []Group{{Title: titleDescription, Agent: true, Text: joined}}
}

// frontmatterGroups returns the Result and Details groups of a phase.
func (b *builder) frontmatterGroups(phase artifact.Phase) []Group {
	doc := b.in.Documents[phase]
	fields := doc.Fields()
	if len(fields) == 0 {
		return nil
	}
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		values[field.Name] = cmp.Or(field.Value, "-")
	}
	resultNames := resultFieldNames(phase)
	var result, details []Field
	for _, name := range resultNames {
		if value, ok := values[name]; ok {
			result = append(result, Field{Label: name, Text: value})
		}
	}
	for _, field := range fields {
		if !slices.Contains(resultNames, field.Name) {
			details = append(details, Field{Label: field.Name, Text: values[field.Name]})
		}
	}
	var groups []Group
	if len(result) > 0 {
		groups = append(groups, Group{
			Title: "Result", Agent: false, Entries: []Entry{{Fields: result}},
		})
	}
	if len(details) > 0 {
		groups = append(groups, Group{
			Title: "Details", Agent: false, Entries: []Entry{{Fields: details}},
		})
	}
	return groups
}

// Names of frontmatter fields shown in the view.
const (
	fieldGate    = "gate"
	fieldStatus  = "status"
	fieldVersion = "version"
)

// resultFieldNames returns the Result fields of a phase.
func resultFieldNames(phase artifact.Phase) []string {
	switch phase {
	case artifact.PhaseIngest:
		return []string{
			fieldVersion, fieldStatus, fieldGate, "open_questions",
			"blocking_questions", "assumptions",
		}
	case artifact.PhaseResearch:
		return []string{
			fieldVersion, fieldStatus, fieldGate, "blocking_questions",
			"contradicted_assumptions",
		}
	case artifact.PhasePlan:
		return []string{
			fieldVersion, fieldStatus, "review", "decisions_for_review",
			"phases", "steps",
		}
	case artifact.PhaseImplement:
		return []string{
			fieldVersion, fieldStatus, fieldGate, "steps_done", "steps_total",
			"deviations", "branch", "commits",
		}
	case artifact.PhaseVerify:
		return []string{
			fieldVersion, fieldStatus, "verdict", "returns_to", "blockers",
			"notes", "no_go_count", "verified_commit", "skipped_by", "skip_reason",
		}
	case artifact.PhasePR:
		return []string{
			fieldVersion, fieldStatus, "pr_url", "pr_number", "state", "base", "head",
			"review", "labels", "reviewers", "failure",
		}
	}
	return nil
}
