package gateview

import (
	"fmt"
	"path/filepath"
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
		if g, ok := b.proseGroup(artifact.PhaseIngest, "Acceptance criteria"); ok {
			b.view.More = append(b.view.More, g)
		}
		b.view.More = append(b.view.More, b.assumptionsGroups()...)
	case artifact.PhaseResearch:
		b.buildQuestions()
		if g, ok := b.proseGroup(artifact.PhaseResearch, "Constraints"); ok {
			b.view.More = append(b.view.More, g)
		}
		if g, ok := b.proseGroup(artifact.PhaseResearch, "Risks"); ok {
			b.view.More = append(b.view.More, g)
		}
	case artifact.PhasePlan:
		b.buildPlanReview()
	case artifact.PhaseImplement:
		b.buildFailed()
		if g, ok := b.proseGroup(artifact.PhaseImplement, "Gate"); ok {
			b.view.More = append(b.view.More, g)
		}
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
	doc := b.in.Documents[status.Phase]
	if doc != nil {
		for _, section := range doc.Sections() {
			title := section.Heading
			if title == "" {
				title = "Text"
			}
			b.view.More = append(b.view.More, Group{
				Title: title, Agent: true, Text: section.Text,
			})
		}
	}
	return b.view
}

// newShowBuilder returns a builder with the shared parts of a show view.
func newShowBuilder(in Input, status pipeline.PhaseStatus) *builder {
	b := &builder{in: in, checked: map[string]bool{}}
	b.in.Action = pipeline.Action{Phase: status.Phase}
	b.view.Title = fmt.Sprintf("%s: %s", status.Phase, status.State)
	b.view.Artifact = filepath.Join(in.Dir, string(status.Phase)+".md")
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
	if len(b.view.Needs) == 0 {
		b.view.Needs = nil
		return
	}
	moved := append([]Group{}, b.view.Needs...)
	b.view.More = append(moved, b.view.More...)
	b.view.Needs = nil
}

// buildShowVerify adds the groups of verify to a show view.
func (b *builder) buildShowVerify() {
	verify := b.in.Task.Verify
	if verify != nil && verify.Verdict == artifact.VerdictSkipped {
		if g, ok := b.summaryGroup(artifact.PhaseVerify); ok {
			b.view.More = append(b.view.More, g)
		}
		return
	}
	findings := b.items(artifact.PhaseVerify, "Findings")
	var notes []Entry
	if findings.Problem != "" {
		b.view.Needs = append(b.view.Needs, problemGroup(findings))
	} else {
		var blockers []Entry
		blockers, notes = findingGroups(findings.Items)
		if len(blockers) > 0 {
			b.view.Needs = append(b.view.Needs, Group{
				Title: "Blockers", Agent: true, Entries: blockers,
			})
		}
	}
	if g, ok := b.summaryGroup(artifact.PhaseVerify); ok {
		b.view.More = append(b.view.More, g)
	}
	b.view.More = append(b.view.More,
		b.criteriaGroups("Acceptance criteria", func(string) bool { return true })...)
	if len(notes) > 0 {
		b.view.More = append(b.view.More, Group{Title: "Notes", Agent: true, Entries: notes})
	}
	if g, ok := b.proseGroup(artifact.PhaseVerify, "Gate (re-run)"); ok {
		b.view.More = append(b.view.More, g)
	}
}

// buildShowPR adds the groups of pr to a show view.
func (b *builder) buildShowPR() {
	if doc := b.in.Documents[artifact.PhasePR]; doc != nil {
		if _, problem := doc.Text("Needs attention"); problem == "" {
			needs := b.items(artifact.PhasePR, "Needs attention")
			if needs.Problem != "" {
				b.view.Needs = append(b.view.Needs, problemGroup(needs))
			} else if len(needs.Items) > 0 {
				var entries []Entry
				for _, item := range needs.Items {
					entries = append(entries, Entry{
						ID: entryID(item, true), Text: strings.TrimSpace(item.Fields["Item"]),
						Fields: itemFields(item, "Needed"),
					})
				}
				b.view.Needs = append(b.view.Needs, Group{
					Title: "Needs attention", Agent: true, Entries: entries,
				})
			}
		}
	}
	if g, ok := b.proseGroup(artifact.PhasePR, "Title"); ok {
		b.view.More = append(b.view.More, g)
	}
	if g, ok := b.descriptionGroup(); ok {
		b.view.More = append(b.view.More, g)
	}
}

// proseGroup returns a group of prose, a problem group, or nothing.
func (b *builder) proseGroup(phase artifact.Phase, heading string) (Group, bool) {
	text, problem := b.sectionText(phase, heading)
	if problem != "" {
		return textProblemGroup(heading, problem), true
	}
	if strings.TrimSpace(text) == "" {
		return Group{}, false
	}
	return Group{Title: heading, Agent: true, Text: text}, true
}

// descriptionGroup joins the submitted description and the sections below it.
func (b *builder) descriptionGroup() (Group, bool) {
	doc := b.in.Documents[artifact.PhasePR]
	if doc == nil {
		return textProblemGroup("Description", "pr.md does not exist"), true
	}
	if text, ok := doc.PRDescription(); ok {
		if strings.TrimSpace(text) == "" {
			return Group{}, false
		}
		return Group{Title: "Description", Agent: true, Text: text}, true
	}
	sections := doc.Sections()
	start := -1
	for i, section := range sections {
		if section.Heading == "Description (as submitted)" {
			start = i
			break
		}
	}
	if start < 0 {
		_, problem := doc.Text("Description (as submitted)")
		return textProblemGroup("Description", problem), true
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
		return Group{}, false
	}
	return Group{Title: "Description", Agent: true, Text: joined}, true
}

// frontmatterGroups returns the Result and Details groups of a phase.
func (b *builder) frontmatterGroups(phase artifact.Phase) []Group {
	doc := b.in.Documents[phase]
	if doc == nil {
		return nil
	}
	fields := doc.Fields()
	if len(fields) == 0 {
		return nil
	}
	resultNames := resultFieldNames(phase)
	wantResult := make(map[string]bool, len(resultNames))
	for _, name := range resultNames {
		wantResult[name] = true
	}
	present := make(map[string]bool, len(fields))
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		present[field.Name] = true
		values[field.Name] = frontmatterValue(field.Value)
	}
	var result []Field
	for _, name := range resultNames {
		if !present[name] {
			continue
		}
		result = append(result, Field{Label: name, Text: values[name]})
	}
	var details []Field
	for _, field := range fields {
		if wantResult[field.Name] {
			continue
		}
		details = append(details, Field{
			Label: field.Name, Text: frontmatterValue(field.Value),
		})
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

// frontmatterValue returns the shown text of one frontmatter value.
func frontmatterValue(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

// resultFieldNames returns the Result fields of a phase.
func resultFieldNames(phase artifact.Phase) []string {
	switch phase {
	case artifact.PhaseIngest:
		return []string{
			"version", "status", "gate", "open_questions",
			"blocking_questions", "assumptions",
		}
	case artifact.PhaseResearch:
		return []string{
			"version", "status", "gate", "blocking_questions",
			"contradicted_assumptions",
		}
	case artifact.PhasePlan:
		return []string{
			"version", "status", "review", "decisions_for_review",
			"phases", "steps",
		}
	case artifact.PhaseImplement:
		return []string{
			"version", "status", "gate", "steps_done", "steps_total",
			"deviations", "branch", "commits",
		}
	case artifact.PhaseVerify:
		return []string{
			"version", "status", "verdict", "returns_to", "blockers",
			"notes", "no_go_count", "verified_commit", "skipped_by", "skip_reason",
		}
	case artifact.PhasePR:
		return []string{
			"version", "status", "pr_url", "pr_number", "state", "base", "head",
			"review", "labels", "reviewers", "failure",
		}
	}
	return nil
}
