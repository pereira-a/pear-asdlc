package gateview

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// builder collects the groups and warnings of one view.
type builder struct {
	in      Input
	view    View
	checked map[string]bool
}

// Build chooses what a gate shows.
func Build(in Input) View {
	b := &builder{in: in, checked: map[string]bool{}}
	b.view.Summary = in.Action.Summary
	b.view.Reason = in.Action.Reason
	switch in.Action.Gate {
	case pipeline.GateQuestions:
		b.buildQuestions()
	case pipeline.GatePlanReview:
		b.buildPlanReview()
	case pipeline.GateFailed:
		b.buildFailed()
	case pipeline.GateNoGo, pipeline.GateRepeatedNoGo:
		b.buildNoGo()
	case pipeline.GateFinalReview:
		b.buildFinalReview()
	case pipeline.GatePRReview, pipeline.GateOpenFailed, pipeline.GatePRFailed:
		b.buildPR()
	}
	b.view.Artifact = b.artifactPath()
	return b.view
}

// artifactPath returns the path of the artifact of the gate.
func (b *builder) artifactPath() string {
	switch b.in.Action.Gate {
	case pipeline.GateNoGo, pipeline.GateRepeatedNoGo, pipeline.GateFinalReview:
		return filepath.Join(b.in.Dir, "verify.md")
	}
	if b.in.Action.Phase == "" {
		return ""
	}
	return filepath.Join(b.in.Dir, b.in.Action.Phase.File())
}

// items reads an item section and checks its counts one time.
func (b *builder) items(phase artifact.Phase, heading string) artifact.ItemSection {
	doc := b.in.Documents[phase]
	s := doc.Items(heading)
	key := string(phase) + ":" + heading
	if !b.checked[key] {
		b.checked[key] = true
		for _, err := range doc.CheckCounts(s) {
			b.view.Warnings = append(b.view.Warnings, err.Error())
		}
	}
	return s
}

// sectionText reads the prose of a section.
func (b *builder) sectionText(phase artifact.Phase, heading string) (string, error) {
	return b.in.Documents[phase].Text(heading)
}

// problemText turns a read problem into text for the view.
func problemText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// problemGroup returns a group for a section that pear cannot read.
func problemGroup(s artifact.ItemSection) Group {
	return Group{Title: s.Heading, Agent: true, Problem: problemText(s.Problem), Raw: s.Raw}
}

// textProblemGroup returns a group for prose that pear cannot read.
func textProblemGroup(heading string, problem error) Group {
	return Group{Title: heading, Agent: true, Problem: problemText(problem)}
}

// summaryGroup returns the summary group of a phase file.
func (b *builder) summaryGroup(phase artifact.Phase) (Group, bool) {
	text, problem := b.sectionText(phase, "Summary")
	if problem != nil {
		return textProblemGroup("Summary", problem), true
	}
	if strings.TrimSpace(text) == "" {
		return Group{}, false
	}
	return Group{Title: "Summary", Agent: true, Text: text}, true
}

// entryID returns the ID of an entry and keeps its remark when asked.
func entryID(item artifact.Item, keepRemark bool) string {
	if keepRemark && item.Remark != "" {
		return item.ID + " (" + item.Remark + ")"
	}
	return item.ID
}

// field returns one field when its text is not empty.
func field(label, text string) (Field, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Field{}, false
	}
	return Field{Label: label, Text: text}, true
}

// itemFields returns the listed fields of an item and omits the empty ones.
func itemFields(item artifact.Item, columns ...string) []Field {
	var fields []Field
	for _, column := range columns {
		if f, ok := field(column, item.Fields[column]); ok {
			fields = append(fields, f)
		}
	}
	return fields
}

// buildFinalReview adds the groups for GateFinalReview.
func (b *builder) buildFinalReview() {
	verify := b.in.Task.Verify
	verdict := Group{Title: "Verdict", Agent: false}
	if verify == nil {
		verdict.Problem = "verify.md does not exist"
	} else {
		verdict.Text = string(verify.Verdict)
	}
	b.view.Needs = append(b.view.Needs, verdict)

	var notes []Entry
	var criteriaGroups []Group
	if verify != nil && verify.Verdict != artifact.VerdictSkipped {
		findings := b.items(artifact.PhaseVerify, "Findings")
		if findings.Problem != nil {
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
		criteriaGroups = b.criteriaGroups("Acceptance criteria", func(string) bool { return true })
	}

	var unverified []Entry
	for _, commit := range b.in.Commits {
		if commit.Verified {
			continue
		}
		unverified = append(unverified, Entry{
			ID:   git.ShortHash(commit.Hash),
			Text: fmt.Sprintf("%s (%s)", commit.Subject, commit.Author),
		})
	}
	if len(unverified) > 0 {
		b.view.Needs = append(b.view.Needs, Group{
			Title: "Commits that are not verified", Agent: false, Entries: unverified,
		})
	}

	if verify != nil {
		if g, ok := b.summaryGroup(artifact.PhaseVerify); ok {
			b.view.More = append(b.view.More, g)
		}
	}
	if len(notes) > 0 {
		b.view.More = append(b.view.More, Group{Title: "Notes", Agent: true, Entries: notes})
	}
	b.view.More = append(b.view.More, criteriaGroups...)

	if impl := b.in.Task.Implement; impl != nil {
		b.view.More = append(b.view.More, Group{
			Title: "Branch and diff", Agent: false,
			Entries: []Entry{
				{Text: "Branch: " + impl.Branch},
				{Text: "Diff: git diff " + impl.BaseCommit + ".." + impl.Branch},
			},
		})
	}
	if len(b.in.Commits) > 0 {
		var entries []Entry
		for _, commit := range b.in.Commits {
			state := "not verified"
			if commit.Verified {
				state = "verified"
			}
			entries = append(entries, Entry{
				ID:   git.ShortHash(commit.Hash),
				Text: fmt.Sprintf("%s, %s: %s", commit.Author, state, commit.Subject),
			})
		}
		b.view.More = append(b.view.More, Group{Title: "Commits", Agent: false, Entries: entries})
	}
}

// buildPR adds the groups for the pull request gates.
func (b *builder) buildPR() {
	if pr := b.in.Task.PR; pr != nil && strings.TrimSpace(pr.Failure) != "" {
		b.view.Needs = append(b.view.Needs, Group{
			Title: "Failure", Agent: true, Text: pr.Failure,
		})
	}
	needs := b.items(artifact.PhasePR, "Needs attention")
	if needs.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(needs))
	} else if len(needs.Items) > 0 {
		var entries []Entry
		for _, item := range needs.Items {
			entries = append(entries, Entry{
				ID: entryID(item, true), Text: strings.TrimSpace(item.Fields[artifact.ColumnItem]),
				Fields: itemFields(item, artifact.ColumnNeeded),
			})
		}
		b.view.Needs = append(b.view.Needs, Group{
			Title: "Needs attention", Agent: true, Entries: entries,
		})
	}
	pr := b.in.Task.PR
	if pr == nil || pr.HeadCommit == "" {
		return
	}
	b.view.More = append(b.view.More, Group{
		Title: "Pull request", Agent: false,
		Entries: []Entry{{Fields: []Field{
			{Label: "Base", Text: pr.Base},
			{Label: "Head", Text: pr.Head},
			{Label: "Commit", Text: pr.HeadCommit},
			{Label: "State", Text: pr.State},
			{Label: "Labels", Text: listText(pr.Labels)},
			{Label: "Reviewers", Text: listText(pr.Reviewers)},
		}}},
	})
	b.view.More = append(b.view.More, Group{Title: "Title", Agent: true, Text: pr.Title})
	b.view.More = append(b.view.More, Group{Title: "Description", Agent: true, Text: pr.Description})
}

// listText returns the text of a list field.
func listText(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, ", ")
}

// Retry gives the blockers and warnings for the run after a NO_GO.
func Retry(docs artifact.Documents) View {
	b := &builder{in: Input{Documents: docs}, checked: map[string]bool{}}
	findings := b.items(artifact.PhaseVerify, "Findings")
	if findings.Problem != nil {
		b.view.More = append(b.view.More, problemGroup(findings))
		return b.view
	}
	var blockers, _ = findingGroups(findings.Items)
	if len(blockers) > 0 {
		b.view.More = append(b.view.More, Group{
			Title: "Blockers", Agent: true, Entries: blockers,
		})
	}
	return b.view
}

// buildNoGo adds the groups for GateNoGo and GateRepeatedNoGo.
func (b *builder) buildNoGo() {
	findings := b.items(artifact.PhaseVerify, "Findings")
	var notes []Entry
	if findings.Problem != nil {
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
	b.view.More = append(b.view.More, b.criteriaGroups("Criteria that are not met", func(verdict string) bool {
		return verdict == artifact.CriterionPartial || verdict == artifact.CriterionNotMet ||
			verdict == artifact.CriterionNotGone
	})...)
	if len(notes) > 0 {
		b.view.More = append(b.view.More, Group{Title: "Notes", Agent: true, Entries: notes})
	}
}

// criteriaGroups returns the acceptance criteria group, a problem group, or nil.
func (b *builder) criteriaGroups(title string, keep func(verdict string) bool) []Group {
	criteria := b.items(artifact.PhaseVerify, "Acceptance criteria")
	if criteria.Problem != nil {
		return []Group{problemGroup(criteria)}
	}
	var entries []Entry
	for _, item := range criteria.Items {
		value := item.Verdict()
		if keep != nil && !keep(value) {
			continue
		}
		text := value
		if note := strings.TrimSpace(item.Fields[artifact.ColumnNotes]); note != "" {
			text += ": " + note
		}
		entries = append(entries, Entry{ID: entryID(item, true), Text: text})
	}
	if len(entries) == 0 {
		return nil
	}
	return []Group{{Title: title, Agent: true, Entries: entries}}
}

// findingGroups splits findings into blockers and notes.
func findingGroups(items []artifact.Item) (blockers, notes []Entry) {
	for _, item := range items {
		value := item.Severity()
		entry := Entry{
			ID: entryID(item, true), Text: strings.TrimSpace(item.Fields[artifact.ColumnFinding]),
			Fields: itemFields(item, artifact.ColumnEvidence, artifact.ColumnReturnsTo),
		}
		switch value {
		case artifact.SeverityBlocker:
			blockers = append(blockers, entry)
		case artifact.SeverityNote:
			notes = append(notes, entry)
		}
	}
	return blockers, notes
}

// buildFailed adds the groups for GateFailed.
func (b *builder) buildFailed() {
	phaseVerification := b.items(artifact.PhaseImplement, "Phase verification")
	gate := b.items(artifact.PhaseImplement, "Gate")
	var entries []Entry
	if phaseVerification.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(phaseVerification))
	} else {
		for _, item := range phaseVerification.Items {
			value, _ := item.Value(artifact.ColumnResult)
			if value == "pass" {
				continue
			}
			entries = append(entries, Entry{
				ID: entryID(item, true), Text: strings.TrimSpace(item.Fields[artifact.ColumnCommand]),
				Fields: itemFields(item, artifact.ColumnResult),
			})
		}
	}
	if gate.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(gate))
	} else {
		for _, item := range gate.Items {
			if gateRowNotConfigured(item) {
				continue
			}
			code, _ := item.Value(artifact.ColumnExitCode)
			if code == "0" {
				continue
			}
			entries = append(entries, Entry{
				ID: entryID(item, true), Text: strings.TrimSpace(item.Fields[artifact.ColumnCommand]),
				Fields: itemFields(item, artifact.ColumnExitCode, artifact.ColumnResult),
			})
		}
	}
	if len(entries) > 0 {
		b.view.Needs = append(b.view.Needs, Group{
			Title: "Commands that did not pass", Agent: true, Entries: entries,
		})
	}

	deviations := b.items(artifact.PhaseImplement, "Deviations")
	if deviations.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(deviations))
	} else {
		var entries []Entry
		for _, item := range deviations.Items {
			entries = append(entries, Entry{
				ID: entryID(item, true), Text: strings.TrimSpace(item.Fields[artifact.ColumnWhatHappened]),
				Fields: itemFields(item, artifact.ColumnStep, artifact.ColumnNeeded),
			})
		}
		if len(entries) > 0 {
			b.view.Needs = append(b.view.Needs, Group{Title: "Deviations", Agent: true, Entries: entries})
		}
	}

	if g, ok := b.summaryGroup(artifact.PhaseImplement); ok {
		b.view.More = append(b.view.More, g)
	}
	if impl := b.in.Task.Implement; impl != nil {
		b.view.More = append(b.view.More, Group{
			Title: "Steps done", Agent: false,
			Text: fmt.Sprintf("%d of %d", impl.StepsDone, impl.StepsTotal),
		})
	}
}

// gateRowNotConfigured reports whether a Gate row has the value not configured.
func gateRowNotConfigured(item artifact.Item) bool {
	cells := []string{item.ID}
	for _, text := range item.Fields {
		cells = append(cells, text)
	}
	for _, cell := range cells {
		plain := strings.ToLower(strings.TrimSpace(markdown.Plain(cell)))
		if plain == "not configured" || strings.HasPrefix(plain, "not configured,") ||
			strings.HasPrefix(plain, "not configured (") {
			return true
		}
	}
	return false
}

// buildQuestions adds the groups for GateQuestions.
func (b *builder) buildQuestions() {
	phase := b.in.Action.Phase
	open := b.items(phase, "Open questions")
	var nonBlocking, resolved []artifact.Item
	if open.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(open))
	} else {
		var blocking []artifact.Item
		for _, item := range open.Items {
			if item.Resolved() {
				resolved = append(resolved, item)
				continue
			}
			value := item.Blocking()
			if value == artifact.BlockingYes {
				blocking = append(blocking, item)
			} else {
				nonBlocking = append(nonBlocking, item)
			}
		}
		if g, ok := questionGroup("Blocking questions", blocking); ok {
			b.view.Needs = append(b.view.Needs, g)
		}
	}
	dependencies := b.items(artifact.PhaseIngest, "Dependencies and blockers")
	if dependencies.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(dependencies))
	} else {
		var entries []Entry
		for _, item := range dependencies.Items {
			if item.Blocking() != artifact.BlockingYes {
				continue
			}
			entries = append(entries, Entry{
				ID: entryID(item, true), Text: strings.TrimSpace(item.Fields[artifact.ColumnDependsOn]),
				Fields: itemFields(item, artifact.ColumnStatus),
			})
		}
		if len(entries) > 0 {
			b.view.Needs = append(b.view.Needs, Group{Title: "Blocking dependencies", Agent: true, Entries: entries})
		}
	}
	if phase == artifact.PhaseResearch {
		b.contradictedAssumptions()
	}
	if g, ok := questionGroup("Questions that do not block", nonBlocking); ok {
		b.view.More = append(b.view.More, g)
	}
	if len(resolved) > 0 {
		ids := make([]string, 0, len(resolved))
		for _, item := range resolved {
			ids = append(ids, entryID(item, true))
		}
		b.view.More = append(b.view.More, Group{
			Title: "Resolved questions", Agent: true,
			Entries: []Entry{{Text: strings.Join(ids, ", ")}},
		})
	}
	if g, ok := b.summaryGroup(phase); ok {
		b.view.More = append([]Group{g}, b.view.More...)
	}
}

// questionGroup returns a group of question entries.
func questionGroup(title string, items []artifact.Item) (Group, bool) {
	var entries []Entry
	for _, item := range items {
		entries = append(entries, Entry{
			ID: entryID(item, true), Text: strings.TrimSpace(item.Fields[artifact.ColumnQuestion]),
			Fields: itemFields(item, artifact.ColumnWhoCanAnswer),
		})
	}
	if len(entries) == 0 {
		return Group{}, false
	}
	return Group{Title: title, Agent: true, Entries: entries}, true
}

// contradictedAssumptions adds the contradicted assumptions group for research.
func (b *builder) contradictedAssumptions() {
	check := b.items(artifact.PhaseResearch, "Assumptions check")
	if check.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(check))
		return
	}
	ingest := b.items(artifact.PhaseIngest, "Assumptions")
	assumptions := map[string]string{}
	if ingest.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(ingest))
	} else {
		for _, item := range ingest.Items {
			assumptions[item.ID] = strings.TrimSpace(item.Fields[artifact.ColumnAssumption])
		}
	}
	var entries []Entry
	for _, item := range check.Items {
		if item.Status() != artifact.AssumptionContradicted {
			continue
		}
		entries = append(entries, Entry{
			ID: entryID(item, true), Text: assumptions[item.ID],
			Fields: itemFields(item, artifact.ColumnEvidence),
		})
	}
	if len(entries) > 0 {
		b.view.Needs = append(b.view.Needs, Group{Title: "Contradicted assumptions", Agent: true, Entries: entries})
	}
}

// assumptionsGroups returns the assumptions group from ingest, or a problem group.
func (b *builder) assumptionsGroups() []Group {
	assumptionSection := b.items(artifact.PhaseIngest, "Assumptions")
	if assumptionSection.Problem != nil {
		return []Group{problemGroup(assumptionSection)}
	}
	var entries []Entry
	for _, item := range assumptionSection.Items {
		text := fmt.Sprintf("%s (risk: %s)",
			strings.TrimSpace(item.Fields[artifact.ColumnAssumption]),
			strings.TrimSpace(item.Fields[artifact.ColumnRiskIfWrong]))
		entries = append(entries, Entry{ID: entryID(item, true), Text: text})
	}
	if len(entries) == 0 {
		return nil
	}
	return []Group{{Title: "Assumptions", Agent: true, Entries: entries}}
}

// buildPlanReview adds the groups for GatePlanReview.
func (b *builder) buildPlanReview() {
	var madeDecisions []Group
	decisions := b.items(artifact.PhasePlan, "Decisions for review")
	if decisions.Problem != nil {
		b.view.Needs = append(b.view.Needs, problemGroup(decisions))
	} else {
		var open, made []artifact.Item
		for _, item := range decisions.Items {
			if item.Decided() {
				made = append(made, item)
			} else {
				open = append(open, item)
			}
		}
		if len(open) > 0 {
			var entries []Entry
			for _, item := range open {
				entries = append(entries, Entry{
					ID: entryID(item, false), Text: strings.TrimSpace(item.Fields[artifact.ColumnDecision]),
					Fields: itemFields(item, artifact.ColumnProposal, artifact.ColumnReason),
				})
			}
			b.view.Needs = append(b.view.Needs, Group{
				Title: "Open decisions", Agent: true, Entries: entries, LongFields: true,
			})
		}
		if len(made) > 0 {
			var entries []Entry
			for _, item := range made {
				entries = append(entries, Entry{
					ID: entryID(item, false), Text: strings.TrimSpace(item.Fields[artifact.ColumnDecision]),
					Fields: itemFields(item, artifact.ColumnProposal),
				})
			}
			madeDecisions = append(madeDecisions, Group{
				Title: "Decisions already made", Agent: true, Entries: entries,
			})
		}
	}

	var summary, approach, phases, notPlanned []Group
	assumptions := b.assumptionsGroups()
	if g, ok := b.summaryGroup(artifact.PhasePlan); ok {
		summary = append(summary, g)
	}

	approachText, approachProblem := b.sectionText(artifact.PhasePlan, "Approach")
	if approachProblem != nil {
		approach = append(approach, textProblemGroup("Approach", approachProblem))
	} else {
		intro, headings := markdown.Intro(approachText)
		note := ""
		if len(headings) > 0 {
			note = "plan.md has more: " + strings.Join(headings, ", ")
		}
		if strings.TrimSpace(intro) != "" || note != "" {
			approach = append(approach, Group{
				Title: "Approach", Agent: true, Text: intro, Note: note,
			})
		}
	}

	phaseSection := b.items(artifact.PhasePlan, "Phases and steps")
	if phaseSection.Problem != nil {
		phases = append(phases, problemGroup(phaseSection))
	} else {
		var entries []Entry
		for _, item := range phaseSection.Items {
			steps := len(item.Items)
			stepText := fmt.Sprintf("%d steps", steps)
			if steps == 1 {
				stepText = "1 step"
			}
			text := fmt.Sprintf("%s (%s)", strings.TrimSpace(item.Fields[artifact.ColumnGoal]), stepText)
			if item.Remark != "" {
				text = fmt.Sprintf("%s (%s, %s)", strings.TrimSpace(item.Fields[artifact.ColumnGoal]), item.Remark, stepText)
			}
			entries = append(entries, Entry{ID: entryID(item, false), Text: text})
		}
		if len(entries) > 0 {
			phases = append(phases, Group{Title: "Phases", Agent: true, Entries: entries})
		}
	}

	notPlannedSection := b.items(artifact.PhasePlan, "Not planned")
	if notPlannedSection.Problem != nil {
		notPlanned = append(notPlanned, problemGroup(notPlannedSection))
	} else {
		var entries []Entry
		for _, item := range notPlannedSection.Items {
			text := item.ID
			if reason := strings.TrimSpace(item.Fields[artifact.ColumnReason]); reason != "" {
				text += ": " + reason
			}
			entries = append(entries, Entry{Text: text})
		}
		if len(entries) > 0 {
			notPlanned = append(notPlanned, Group{Title: "Not planned", Agent: true, Entries: entries})
		}
	}

	b.view.More = append(b.view.More, summary...)
	b.view.More = append(b.view.More, approach...)
	b.view.More = append(b.view.More, phases...)
	b.view.More = append(b.view.More, madeDecisions...)
	b.view.More = append(b.view.More, assumptions...)
	b.view.More = append(b.view.More, notPlanned...)
}
