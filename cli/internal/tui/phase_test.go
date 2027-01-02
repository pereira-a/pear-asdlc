package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
	"github.com/pereira-a/pear-asdlc/cli/internal/outline"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

func pageFromContent(t *testing.T, phase artifact.Phase, content, state string, symbol pipeline.State) app.PhasePage {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, phase.File()), []byte(content), 0o644))
	docs, err := artifact.ReadDocuments(dir)
	require.NoError(t, err)
	doc := docs[phase]
	require.NotNil(t, doc)
	out := outline.Read(doc)
	version := 0
	model := ""
	for _, field := range doc.Fields() {
		switch field.Name {
		case "version":
			version, _ = strconv.Atoi(strings.TrimSpace(field.Value))
		case "model":
			model = strings.TrimSpace(field.Value)
		}
	}
	return app.PhasePage{
		Phase: phase, Exists: doc.Exists(), Version: version, Model: model,
		Path: filepath.Join(dir, phase.File()), State: state, Symbol: symbol,
		Outline: out,
	}
}

func planFiveDecisions() string {
	return `---
task_id: M11
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
decisions_for_review: 5
phases: 1
steps: 2
model: claude-opus-5-6
---

# Plan: Markdown with goldmark

<All text in ASD-STE100.>

## Summary

goldmark replaces the parser in cli/internal/markdown. The API of the package stays almost the same, so most callers do not change.

## Decisions for review

| ID   | Decision | Proposal | Reason |
|------|----------|----------|--------|
| DR-1 | What does pear show for a table without rows? (Q-2) | Proposal one. | Reason one. |
| DR-2 | Do you accept the differences of the task? | Proposal two. | Reason two. |
| DR-3 | Do you accept the differences that the task does not list? | Proposal three is long enough to show on its own line below the label. | Reason three explains why. |
| DR-4 | What occurs if the title in pr.md is not exactly one code span? | Proposal four. | Reason four. |
| DR-5 | How does the baseline check run? (Q-1, RQ-2) | Proposal five. | Reason five. |

## Phases and steps

### P-1: First phase

| Step | Instruction | Files | Serves |
|------|-------------|-------|--------|
| S-1 | First step | a.go | AC-1 |
| S-2 | Second step | b.go | AC-2 |

**Verify:** Run go test ./...
**Expected result:** All pass.

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial plan |
`
}

func overviewForPages(title string, pages ...app.PhasePage) app.Overview {
	ov := overviewPlan()
	ov.Title = title
	filled := map[artifact.Phase]app.PhasePage{}
	for _, page := range pages {
		filled[page.Phase] = page
	}
	var all []app.PhasePage
	for _, phase := range artifact.Phases() {
		page, ok := filled[phase]
		if !ok {
			page = app.PhasePage{Phase: phase, State: string(phase)}
		}
		all = append(all, page)
	}
	ov.Pages = all
	return ov
}

func newTestPhaseScreen(width, height int, ov app.Overview, phase artifact.Phase, color bool) *phaseScreen {
	ovs := newTestOverviewScreen(width, height, ov, color)
	ps := ovs.phaseScreen(phase)
	ps.update(tea.WindowSizeMsg{Width: width, Height: height})
	return ps
}

func newTestPhaseRoot(t *testing.T, ov app.Overview, st styles) *rootModel {
	t.Helper()
	m := newTestOverviewRoot(t, 120, 34, ov, st)
	ovs := m.topScreen().(*overviewScreen)
	ps := ovs.phaseScreen(artifact.PhasePlan)
	ps.update(tea.WindowSizeMsg{Width: 120, Height: 34})
	m.screens = append(m.screens, ps)
	return m
}

func phaseBody(s *phaseScreen, width, height int) string {
	return ansi.Strip(s.view(width, height))
}

func selectPhaseNode(t *testing.T, s *phaseScreen, match func(*phaseNode) bool) {
	t.Helper()
	layout := s.currentLayout()
	for i, row := range layout.rows {
		if row.node != nil && match(row.node) {
			s.cursorPos = i
			s.cursorKey = row.key
			return
		}
	}
	t.Fatal("phase node not found")
}

func TestPhaseDecisionsClosedAndOpen(t *testing.T) {
	page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
	body := phaseBody(s, 120, s.bodyHeight())
	for i := 1; i <= 5; i++ {
		assert.Contains(t, body, "DR-"+strconv.Itoa(i))
	}
	assert.NotContains(t, body, "Proposal one.")
	assert.NotContains(t, body, "Reason three")

	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
	s.handleKey(keyCode(tea.KeyEnter))
	body = phaseBody(s, 120, s.bodyHeight())
	assert.Contains(t, body, "Proposal")
	assert.Contains(t, body, "Proposal three is long enough")
	assert.Contains(t, body, "Reason")
	assert.Contains(t, body, "Reason three explains why.")
	assert.Contains(t, body, "DR-3")
	assert.NotContains(t, body, "Proposal one.")
	assert.NotContains(t, body, "Proposal two.")
}

func TestPhaseWrapsAtEightyColumns(t *testing.T) {
	longReason := strings.Repeat("word ", 120)
	word := strings.Repeat("x", 200)
	content := strings.Replace(planFiveDecisions(), "Reason three explains why.", longReason+word, 1)
	page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(80, 24, ov, artifact.PhasePlan, false)
	s.handleKey(keyText('z'))
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
	seen := collectAllPhaseLines(s, 80)
	for line := range strings.SplitSeq(seen, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80)
	}
	every := collectEveryPhaseLine(s, 80)
	compact := strings.NewReplacer(" ", "", "\n", "").Replace(every)
	assert.Contains(t, compact, "wordword")
	assert.Contains(t, compact, word)
}

func collectAllPhaseLines(s *phaseScreen, width int) string {
	height := s.bodyHeight()
	seen := map[string]bool{}
	var out []string
	add := func() {
		body := phaseBody(s, width, height)
		for line := range strings.SplitSeq(body, "\n") {
			line = strings.TrimRight(strings.ReplaceAll(line, "┃", ""), " ")
			if !seen[line] {
				seen[line] = true
				out = append(out, line)
			}
		}
	}
	add()
	lastOffset, lastPos := -1, -1
	for range 2000 {
		s.handleKey(keyCode(tea.KeyDown))
		if s.offset == lastOffset && s.cursorPos == lastPos {
			break
		}
		lastOffset, lastPos = s.offset, s.cursorPos
		add()
	}
	lastOffset, lastPos = -1, -1
	for range 2000 {
		s.handleKey(keyCode(tea.KeyUp))
		if s.offset == lastOffset && s.cursorPos == lastPos {
			break
		}
		lastOffset, lastPos = s.offset, s.cursorPos
		add()
	}
	return strings.Join(out, "\n")
}

// wordCollector collects the distinct words of an outline.
type wordCollector struct {
	seen  map[string]bool
	words []string
}

func (c *wordCollector) add(text string) {
	text = markdown.Plain(text)
	for word := range strings.FieldsSeq(text) {
		word = strings.Trim(word, "|*_`#>[]():.,;")
		if word == "" || word == "None" || word == "None." || c.seen[word] {
			continue
		}
		c.seen[word] = true
		c.words = append(c.words, word)
	}
}

func fileWords(body string) []string {
	c := &wordCollector{seen: map[string]bool{}}
	for _, block := range markdown.Blocks(body) {
		if block.Kind == markdown.KindTable {
			for _, row := range block.Rows {
				for _, cell := range row {
					c.add(cell)
				}
			}
			continue
		}
		c.add(block.Text)
	}
	return c.words
}

func bodyFromContent(t *testing.T, phase artifact.Phase, content string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, phase.File()), []byte(content), 0o644))
	docs, err := artifact.ReadDocuments(dir)
	require.NoError(t, err)
	return docs[phase].Body()
}

func TestPhaseAllText(t *testing.T) {
	type source struct {
		name    string
		phase   artifact.Phase
		content string
	}
	var sources []source
	for _, phase := range artifact.Phases() {
		path := filepath.Join("..", "..", "..", "skills", "pear-"+string(phase), "assets", phase.File())
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		sources = append(sources, source{"template/" + phase.File(), phase, string(data)})
	}
	sources = append(sources, source{"summary-variants/plan.md", artifact.PhasePlan, `---
task_id: PROJ-123
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
phases: 0
steps: 0
decisions_for_review: 0
---

# Plan: summary variants

## Summary

Summary text before the table.

| Key | Value |
|-----|-------|
| speedrow | second value |

### Inner heading

Inner text under the heading.

# Second top heading

Second top text.

## Approach

Approach text.
`})
	for _, task := range []string{"finished-task", "ran-task", "failed-task"} {
		dir := filepath.Join("..", "artifact", "testdata", task)
		for _, phase := range artifact.Phases() {
			data, err := os.ReadFile(filepath.Join(dir, phase.File()))
			if err != nil {
				continue
			}
			sources = append(sources, source{task + "/" + phase.File(), phase, string(data)})
		}
	}
	for _, tc := range sources {
		t.Run(tc.name, func(t *testing.T) {
			page := pageFromContent(t, tc.phase, tc.content, string(tc.phase)+" done", pipeline.StateDone)
			ov := overviewForPages("Task", page)
			s := newTestPhaseScreen(120, 34, ov, tc.phase, false)
			s.handleKey(keyText('z'))
			seen := collectAllPhaseLines(s, 120)
			var missing []string
			for _, word := range fileWords(bodyFromContent(t, tc.phase, tc.content)) {
				if !strings.Contains(seen, word) {
					missing = append(missing, word)
				}
			}
			assert.Empty(t, missing, "missing words")
		})
	}
}

func summaryFortyLines() string {
	var b strings.Builder
	for i := 1; i <= 40; i++ {
		if i > 1 {
			b.WriteString("<br>")
		}
		b.WriteString("summary-line-")
		b.WriteString(strconv.Itoa(i))
	}
	return b.String()
}

func TestPhaseScrollsThroughTallItemAndSummary(t *testing.T) {
	t.Run("item of 40 lines in a body of 14", func(t *testing.T) {
		var reason strings.Builder
		for i := 1; i <= 40; i++ {
			if i > 1 {
				reason.WriteString("<br>")
			}
			reason.WriteString("item-line-")
			reason.WriteString(strconv.Itoa(i))
		}
		content := strings.Replace(planFiveDecisions(), "Reason three explains why.", reason.String(), 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 19, ov, artifact.PhasePlan, false)
		require.Equal(t, 14, s.bodyHeight())
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
		s.handleKey(keyCode(tea.KeyEnter))
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
		seen := collectAllPhaseLines(s, 120)
		for i := 1; i <= 40; i++ {
			assert.Contains(t, seen, "item-line-"+strconv.Itoa(i))
		}
	})

	t.Run("summary of 40 lines in a body of 14", func(t *testing.T) {
		content := strings.Replace(planFiveDecisions(),
			"goldmark replaces the parser in cli/internal/markdown. The API of the package stays almost the same, so most callers do not change.",
			summaryFortyLines(), 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 19, ov, artifact.PhasePlan, false)
		require.Equal(t, 14, s.bodyHeight())
		seen := collectAllPhaseLines(s, 120)
		for i := 1; i <= 40; i++ {
			assert.Contains(t, seen, "summary-line-"+strconv.Itoa(i))
		}
	})
}

func TestPhaseAllTextEscapes(t *testing.T) {
	content := strings.Replace(planFiveDecisions(), "model: claude-opus-5-6", "model: \"\\e[31mmodel\"", 1)
	content = strings.Replace(content, "What does pear show for a table without rows? (Q-2)", "What \x1b]52;c;abc\x07does pear show? (Q-2)", 1)
	content = strings.Replace(content, "Proposal one.", "Proposal \x1b[2Jone.", 1)
	content = strings.Replace(content, "goldmark replaces the parser", "goldmark \x1b[31mreplaces\x1b[0m the parser", 1)
	content = strings.Replace(content, "| 1 | Initial plan |", "| 1 | Initial \x1b]52;c;abc\x07plan |", 1)
	page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(120, 80, ov, artifact.PhasePlan, true)
	s.handleKey(keyText('z'))
	out := s.view(120, s.bodyHeight())
	assert.NotContains(t, out, "\x1b]")
	assert.NotContains(t, out, "\x1b[2J")
	for _, want := range []string{"model", "What does pear show?", "Proposal one.", "goldmark replaces", "Initial plan"} {
		assert.Contains(t, ansi.Strip(out), want)
	}

	raw := "---\ntask_id: M11\n\x1b[2J\x1b]52;c;abc\x07"
	broken := app.PhasePage{
		Phase: artifact.PhasePlan, Exists: true, Path: filepath.Join(t.TempDir(), "plan.md"),
		State: "plan", Problem: "bad \x1b[31mraw", Raw: raw,
	}
	brokenOv := overviewForPages("Markdown with goldmark", broken)
	brokenScreen := newTestPhaseScreen(120, 40, brokenOv, artifact.PhasePlan, true)
	brokenOut := brokenScreen.view(120, brokenScreen.bodyHeight())
	assert.NotContains(t, brokenOut, "\x1b]")
	assert.NotContains(t, brokenOut, "\x1b[2J")
	assert.Contains(t, ansi.Strip(brokenOut), "task_id: M11")
}

func TestPhaseEscapeInChildColumnName(t *testing.T) {
	content := "---\ntask_id: M11\nphase: plan\nversion: 1\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: pending\ndecisions_for_review: 0\nphases: 0\nsteps: 0\n---\n\n## Custom\n\n### Group\n\n| Na\x1b[31mme | Value |\n|----|----|\n| speedrow | x |\n"
	page := pageFromContent(t, artifact.PhasePlan, content, "plan done", pipeline.StateDone)
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
	s.handleKey(keyText('z'))
	out := s.view(120, s.bodyHeight())
	assert.NotContains(t, out, "\x1b[31m")
	assert.Contains(t, ansi.Strip(out), "name")
}

func TestPhaseBrokenAndMissingArtifact(t *testing.T) {
	t.Run("broken artifact shows reason and raw text", func(t *testing.T) {
		content := "---\ntask_id: M11\n"
		page := app.PhasePage{
			Phase: artifact.PhasePlan, Exists: true, Path: filepath.Join(t.TempDir(), "plan.md"),
			State: "plan", Problem: `no frontmatter between two "---" lines`, Raw: content,
		}
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		body := phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, `no frontmatter between two "---" lines`)
		assert.Contains(t, body, "task_id: M11")
	})

	t.Run("missing artifact says so in the last line", func(t *testing.T) {
		ov := overviewForPages("Markdown with goldmark")
		ov.Pages[3] = app.PhasePage{Phase: artifact.PhaseImplement, Exists: false, State: "implement"}
		root := newTestOverviewRoot(t, 120, 34, ov, newStyles(false))
		_, cmd := root.Update(keyText('4'))
		require.NotNil(t, cmd)
		msg := cmd()
		_, cmd = root.Update(msg)
		require.NotNil(t, cmd)
		root.Update(cmd())
		assert.Contains(t, lastLineOf(ansi.Strip(root.View().Content)), "implement has not started yet.")
	})
}

func TestPhaseZAndSwitching(t *testing.T) {
	page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
	ingestContent := `---
task_id: M11
phase: ingest
version: 1
status: complete
gate: pass
open_questions: 0
blocking_questions: 0
assumptions: 0
---

## Summary

Ingest summary.
`
	ingest := pageFromContent(t, artifact.PhaseIngest, ingestContent, "ingest done", pipeline.StateDone)
	ov := overviewForPages("Markdown with goldmark", page, ingest)
	s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
	s.handleKey(keyText('z'))
	for _, node := range allPhaseNodes(s.tree) {
		assert.True(t, s.isOpen(node), node.key)
	}
	s.handleKey(keyText('z'))
	for _, node := range allPhaseNodes(s.tree) {
		assert.False(t, s.isOpen(node), node.key)
	}

	root := newTestPhaseRoot(t, ov, newStyles(false))
	phase := root.topScreen().(*phaseScreen)
	selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-3" })
	phase.handleKey(keyCode(tea.KeyEnter))
	openKey := phase.cursorKey
	_, cmd := root.Update(keyText('1'))
	require.NotNil(t, cmd)
	msg := cmd()
	_, cmd = root.Update(msg)
	executeCmd(cmd)
	assert.Equal(t, artifact.PhaseIngest, root.topScreen().(*phaseScreen).phase)
	_, cmd = root.Update(keyText('3'))
	require.NotNil(t, cmd)
	msg = cmd()
	_, cmd = root.Update(msg)
	executeCmd(cmd)
	phase = root.topScreen().(*phaseScreen)
	assert.Equal(t, artifact.PhasePlan, phase.phase)
	assert.Equal(t, openKey, phase.cursorKey)
	assert.True(t, phase.isOpen(phase.currentRowNode()))
	_, _ = root.Update(keyText('0'))
	assert.IsType(t, &overviewScreen{}, root.topScreen())
}

func (m *phaseScreen) currentRowNode() *phaseNode {
	row, pos := m.currentRow()
	if pos < 0 {
		return nil
	}
	return row.node
}

func collectEveryPhaseLine(s *phaseScreen, width int) string {
	height := s.bodyHeight()
	var out []string
	add := func() {
		body := phaseBody(s, width, height)
		for line := range strings.SplitSeq(body, "\n") {
			out = append(out, strings.TrimRight(strings.ReplaceAll(line, "┃", ""), " "))
		}
	}
	add()
	lastOffset, lastPos := -1, -1
	for range 2000 {
		s.handleKey(keyCode(tea.KeyDown))
		if s.offset == lastOffset && s.cursorPos == lastPos {
			break
		}
		lastOffset, lastPos = s.offset, s.cursorPos
		add()
	}
	lastOffset, lastPos = -1, -1
	for range 2000 {
		s.handleKey(keyCode(tea.KeyUp))
		if s.offset == lastOffset && s.cursorPos == lastPos {
			break
		}
		lastOffset, lastPos = s.offset, s.cursorPos
		add()
	}
	return strings.Join(out, "\n")
}

func sevenDecisionsPlan() string {
	rows := strings.Builder{}
	for i := 1; i <= 7; i++ {
		rows.WriteString("| DR-" + strconv.Itoa(i) + " | Decision " + strconv.Itoa(i) +
			" | Proposal " + strconv.Itoa(i) + " is long enough to show below the label in the open item. | Reason " +
			strconv.Itoa(i) + " is here. |\n")
	}
	return `---
task_id: M11
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
decisions_for_review: 7
phases: 0
steps: 0
---

## Summary

Summary for seven decisions.

## Decisions for review

| ID | Decision | Proposal | Reason |
|----|----------|----------|--------|
` + rows.String()
}

func TestOverviewOpensPhaseWithItemAndMore(t *testing.T) {
	page := pageFromContent(t, artifact.PhasePlan, sevenDecisionsPlan(), "plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)

	t.Run("enter on 2 more opens the phase with needs sections open", func(t *testing.T) {
		root := newTestOverviewRoot(t, 120, 34, ov, newStyles(false))
		overview := root.topScreen().(*overviewScreen)
		opened := overview.phaseScreen(artifact.PhasePlan)
		selectPhaseNode(t, opened, func(n *phaseNode) bool { return n.section && n.title == "Open decisions" })
		opened.handleKey(keyCode(tea.KeyEnter))
		assert.False(t, opened.isOpen(opened.findSectionByTitle("Open decisions")))
		selectOverviewRow(t, overview, "more")
		assert.Contains(t, lastLineOf(ansi.Strip(root.View().Content)), "enter open")
		assert.Contains(t, lastLineOf(ansi.Strip(root.View().Content)), "1-6 phase")

		_, cmd := root.Update(keyCode(tea.KeyEnter))
		require.NotNil(t, cmd)
		msg := cmd()
		_, cmd = root.Update(msg)
		executeCmd(cmd)
		phase, ok := root.topScreen().(*phaseScreen)
		require.True(t, ok)
		assert.Equal(t, artifact.PhasePlan, phase.phase)
		var section *phaseNode
		for _, node := range phase.tree.sections {
			if node.title == "Open decisions" {
				section = node
			}
		}
		require.NotNil(t, section)
		assert.True(t, phase.isOpen(section))
		body := phaseBody(phase, 120, phase.bodyHeight())
		assert.Contains(t, body, "DR-7")
	})

	t.Run("enter on an item opens the phase with that item expanded", func(t *testing.T) {
		root := newTestOverviewRoot(t, 120, 34, ov, newStyles(false))
		overview := root.topScreen().(*overviewScreen)
		selectOverviewRow(t, overview, "item:DR-3")
		_, cmd := root.Update(keyCode(tea.KeyEnter))
		require.NotNil(t, cmd)
		msg := cmd()
		_, cmd = root.Update(msg)
		executeCmd(cmd)
		phase, ok := root.topScreen().(*phaseScreen)
		require.True(t, ok)
		require.NotNil(t, phase.currentRowNode())
		assert.Equal(t, "DR-3", phase.currentRowNode().id)
		assert.True(t, phase.isOpen(phase.currentRowNode()))
		body := phaseBody(phase, 120, phase.bodyHeight())
		assert.Contains(t, body, "Proposal 3 is long enough")
	})

	t.Run("enter on the state row and a phase row opens the phase", func(t *testing.T) {
		for _, id := range []string{"state", "phase:plan"} {
			root := newTestOverviewRoot(t, 120, 34, ov, newStyles(false))
			overview := root.topScreen().(*overviewScreen)
			selectOverviewRow(t, overview, id)
			_, cmd := root.Update(keyCode(tea.KeyEnter))
			require.NotNil(t, cmd, id)
			_, cmd = root.Update(cmd())
			executeCmd(cmd)
			phase, ok := root.topScreen().(*phaseScreen)
			require.True(t, ok, id)
			assert.Equal(t, artifact.PhasePlan, phase.phase, id)
		}
	})

	t.Run("item that is not in the artifact opens only the phase", func(t *testing.T) {
		missing := app.NeedItem{ID: "bbbbbbb", Text: "later (you)", Phase: artifact.PhaseVerify, Lookup: "bbbbbbb"}
		custom := ov
		custom.Needs = []app.NeedItem{missing}
		custom.More = 0
		verify := pageFromContent(t, artifact.PhaseVerify, `---
task_id: M11
phase: verify
version: 1
based_on_plan_version: 1
based_on_implement_version: 1
status: complete
verdict: GO
blockers: 0
notes: 0
verified_commit: abc1234
---

## Summary

Verify summary.
`, "verify GO, needs your review", pipeline.StateNeedsReview)
		custom = overviewForPages("Markdown with goldmark", page, verify)
		custom.Needs = []app.NeedItem{missing}
		root := newTestOverviewRoot(t, 120, 34, custom, newStyles(false))
		overview := root.topScreen().(*overviewScreen)
		selectOverviewRow(t, overview, "item:bbbbbbb")
		_, cmd := root.Update(keyCode(tea.KeyEnter))
		require.NotNil(t, cmd)
		_, cmd = root.Update(cmd())
		executeCmd(cmd)
		phase, ok := root.topScreen().(*phaseScreen)
		require.True(t, ok)
		assert.Equal(t, artifact.PhaseVerify, phase.phase)
	})
}

func typeSearch(t *testing.T, s *phaseScreen, text string) {
	t.Helper()
	s.handleKey(keyText('/'))
	require.True(t, s.typing())
	assert.Contains(t, s.prompt(), "Search: ")
	for _, r := range text {
		s.handleKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	s.handleKey(keyCode(tea.KeyEnter))
}

func TestPhaseSearch(t *testing.T) {
	t.Run("no match", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		typeSearch(t, s, "zzz")
		assert.Contains(t, s.prompt(), `No match for "zzz".`)
	})

	t.Run("match in a closed section opens it", func(t *testing.T) {
		content := strings.Replace(planFiveDecisions(), "## Phases and steps", "## Approach\n\nUniqueApproachWord is here.\n\n## Phases and steps", 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		typeSearch(t, s, "uniqueapproachword")
		assert.Contains(t, s.prompt(), `"uniqueapproachword" 1 of 1`)
		var approach *phaseNode
		for _, node := range s.tree.sections {
			if node.title == "Approach" {
				approach = node
			}
		}
		require.NotNil(t, approach)
		assert.True(t, s.isOpen(approach))
		assert.Contains(t, phaseBody(s, 120, s.bodyHeight()), "UniqueApproachWord")
	})

	t.Run("match at line 30 of an item scrolls to it", func(t *testing.T) {
		var reason strings.Builder
		for i := 1; i <= 40; i++ {
			if i > 1 {
				reason.WriteString("<br>")
			}
			reason.WriteString("line-")
			reason.WriteString(strconv.Itoa(i))
		}
		content := strings.Replace(planFiveDecisions(), "Reason three explains why.", reason.String(), 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(80, 24, ov, artifact.PhasePlan, false)
		typeSearch(t, s, "line-30")
		assert.Contains(t, s.prompt(), `"line-30" 1 of 1`)
		require.NotNil(t, s.currentRowNode())
		assert.Equal(t, "DR-3", s.currentRowNode().id)
		assert.True(t, s.isOpen(s.currentRowNode()))
		assert.Contains(t, phaseBody(s, 80, s.bodyHeight()), "line-30")
		highlights := s.currentHighlights(s.currentLayout())
		assert.NotEmpty(t, highlights)
	})

	t.Run("next and previous wrap around", func(t *testing.T) {
		content := strings.Replace(planFiveDecisions(), "## Decisions for review", "## Approach\n\nneedle one and needle two.\n\n## Decisions for review", 1)
		content = strings.Replace(content, "Proposal five.", "Proposal needle five.", 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, true)
		typeSearch(t, s, "needle")
		assert.Contains(t, s.prompt(), `"needle" 1 of 3`)
		s.handleKey(keyText('n'))
		assert.Contains(t, s.prompt(), `"needle" 2 of 3`)
		s.handleKey(keyText('n'))
		assert.Contains(t, s.prompt(), `"needle" 3 of 3`)
		s.handleKey(keyText('n'))
		assert.Contains(t, s.prompt(), `"needle" 1 of 3`)
		s.handleKey(keyText('p'))
		assert.Contains(t, s.prompt(), `"needle" 3 of 3`)
		body := phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, "needle")
	})

	t.Run("match across two lines and after a hyphen", func(t *testing.T) {
		matches := matchText("node", []string{strings.Repeat("x ", 35) + "alpha", "beta"}, "alpha beta")
		require.Len(t, matches, 1)
		assert.Len(t, matches[0].segments, 2)
		hyphen := matchText("node", []string{"See AC-", "7 for details"}, "ac-7")
		require.Len(t, hyphen, 1)
		assert.Len(t, hyphen[0].segments, 2)
	})

	t.Run("search again with new data keeps the place", func(t *testing.T) {
		content := strings.Replace(planFiveDecisions(), "Proposal one.", "Proposal alpha one.", 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		typeSearch(t, s, "alpha")
		assert.Contains(t, s.prompt(), `"alpha" 1 of 1`)
		updated := strings.Replace(planFiveDecisions(), "Proposal one.", "Proposal alpha one.", 1)
		updated = strings.Replace(updated, "Proposal five.", "Proposal alpha five.", 1)
		nextPage := pageFromContent(t, artifact.PhasePlan, updated, "plan needs your review", pipeline.StateNeedsReview)
		next := overviewForPages("Markdown with goldmark", nextPage)
		s.overview.ov = next
		s.update(overviewMsg{owner: s.overview, ov: next})
		assert.Contains(t, s.prompt(), `"alpha" 1 of 2`)
	})

	t.Run("esc ends search before it goes back", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		root := newTestPhaseRoot(t, ov, newStyles(false))
		phase := root.topScreen().(*phaseScreen)
		typeSearch(t, phase, "goldmark")
		assert.True(t, phase.searchActive)
		root.Update(keyCode(tea.KeyEsc))
		assert.Len(t, root.screens, 3)
		assert.False(t, phase.searchActive)
		root.Update(keyCode(tea.KeyEsc))
		assert.Len(t, root.screens, 2)
		assert.IsType(t, &overviewScreen{}, root.topScreen())
	})

	t.Run("quotes in the query are not escaped", func(t *testing.T) {
		content := strings.Replace(planFiveDecisions(), "Reason three explains why.", `say "hello" reason.`, 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		typeSearch(t, s, `"hello"`)
		assert.NotContains(t, s.prompt(), `\"`)
		assert.Contains(t, s.prompt(), `""hello""`)
	})

	t.Run("finds text above the sections", func(t *testing.T) {
		content := strings.Replace(planFiveDecisions(), "goldmark replaces the parser", "uniqueSummaryWord calls callers", 1)
		content = strings.Replace(content, "| 1 | Initial plan |", "| 1 | UniqueChangeWord |", 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		page.Facts = []string{"UniqueFactWord  value"}
		ov := overviewForPages("Markdown with goldmark", page)
		for _, query := range []string{"uniqueSummaryWord", "calls", "UniqueFactWord", "UniqueChangeWord"} {
			s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
			typeSearch(t, s, query)
			assert.Contains(t, s.prompt(), "1 of 1", query)
			assert.NotEmpty(t, s.currentHighlights(s.currentLayout()), query)
		}
	})

	t.Run("finds the original text of a broken file and scrolls to it", func(t *testing.T) {
		var raw strings.Builder
		for i := 1; i <= 60; i++ {
			fmt.Fprintf(&raw, "raw line %02d\n", i)
		}
		raw.WriteString("rawneedle at the bottom\n")
		page := app.PhasePage{
			Phase: artifact.PhasePlan, Exists: true, Path: "/project/plan.md",
			State: "plan", Problem: `no frontmatter between two "---" lines`, Raw: raw.String(),
		}
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(80, 24, ov, artifact.PhasePlan, false)
		typeSearch(t, s, "rawneedle")
		assert.Contains(t, s.prompt(), `"rawneedle" 1 of 1`)
		assert.Contains(t, phaseBody(s, 80, s.bodyHeight()), "rawneedle at the bottom")
	})

	t.Run("matches are in screen order", func(t *testing.T) {
		content := strings.Replace(planFiveDecisions(), "goldmark replaces the parser", "orderword in the summary", 1)
		content = strings.Replace(content, "Reason one.", "Reason one orderword.", 1)
		content = strings.Replace(content, "| 1 | Initial plan |", "| 1 | orderword change |", 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 40, ov, artifact.PhasePlan, false)
		typeSearch(t, s, "orderword")
		assert.Contains(t, s.prompt(), `"orderword" 1 of 3`)
		assert.True(t, s.matches[0].absolute)
		assert.False(t, s.matches[1].absolute)
		assert.False(t, s.matches[2].absolute)
		s.handleKey(keyText('n'))
		assert.Contains(t, s.prompt(), `"orderword" 2 of 3`)
	})

	t.Run("empty search ends the search", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		s.handleKey(keyText('/'))
		s.handleKey(keyCode(tea.KeyEnter))
		assert.False(t, s.searching)
		assert.False(t, s.searchActive)
		assert.Empty(t, s.prompt())
	})

	t.Run("n and p without search say to search first", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		assert.Equal(t, "Search first, with /.", noticeText(t, s.handleKey(keyText('n'))))
		assert.Equal(t, "Search first, with /.", noticeText(t, s.handleKey(keyText('p'))))
	})
}

func ingestWithAC2() string {
	return `---
task_id: M11
phase: ingest
version: 1
status: complete
gate: pass
open_questions: 0
blocking_questions: 0
assumptions: 0
---

## Summary

Ingest summary.

## Acceptance criteria

| ID | Criterion (verbatim) | Status | Testable | Note |
|----|----------------------|--------|----------|------|
| AC-2 | Retry works for AC-2. | active | yes | |
`
}

func verifyWithAC2() string {
	return `---
task_id: M11
phase: verify
version: 1
based_on_plan_version: 1
based_on_implement_version: 1
status: complete
verdict: GO
blockers: 0
notes: 0
verified_commit: abc1234
---

## Summary

Verify summary.

## Acceptance criteria

| AC | Verdict | Notes |
|----|---------|-------|
| AC-2 | met | The test passes. |
`
}

func TestPhaseLinks(t *testing.T) {
	t.Run("no IDs and an ID defined nowhere", func(t *testing.T) {
		content := strings.Replace(planFiveDecisions(), "## Decisions for review", "## Approach\n\nSee V-9 for details.\n\n## Decisions for review", 1)
		page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-2" })
		assert.Equal(t, "This item names no other ID.", noticeText(t, s.handleKey(keyText('g'))))
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.section && n.title == "Approach" })
		assert.Equal(t, "No item has the ID V-9.", noticeText(t, s.handleKey(keyText('g'))))
	})

	t.Run("list goes to an item in another phase and esc comes back", func(t *testing.T) {
		planContent := strings.Replace(planFiveDecisions(), "Reason one.", "Reason one refers to AC-2.", 1)
		plan := pageFromContent(t, artifact.PhasePlan, planContent, "plan needs your review", pipeline.StateNeedsReview)
		ingest := pageFromContent(t, artifact.PhaseIngest, ingestWithAC2(), "ingest done", pipeline.StateDone)
		verify := pageFromContent(t, artifact.PhaseVerify, verifyWithAC2(), "verify GO, needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", plan, ingest, verify)
		root := newTestPhaseRoot(t, ov, newStyles(false))
		phase := root.topScreen().(*phaseScreen)
		selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-1" })

		_, cmd := root.Update(keyText('g'))
		require.NotNil(t, cmd)
		root.Update(cmd())
		require.NotNil(t, root.dlg)
		require.Len(t, root.dlg.rows, 2)
		assert.Contains(t, ansi.Strip(strings.Join(root.dlg.view(120, 34), "\n")), "AC-2")
		assert.Contains(t, root.dlg.rows[0].key, "ingest")
		assert.Contains(t, root.dlg.rows[1].key, "verify")

		root.Update(keyCode(tea.KeyDown))
		_, cmd = root.Update(keyCode(tea.KeyEnter))
		require.NotNil(t, cmd)
		assert.Nil(t, root.dlg)
		msg := cmd()
		_, cmd = root.Update(msg)
		executeCmd(cmd)
		target, ok := root.topScreen().(*phaseScreen)
		require.True(t, ok)
		assert.Equal(t, artifact.PhaseVerify, target.phase)
		require.NotNil(t, target.currentRowNode())
		assert.Equal(t, "AC-2", target.currentRowNode().id)
		assert.True(t, target.isOpen(target.currentRowNode()))

		_, _ = root.Update(keyCode(tea.KeyEsc))
		back, ok := root.topScreen().(*phaseScreen)
		require.True(t, ok)
		assert.Equal(t, artifact.PhasePlan, back.phase)
		require.NotNil(t, back.currentRowNode())
		assert.Equal(t, "DR-1", back.currentRowNode().id)
		assert.Len(t, root.screens, 3)

		root.Update(keyCode(tea.KeyEsc))
		assert.Len(t, root.screens, 2)
		assert.IsType(t, &overviewScreen{}, root.topScreen())
	})

	t.Run("digits forget the trail", func(t *testing.T) {
		plan := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
		ingest := pageFromContent(t, artifact.PhaseIngest, ingestWithAC2(), "ingest done", pipeline.StateDone)
		ov := overviewForPages("Markdown with goldmark", plan, ingest)
		root := newTestPhaseRoot(t, ov, newStyles(false))
		phase := root.topScreen().(*phaseScreen)
		phase.pushTrail()
		require.Len(t, phase.overview.trail, 1)
		_, cmd := root.Update(keyText('1'))
		require.NotNil(t, cmd)
		assert.Empty(t, phase.overview.trail)
	})

	t.Run("a long ID list scrolls", func(t *testing.T) {
		rows := make([]dialogRow, 40)
		for i := range rows {
			rows[i] = dialogRow{key: "ID-" + strconv.Itoa(i+1), desc: "row"}
		}
		dlg := &dialog{
			title: "IDs", rows: rows, footer: "enter go   esc close",
			onEnter: func(int) tea.Cmd { return nil },
		}
		first := dlg.view(80, 24)
		assert.Contains(t, ansi.Strip(strings.Join(first, "\n")), "ID-1")
		assert.NotContains(t, ansi.Strip(strings.Join(first, "\n")), "ID-40")
		dlg.move(39, 24)
		last := dlg.view(80, 24)
		assert.Contains(t, ansi.Strip(strings.Join(last, "\n")), "ID-40")
		assert.NotContains(t, ansi.Strip(strings.Join(last, "\n")), "ID-1")
	})
}

func planWithDecisions(version int, proposalOne, proposalTwo string, decidedThree, extraFour bool, changelog string) string {
	openCount := 3
	if decidedThree {
		openCount = 2
	}
	if extraFour {
		openCount++
	}
	rows := "| DR-1 | Decision one | " + proposalOne + " | Reason one. |\n" +
		"| DR-2 | Decision two | " + proposalTwo + " | Reason two. |\n"
	if decidedThree {
		rows += "| DR-3 (decided) | Decision three | Proposal three. | Reason three. |\n"
	} else {
		rows += "| DR-3 | Decision three | Proposal three. | Reason three. |\n"
	}
	if extraFour {
		rows += "| DR-4 | Decision four | Proposal four. | Reason four. |\n"
	}
	return "---\ntask_id: M11\nphase: plan\nversion: " + strconv.Itoa(version) +
		"\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: pending\ndecisions_for_review: " +
		strconv.Itoa(openCount) + "\nphases: 0\nsteps: 0\n---\n\n## Summary\n\nSummary v" + strconv.Itoa(version) +
		".\n\n## Decisions for review\n\n| ID | Decision | Proposal | Reason |\n|----|----------|----------|--------|\n" +
		rows + "\n## Changelog\n\n| Version | Change |\n|---------|--------|\n" + changelog
}

func TestPhaseNewVersionWhileReading(t *testing.T) {
	changelog1 := "| 1 | Initial plan |\n"
	changelog2 := changelog1 + "| 2 | I changed DR-1 and moved DR-3. |\n"
	changelog3 := changelog2 + "| 3 | I changed DR-2. |\n"
	v1 := pageFromContent(t, artifact.PhasePlan,
		planWithDecisions(1, "Proposal one.", "Proposal two.", false, false, changelog1),
		"plan needs your review", pipeline.StateNeedsReview)
	v2 := pageFromContent(t, artifact.PhasePlan,
		planWithDecisions(2, "Proposal one in version two.", "Proposal two.", true, true, changelog2),
		"plan needs your review", pipeline.StateNeedsReview)
	v3 := pageFromContent(t, artifact.PhasePlan,
		planWithDecisions(3, "Proposal one in version two.", "Proposal two in version three.", true, true, changelog3),
		"plan needs your review", pipeline.StateNeedsReview)

	ov := overviewForPages("Markdown with goldmark", v1)
	s := newTestPhaseScreen(120, 80, ov, artifact.PhasePlan, false)
	assert.NotContains(t, phaseBody(s, 120, s.bodyHeight()), "changed in v1")
	assert.NotContains(t, phaseBody(s, 120, s.bodyHeight()), "Version 1 is here.")

	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
	s.handleKey(keyCode(tea.KeyEnter))
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-1" })
	s.handleKey(keyCode(tea.KeyEnter))
	require.NotNil(t, s.findNodeByID("DR-3"))
	assert.True(t, s.isOpen(s.findNodeByID("DR-3")))
	assert.True(t, s.isOpen(s.findNodeByID("DR-1")))
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })

	next2 := overviewForPages("Markdown with goldmark", v2)
	s.overview.ov = next2
	s.update(overviewMsg{owner: s.overview, ov: next2})
	body := phaseBody(s, 120, s.bodyHeight())
	assert.Contains(t, body, "┃")
	assert.Contains(t, body, "I changed DR-1 and moved DR-3.")
	require.NotNil(t, s.currentRowNode())
	assert.Equal(t, "DR-3", s.currentRowNode().id)
	assert.True(t, s.isOpen(s.findNodeByID("DR-3")))
	var decided *phaseNode
	for _, node := range s.tree.sections {
		if node.title == "Decisions already made" {
			decided = node
		}
	}
	require.NotNil(t, decided)
	assert.True(t, s.isOpen(decided), "the moved open item's section opens")
	assert.Equal(t, 2, s.changed[s.findNodeByID("DR-1").key])
	assert.Equal(t, 2, s.changed[s.findNodeByID("DR-4").key])
	assert.Zero(t, s.changed[s.findNodeByID("DR-2").key])
	assert.Zero(t, s.changed[s.findNodeByID("DR-3").key])
	assert.True(t, s.isOpen(s.findNodeByID("DR-1")))
	assert.Zero(t, s.changed["else|fields"])
	for key := range s.changed {
		assert.NotContains(t, key, "Changelog", key)
	}
	body = phaseBody(s, 120, s.bodyHeight())
	assert.Contains(t, body, "changed in v2")

	next3 := overviewForPages("Markdown with goldmark", v3)
	s.overview.ov = next3
	s.update(overviewMsg{owner: s.overview, ov: next3})
	assert.Equal(t, 2, s.changed[s.findNodeByID("DR-1").key])
	assert.Equal(t, 3, s.changed[s.findNodeByID("DR-2").key])
	assert.Equal(t, 2, s.changed[s.findNodeByID("DR-4").key])
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-2" })
	s.handleKey(keyCode(tea.KeyEnter))
	body = phaseBody(s, 120, s.bodyHeight())
	assert.Contains(t, body, "I changed DR-2.")
	assert.Contains(t, body, "Proposal two in version three.")

	t.Run("no changelog entry uses the fallback line", func(t *testing.T) {
		plainV1 := pageFromContent(t, artifact.PhasePlan,
			planWithDecisions(1, "Proposal one.", "Proposal two.", false, false, changelog1),
			"plan needs your review", pipeline.StateNeedsReview)
		plainV2 := pageFromContent(t, artifact.PhasePlan,
			planWithDecisions(2, "Proposal one v2.", "Proposal two.", false, false, changelog1),
			"plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", plainV1)
		s := newTestPhaseScreen(120, 80, ov, artifact.PhasePlan, false)
		next := overviewForPages("Markdown with goldmark", plainV2)
		s.overview.ov = next
		s.update(overviewMsg{owner: s.overview, ov: next})
		body := phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, "Version 2 is here.")
		assert.NotContains(t, body, "┃")
	})

	t.Run("same version with an edit only updates", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan,
			planWithDecisions(1, "Proposal one.", "Proposal two.", false, false, changelog1),
			"plan needs your review", pipeline.StateNeedsReview)
		edited := pageFromContent(t, artifact.PhasePlan,
			planWithDecisions(1, "Edited by hand.", "Proposal two.", false, false, changelog1),
			"plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 80, ov, artifact.PhasePlan, false)
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-1" })
		s.handleKey(keyCode(tea.KeyEnter))
		require.NotNil(t, s.currentRowNode())
		assert.Equal(t, "DR-1", s.currentRowNode().id)
		next := overviewForPages("Markdown with goldmark", edited)
		s.overview.ov = next
		s.update(overviewMsg{owner: s.overview, ov: next})
		require.NotNil(t, s.currentRowNode())
		assert.Equal(t, "DR-1", s.currentRowNode().id)
		assert.True(t, s.isOpen(s.currentRowNode()))
		body := phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, "Edited by hand.")
		assert.NotContains(t, body, "changed in v")
		assert.NotContains(t, body, "Version 1 is here.")
	})

	t.Run("broken file shows the new page and readable returns", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan,
			planWithDecisions(1, "Proposal one.", "Proposal two.", false, false, changelog1),
			"plan needs your review", pipeline.StateNeedsReview)
		page.Choices = []string{"approve", "give feedback with pear-plan"}
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 80, ov, artifact.PhasePlan, false)
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-1" })
		s.handleKey(keyCode(tea.KeyEnter))
		cursor := s.cursorKey

		broken := app.PhasePage{
			Phase: artifact.PhasePlan, Exists: true, Path: page.Path,
			State: "plan", Warning: "pear cannot tell the state, because it cannot read plan.md.",
			Problem: `no frontmatter between two "---" lines`, Raw: "---\ntask_id: M11\n",
		}
		mid := overviewForPages("Markdown with goldmark", broken)
		s.overview.ov = mid
		s.update(overviewMsg{owner: s.overview, ov: mid})
		body := phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, `no frontmatter between two "---" lines`)
		assert.Contains(t, body, "task_id: M11")
		assert.NotContains(t, body, "Summary v1")
		assert.NotContains(t, body, "plan needs your review")
		assert.NotContains(t, body, "approve")

		nextPage := pageFromContent(t, artifact.PhasePlan,
			planWithDecisions(2, "Proposal one v2.", "Proposal two.", false, false, changelog2),
			"plan needs your review", pipeline.StateNeedsReview)
		final := overviewForPages("Markdown with goldmark", nextPage)
		s.overview.ov = final
		s.update(overviewMsg{owner: s.overview, ov: final})
		body = phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, "Summary v2.")
		assert.Contains(t, body, "changed in v2")
		assert.Contains(t, body, "I changed DR-1 and moved DR-3.")
		assert.Equal(t, cursor, s.cursorKey)
		require.NotNil(t, s.findNodeByID("DR-1"))
		assert.True(t, s.isOpen(s.findNodeByID("DR-1")))
	})

	t.Run("missing file shows no artifact and keeps place for later", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan,
			planWithDecisions(1, "Proposal one.", "Proposal two.", false, false, changelog1),
			"plan needs your review", pipeline.StateNeedsReview)
		page.Choices = []string{"approve", "give feedback with pear-plan"}
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 80, ov, artifact.PhasePlan, false)
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-1" })
		s.handleKey(keyCode(tea.KeyEnter))
		cursor := s.cursorKey

		missing := app.PhasePage{Phase: artifact.PhasePlan, Exists: false, State: "plan not started"}
		mid := overviewForPages("Markdown with goldmark", missing)
		s.overview.ov = mid
		s.update(overviewMsg{owner: s.overview, ov: mid})
		body := phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, "plan has no artifact now.")
		assert.NotContains(t, body, "Summary v1")
		assert.NotContains(t, body, "approve")
		keys := keysText(s.keys())
		assert.Contains(t, keys, "esc back")
		assert.Contains(t, keys, "0-6 phase")
		assert.NotContains(t, keys, "enter expand")

		final := overviewForPages("Markdown with goldmark", page)
		s.overview.ov = final
		s.update(overviewMsg{owner: s.overview, ov: final})
		body = phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, "Summary v1.")
		assert.Equal(t, cursor, s.cursorKey)
		require.NotNil(t, s.findNodeByID("DR-1"))
		assert.True(t, s.isOpen(s.findNodeByID("DR-1")))
	})

}

func (m *phaseScreen) findNodeByID(id string) *phaseNode {
	for _, node := range allPhaseNodes(m.tree) {
		if node.id == id {
			return node
		}
	}
	return nil
}

func storedPage(t *testing.T, phase artifact.Phase, content, state string, symbol pipeline.State) app.PhasePage {
	t.Helper()
	page := pageFromContent(t, phase, content, state, symbol)
	return page
}

func storedOverview(current artifact.Phase, gate pipeline.GateKind, broken string, pages ...app.PhasePage) app.Overview {
	filled := map[artifact.Phase]app.PhasePage{}
	for _, page := range pages {
		filled[page.Phase] = page
	}
	ov := app.Overview{
		ID: "M11", Title: "Markdown with goldmark", Current: current, Gate: gate, Broken: broken,
		Changes: app.Changes{},
	}
	var all []app.PhasePage
	var phases []app.PhaseResult
	for _, phase := range artifact.Phases() {
		page, ok := filled[phase]
		if !ok {
			page = app.PhasePage{Phase: phase, State: string(phase)}
		}
		all = append(all, page)
		state := page.Symbol
		if state == "" {
			state = pipeline.StateDone
		}
		var result app.PhaseResult
		result.Phase = phase
		result.Version = page.Version
		result.State = state
		result.Result = page.State
		phases = append(phases, result)
	}
	ov.Pages = all
	ov.Phases = phases
	return ov
}

func storedIngestBlocked() string {
	return `---
task_id: M11
phase: ingest
version: 1
status: complete
gate: block
open_questions: 2
blocking_questions: 2
assumptions: 0
model: deepseek-flash
---

# Ingest: Markdown with goldmark

## Summary

The parser changes, so the questions below need an answer first.

## Open questions

| ID | Question | Blocking | Who can answer |
|----|----------|----------|----------------|
| Q-1 | What counts as a real terminal? | yes | PO |
| Q-2 | Must the command also approve a pull request? | yes | PO |

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial ingest |
`
}

func storedImplementFailed() string {
	return `---
task_id: M11
phase: implement
version: 1
based_on_plan_version: 1
status: failed
gate: fail
branch: feat/m11
base_commit: a1b2c3d
commits: []
steps_total: 2
steps_done: 1
deviations: 1
model: deepseek-flash
---

# Implement: Markdown with goldmark

## Summary

The gate does not pass yet.

## Phase verification

| Phase | Command | Result |
|-------|---------|--------|
| P-1 | ` + "`go test ./...`" + ` | fail |

## Gate

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Tests | ` + "`go test ./...`" + ` | 1 | failing |

## Deviations

| ID | Step | What happened | Needed |
|----|------|---------------|--------|
| DV-1 | S-1 | The parser function is missing. | Add the function. |

## Changelog

| Version | Change |
|---------|--------|
| 1 | Initial implementation |
`
}

func storedVerifyGO() string {
	return `---
task_id: M11
phase: verify
version: 3
based_on_plan_version: 1
based_on_implement_version: 1
status: complete
verdict: GO
blockers: 0
notes: 1
verified_commit: d4e5f6a
model: claude-opus-5-6
---

# Verify: Markdown with goldmark

## Summary

GO, with no blockers. A real push is not tested yet.

## Acceptance criteria

| AC | Verdict | Notes |
|----|---------|-------|
| AC-1 | met | The test passes. |

## Findings

| ID | Severity | Finding | Evidence | Returns to |
|----|----------|---------|----------|------------|
| V-1 | note | The message is shorter. | log | pear-implement |

## Gate (re-run)

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Tests | ` + "`go test ./...`" + ` | 0 | all pass |

## Changelog

| Version | Change |
|---------|--------|
| 3 | Initial verification |
`
}

func storedPRPrepared() string {
	return `---
task_id: M11
phase: pr
version: 1
based_on_verify_version: 3
status: prepared
review: pending
approval:
head_commit: d4e5f6a0123456789abcdef0123456789abcdef0
base: main-cli
head: feat/m9
state: draft
labels: []
reviewers: []
pr_url:
pr_number:
failure:
model: deepseek-flash
---

# PR: Markdown with goldmark

## Needs attention

None.

## Changelog

| Version | Change |
|---------|--------|
| 1 | Pull request prepared |

## Title

` + "`feat(cli): run the PR phase headless with an approval gate`" + `

## Description

## Summary

The PR phase now runs headless and prepares the pull request in pr.md. pear shows
the prepared pull request at a new gate and writes the approval itself.

## Changes

1. Run it.
2. Stop it.

- [x] done
- [ ] open
`
}

func phaseScreenCase(t *testing.T, name string, width, height int) *rootModel {
	t.Helper()
	plan := func() app.PhasePage {
		page := storedPage(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
		page.Version = 1
		page.Model = "claude-opus-5-6"
		page.GateLine = "Approve accepts every proposal that you leave as it is."
		page.Choices = []string{"approve", "give feedback with pear-plan"}
		return page
	}
	ingest := func() app.PhasePage {
		page := storedPage(t, artifact.PhaseIngest, storedIngestBlocked(), "ingest blocked, 2 questions for you", pipeline.StateNeedsReview)
		page.Choices = []string{"give feedback with pear-ingest"}
		return page
	}
	implement := func() app.PhasePage {
		return storedPage(t, artifact.PhaseImplement, storedImplementFailed(), "implement failed, needs you", pipeline.StateFailed)
	}
	verify := func() app.PhasePage {
		page := storedPage(t, artifact.PhaseVerify, storedVerifyGO(), "verify GO", pipeline.StateDone)
		page.Facts = []string{"Verified commit  d4e5f6a"}
		return page
	}
	pr := func() app.PhasePage {
		page := storedPage(t, artifact.PhasePR, storedPRPrepared(), "pr needs your approval", pipeline.StateNeedsReview)
		page.Choices = []string{"approve", "give feedback with pear-pr"}
		page.Facts = []string{"Opens as  draft pull request, feat/m9 → main-cli, 7 commits"}
		return page
	}

	var ov app.Overview
	var phase artifact.Phase
	prepare := func(*rootModel) {}
	switch name {
	case "plan":
		ov = storedOverview(artifact.PhasePlan, pipeline.GatePlanReview, "", ingest(), plan())
		phase = artifact.PhasePlan
	case "decision":
		ov = storedOverview(artifact.PhasePlan, pipeline.GatePlanReview, "", ingest(), plan())
		phase = artifact.PhasePlan
		prepare = func(root *rootModel) {
			phase := root.topScreen().(*phaseScreen)
			selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-3" })
			phase.handleKey(keyCode(tea.KeyEnter))
			selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-3" })
		}
	case "ingest-blocked":
		ov = storedOverview(artifact.PhaseIngest, pipeline.GateQuestions, "", ingest(), plan())
		phase = artifact.PhaseIngest
	case "implement-failed":
		ov = storedOverview(artifact.PhaseImplement, pipeline.GateFailed, "", ingest(), plan(), implement())
		phase = artifact.PhaseImplement
	case "verify-go":
		ov = storedOverview(artifact.PhaseVerify, "", "", ingest(), plan(), verify())
		phase = artifact.PhaseVerify
	case "pr":
		ov = storedOverview(artifact.PhasePR, pipeline.GatePRReview, "", ingest(), plan(), verify(), pr())
		phase = artifact.PhasePR
	case "search":
		ov = storedOverview(artifact.PhasePlan, pipeline.GatePlanReview, "", ingest(), plan())
		phase = artifact.PhasePlan
		prepare = func(root *rootModel) {
			phase := root.topScreen().(*phaseScreen)
			typeSearch(t, phase, "differences")
		}
	case "links":
		planPage := plan()
		planPage.Outline = pageFromContent(t, artifact.PhasePlan,
			strings.Replace(planFiveDecisions(), "Reason one.", "Reason one refers to AC-2.", 1),
			"plan needs your review", pipeline.StateNeedsReview).Outline
		ingestPage := storedPage(t, artifact.PhaseIngest, ingestWithAC2(), "ingest done", pipeline.StateDone)
		verifyPage := storedPage(t, artifact.PhaseVerify, verifyWithAC2(), "verify GO, needs your review", pipeline.StateNeedsReview)
		ingestPage.Version = 1
		verifyPage.Version = 1
		ov = storedOverview(artifact.PhasePlan, pipeline.GatePlanReview, "", ingestPage, planPage, verifyPage)
		phase = artifact.PhasePlan
		prepare = func(root *rootModel) {
			phase := root.topScreen().(*phaseScreen)
			selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-1" })
			_, cmd := root.Update(keyText('g'))
			if cmd != nil {
				root.Update(cmd())
			}
		}
	case "broken":
		raw := "---\ntask_id: M11\n"
		broken := app.PhasePage{
			Phase: artifact.PhasePlan, Exists: true, Path: "/project/plan.md",
			State: "plan", Warning: "pear cannot tell the state, because it cannot read plan.md.",
			Problem: `no frontmatter between two "---" lines`, Raw: raw,
		}
		ov = storedOverview(artifact.PhasePlan, "", "plan.md", ingest(), broken)
		phase = artifact.PhasePlan
	}
	m := newTestOverviewRoot(t, width, height, ov, newStyles(true))
	ovs := m.topScreen().(*overviewScreen)
	phaseScreen := ovs.phaseScreen(phase)
	phaseScreen.update(tea.WindowSizeMsg{Width: width, Height: height})
	m.screens = append(m.screens, phaseScreen)
	prepare(m)
	return m
}

func TestPhaseScreens(t *testing.T) {
	for _, tc := range []struct {
		name string
	}{
		{"plan"}, {"decision"}, {"ingest-blocked"}, {"implement-failed"},
		{"verify-go"}, {"pr"}, {"search"}, {"links"}, {"broken"},
	} {
		for _, size := range []struct {
			w, h int
			suf  string
		}{{120, 34, "120x34"}, {80, 24, "80x24"}} {
			t.Run(tc.name+"/"+size.suf, func(t *testing.T) {
				m := phaseScreenCase(t, tc.name, size.w, size.h)
				got := trimmedLines(ansi.Strip(m.View().Content))
				assert.Equal(t, readScreen(t, "phase-"+tc.name+"-"+size.suf+".txt"), got)
			})
		}
	}
}

func TestPhaseZMixesOpenRows(t *testing.T) {
	page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
	s.handleKey(keyCode(tea.KeyEnter))
	s.handleKey(keyText('z'))
	for _, node := range allPhaseNodes(s.tree) {
		assert.True(t, s.isOpen(node), node.key)
	}
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-1" })
	s.handleKey(keyCode(tea.KeyEnter))
	assert.False(t, s.isOpen(s.findNodeByID("DR-1")))
	s.handleKey(keyText('z'))
	for _, node := range allPhaseNodes(s.tree) {
		assert.True(t, s.isOpen(node), node.key)
	}
	s.handleKey(keyText('z'))
	for _, node := range allPhaseNodes(s.tree) {
		assert.False(t, s.isOpen(node), node.key)
	}
}

func TestPhaseWithoutArtifact(t *testing.T) {
	page := app.PhasePage{Phase: artifact.PhaseImplement, Exists: false, State: "implement"}
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(120, 34, ov, artifact.PhaseImplement, false)
	body := phaseBody(s, 120, s.bodyHeight())
	assert.Contains(t, body, "implement has no artifact now.")
	assert.Equal(t, "implement has no artifact now.", noticeText(t, s.handleKey(keyCode(tea.KeyEnter))))
	keys := keysText(s.keys())
	assert.Contains(t, keys, "esc back")
	assert.Contains(t, keys, "0-6 phase")
}

func TestPhaseBrokenTaskOtherPhasesOpenWithDigits(t *testing.T) {
	ingest := pageFromContent(t, artifact.PhaseIngest, ingestWithAC2(), "ingest", "")
	broken := app.PhasePage{
		Phase: artifact.PhasePlan, Exists: true, Path: filepath.Join(t.TempDir(), "plan.md"),
		State: "plan", Warning: "pear cannot tell the state, because it cannot read plan.md.",
		Problem: `no frontmatter between two "---" lines`, Raw: "---\ntask_id: M11\n",
	}
	ov := overviewForPages("Markdown with goldmark", ingest, broken)
	ov.Broken = "plan.md"
	root := newTestOverviewRoot(t, 120, 34, ov, newStyles(false))
	_, cmd := root.Update(keyText('3'))
	require.NotNil(t, cmd)
	msg := cmd()
	_, cmd = root.Update(msg)
	executeCmd(cmd)
	brokenScreen, ok := root.topScreen().(*phaseScreen)
	require.True(t, ok)
	assert.Equal(t, artifact.PhasePlan, brokenScreen.phase)
	assert.Contains(t, phaseBody(brokenScreen, 120, brokenScreen.bodyHeight()), "no frontmatter")

	_, cmd = root.Update(keyText('1'))
	require.NotNil(t, cmd)
	msg = cmd()
	_, cmd = root.Update(msg)
	executeCmd(cmd)
	ingestScreen, ok := root.topScreen().(*phaseScreen)
	require.True(t, ok)
	assert.Equal(t, artifact.PhaseIngest, ingestScreen.phase)
	assert.Contains(t, phaseBody(ingestScreen, 120, ingestScreen.bodyHeight()), "Ingest summary")
}

func TestPhaseTopSectionsAndSummary(t *testing.T) {
	content := `---
task_id: PROJ-123
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
phases: 0
steps: 0
decisions_for_review: 0
---

# Plan: summary variants

## Summary

Summary text.

| Key | Value |
|-----|-------|
| speedrow | second value |

### Inner heading

Inner text.

# Second top heading

Second top text.

## Approach

Approach text.
`
	page := pageFromContent(t, artifact.PhasePlan, content, "plan done", pipeline.StateDone)
	tree := buildPhaseTree(page, "")
	var summary *phaseNode
	var elseNode *phaseNode
	var approachIndex, summaryIndex, elseIndex int
	for i, node := range tree.sections {
		if node.section && node.title == "Summary" {
			summary = node
			summaryIndex = i
		}
		if strings.HasPrefix(node.title, "Everything else") {
			elseNode = node
			elseIndex = i
		}
		if node.section && node.title == "Approach" {
			approachIndex = i
		}
	}
	require.NotNil(t, summary)
	require.NotNil(t, elseNode)
	assert.Greater(t, summaryIndex, approachIndex)
	assert.Less(t, summaryIndex, elseIndex)
	var titles []string
	var walk func(*phaseNode)
	walk = func(node *phaseNode) {
		titles = append(titles, node.title)
		for _, child := range node.children {
			walk(child)
		}
	}
	for _, child := range summary.children {
		walk(child)
	}
	assert.Contains(t, titles, "speedrow")
	assert.Contains(t, titles, "Inner heading")
	var headings []string
	for _, child := range elseNode.children {
		headings = append(headings, child.title)
	}
	assert.Contains(t, headings, "Plan: summary variants")
	assert.Contains(t, headings, "Second top heading")
}

func TestPhaseBrokenPageScrollsOriginalText(t *testing.T) {
	var raw strings.Builder
	raw.WriteString("  indented    spaced\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&raw, "line-%02d\n", i)
	}
	page := app.PhasePage{
		Phase: artifact.PhasePlan, Exists: true, Path: "/project/plan.md",
		State: "plan", Warning: "pear cannot tell the state, because it cannot read plan.md.",
		Problem: `no frontmatter between two "---" lines`, Raw: raw.String(),
	}
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(80, 19, ov, artifact.PhasePlan, false)
	keys := keysText(s.keys())
	assert.NotContains(t, keys, "enter expand")
	assert.NotContains(t, keys, "z expand all")
	assert.Contains(t, keys, "o editor")
	assert.Contains(t, keys, "1-6 phase")
	assert.Contains(t, keys, "esc back")

	seen := collectAllPhaseLines(s, 80)
	assert.Contains(t, seen, "indented    spaced")
	for i := 1; i <= 60; i++ {
		assert.Contains(t, seen, fmt.Sprintf("line-%02d", i))
	}
}

func keysText(bindings []key.Binding) string {
	var parts []string
	for _, binding := range bindings {
		if h := binding.Help(); h.Key != "" || h.Desc != "" {
			parts = append(parts, h.Key+" "+h.Desc)
		}
	}
	return strings.Join(parts, "   ")
}

func implementFailSample() string {
	return `---
task_id: task-one
phase: implement
version: 1
based_on_plan_version: 1
status: failed
gate: fail
branch: feat/task-one
base_commit: a1b2c3d
commits: []
steps_total: 3
steps_done: 1
deviations: 1
---

# Implement: retry failed orders

## Summary

The gate failed after the first phase.

## Phase verification

| Phase | Command | Result | Attempts | Commit |
|-------|---------|--------|----------|--------|
| P-1 | ` + "`go test ./...`" + ` | pass | 1 | |
| P-2 | ` + "`go vet ./...`" + ` | fail | 3 | |

## Gate

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| Format | ` + "`gofmt -l .`" + ` | 0 | no changes |
| Tests | ` + "`go test ./...`" + ` | 1 | one test failed |

## Deviations

| ID | Step | What happened | Needed |
|----|------|---------------|--------|
| DV-1 | S-3 | The worker has no policy field. | Permission to add the field. |
`
}

func failCheckOverview(page app.PhasePage) app.Overview {
	ov := overviewForPages("Implement failed", page)
	ov.Gate = pipeline.GateFailed
	ov.Current = artifact.PhaseImplement
	ov.Needs = []app.NeedItem{
		{ID: "P-2", Text: "go vet ./...", Phase: artifact.PhaseImplement, Lookup: "P-2"},
		{ID: "Tests", Text: "go test ./...", Phase: artifact.PhaseImplement, Lookup: "Tests"},
	}
	return ov
}

func TestPhaseFailedCheckAndFirstCell(t *testing.T) {
	page := pageFromContent(t, artifact.PhaseImplement, implementFailSample(), "implement failed, needs you", pipeline.StateFailed)
	ov := failCheckOverview(page)

	for _, tc := range []struct {
		lookup string
		title  string
	}{{"Tests", "go test ./..."}, {"P-2", "fail"}} {
		t.Run("overview enter "+tc.lookup, func(t *testing.T) {
			root := newTestOverviewRoot(t, 120, 34, ov, newStyles(false))
			overview := root.topScreen().(*overviewScreen)
			selectOverviewRow(t, overview, "item:"+tc.lookup)
			_, cmd := root.Update(keyCode(tea.KeyEnter))
			require.NotNil(t, cmd)
			msg := cmd()
			_, cmd = root.Update(msg)
			executeCmd(cmd)
			phase, ok := root.topScreen().(*phaseScreen)
			require.True(t, ok)
			node := phase.currentRowNode()
			require.NotNil(t, node)
			assert.True(t, phase.isOpen(node))
			assert.Equal(t, tc.title, markdown.Plain(node.title))
		})
	}

	t.Run("failed check line and side remarks", func(t *testing.T) {
		tree := buildPhaseTree(page, pipeline.GateFailed)
		var tests, p2 *phaseNode
		for _, node := range allPhaseNodes(tree) {
			if node.firstCell == "Tests" {
				tests = node
			}
			if node.id == "P-2" {
				p2 = node
			}
		}
		require.NotNil(t, tests)
		require.NotNil(t, p2)
		assert.Equal(t, "Tests", tests.id)
		assert.Equal(t, "go test ./...", markdown.Plain(tests.title))
		assert.Equal(t, "one test failed", markdown.Plain(tests.side))
		assert.Equal(t, "fail", markdown.Plain(p2.title))
		assert.Empty(t, p2.side)

		s := newTestPhaseScreen(120, 34, ov, artifact.PhaseImplement, false)
		body := phaseBody(s, 120, s.bodyHeight())
		assert.Contains(t, body, "Tests")
		assert.Contains(t, body, "go test ./...")
		assert.Contains(t, body, "one test failed")
	})
}

func TestPhaseLinkToSecondDuplicateIDInOnePhase(t *testing.T) {
	content := `---
task_id: M11
phase: plan
version: 1
based_on_ingest_version: 1
based_on_research_version: 1
status: complete
review: pending
decisions_for_review: 3
phases: 0
steps: 0
---

## Summary

Summary.

## Decisions for review

| ID | Decision | Proposal | Reason |
|----|----------|----------|--------|
| DR-1 | First duplicate | Proposal one. | Reason one. |
| DR-1 | Second duplicate | Proposal two. | Reason two. |
| DR-2 | Pointer | Proposal three. | See DR-1. |
`
	page := pageFromContent(t, artifact.PhasePlan, content, "plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)
	root := newTestPhaseRoot(t, ov, newStyles(false))
	phase := root.topScreen().(*phaseScreen)
	selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-2" })
	_, cmd := root.Update(keyText('g'))
	require.NotNil(t, cmd)
	root.Update(cmd())
	require.NotNil(t, root.dlg)
	require.Len(t, root.dlg.rows, 2)
	root.Update(keyCode(tea.KeyDown))
	_, cmd = root.Update(keyCode(tea.KeyEnter))
	require.NotNil(t, cmd)
	_, cmd = root.Update(cmd())
	executeCmd(cmd)
	target := root.topScreen().(*phaseScreen)
	require.NotNil(t, target.currentRowNode())
	assert.Equal(t, "Second duplicate", markdown.Plain(target.currentRowNode().title))
}

func (m *phaseScreen) findSectionByTitle(title string) *phaseNode {
	for _, node := range m.tree.sections {
		if node.section && node.title == title {
			return node
		}
	}
	return nil
}

func TestPhaseSectionWithTextAndItemsChanges(t *testing.T) {
	version := func(v int, text, value string) string {
		return "---\ntask_id: M11\nphase: plan\nversion: " + strconv.Itoa(v) +
			"\nbased_on_ingest_version: 1\nbased_on_research_version: 1\nstatus: complete\nreview: pending\ndecisions_for_review: 0\nphases: 0\nsteps: 0\n---\n\n## Summary\n\nSummary.\n\n## Custom\n\n" +
			text + "\n\n| Item | Value |\n|------|-------|\n| row | " + value + " |\n"
	}
	v1 := pageFromContent(t, artifact.PhasePlan, version(1, "Old section text.", "one"), "plan done", pipeline.StateDone)
	v2 := pageFromContent(t, artifact.PhasePlan, version(2, "New section text.", "two"), "plan done", pipeline.StateDone)
	ov := overviewForPages("Markdown with goldmark", v1)
	s := newTestPhaseScreen(120, 50, ov, artifact.PhasePlan, false)
	next := overviewForPages("Markdown with goldmark", v2)
	s.overview.ov = next
	s.update(overviewMsg{owner: s.overview, ov: next})
	section := s.findSectionByTitle("Custom")
	require.NotNil(t, section)
	assert.Equal(t, 2, s.changed[section.key])
	assert.False(t, s.isOpen(section))
	assert.Contains(t, phaseBody(s, 120, s.bodyHeight()), "changed in v2")
}

func TestPhaseZClosesToTheSectionOfTheRow(t *testing.T) {
	page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(120, 50, ov, artifact.PhasePlan, false)
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
	s.handleKey(keyText('z'))
	assert.Contains(t, keysText(s.keys()), "collapse all")
	s.handleKey(keyText('z'))
	row := s.currentRowNode()
	require.NotNil(t, row)
	assert.True(t, row.section)
	assert.Equal(t, "Open decisions", row.title)
	assert.Contains(t, keysText(s.keys()), "expand all")
}

func TestPhaseStatePartColor(t *testing.T) {
	page := pageFromContent(t, artifact.PhasePlan, planFiveDecisions(), "plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, true)
	out := s.view(120, s.bodyHeight())
	assert.Contains(t, out, s.styles.needYellow.Render("needs your review"))
}

func planWithReason(reason string) string {
	return strings.Replace(planFiveDecisions(), "Reason three explains why.", reason, 1)
}

func sendOverview(root *rootModel, ov app.Overview) {
	root.Update(overviewMsg{owner: root.screens[1].(*overviewScreen), ov: ov})
}

func TestPhaseSameOverviewMessageChangesNothing(t *testing.T) {
	t.Run("search with several matches in one node", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan, planWithReason("zeta one zeta two zeta three."), "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
		typeSearch(t, s, "zeta")
		assert.Contains(t, s.prompt(), `"zeta" 1 of 3`)
		s.handleKey(keyText('n'))
		assert.Contains(t, s.prompt(), `"zeta" 2 of 3`)
		s.update(overviewMsg{owner: s.overview, ov: ov})
		assert.Contains(t, s.prompt(), `"zeta" 2 of 3`)
		s.handleKey(keyText('n'))
		assert.Contains(t, s.prompt(), `"zeta" 3 of 3`)

		// scroll away and close the row
		selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-3" })
		s.handleKey(keyCode(tea.KeyEnter))
		assert.False(t, s.isOpen(s.findNodeByID("DR-3")))
		beforeOffset, beforeKey := s.offset, s.cursorKey
		s.update(overviewMsg{owner: s.overview, ov: ov})
		assert.Equal(t, beforeOffset, s.offset)
		assert.Equal(t, beforeKey, s.cursorKey)
		assert.False(t, s.isOpen(s.findNodeByID("DR-3")))

		// the same message with other data in another phase
		other := ov
		pages := append([]app.PhasePage{}, ov.Pages...)
		pages[0].State = "ingest changed elsewhere"
		other.Pages = pages
		s.overview.ov = other
		s.update(overviewMsg{owner: s.overview, ov: other})
		assert.Contains(t, s.prompt(), `"zeta" 3 of 3`)
		assert.Equal(t, beforeOffset, s.offset)
		assert.Equal(t, beforeKey, s.cursorKey)
		assert.False(t, s.isOpen(s.findNodeByID("DR-3")))
	})

	t.Run("a new size keeps the current match", func(t *testing.T) {
		page := pageFromContent(t, artifact.PhasePlan, planWithReason("zeta one zeta two zeta three."), "plan needs your review", pipeline.StateNeedsReview)
		ov := overviewForPages("Markdown with goldmark", page)
		root := newTestPhaseRoot(t, ov, newStyles(false))
		phase := root.topScreen().(*phaseScreen)
		typeSearch(t, phase, "zeta")
		phase.handleKey(keyText('n'))
		assert.Contains(t, phase.prompt(), `"zeta" 2 of 3`)
		root.Update(tea.WindowSizeMsg{Width: 100, Height: 34})
		assert.Contains(t, phase.prompt(), `"zeta" 2 of 3`)
	})

	t.Run("same message twice in other screen states", func(t *testing.T) {
		tall := pageFromContent(t, artifact.PhasePlan, planWithReason("line-1<br>line-2<br>line-3<br>line-4<br>line-5<br>line-6<br>line-7<br>line-8<br>line-9<br>line-10<br>line-11<br>line-12<br>line-13<br>line-14<br>line-15<br>line-16<br>line-17<br>line-18<br>line-19<br>line-20"), "plan needs your review", pipeline.StateNeedsReview)
		tallOv := overviewForPages("Markdown with goldmark", tall)

		t.Run("tall open item scrolled to middle", func(t *testing.T) {
			root := newTestPhaseRoot(t, tallOv, newStyles(false))
			phase := root.topScreen().(*phaseScreen)
			selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-3" })
			phase.handleKey(keyCode(tea.KeyEnter))
			phase.offset = 5
			before := root.View().Content
			sendOverview(root, tallOv)
			assert.Equal(t, before, root.View().Content)
		})

		t.Run("list of IDs open", func(t *testing.T) {
			plan := pageFromContent(t, artifact.PhasePlan,
				strings.Replace(planFiveDecisions(), "Reason one.", "Reason one refers to AC-2.", 1),
				"plan needs your review", pipeline.StateNeedsReview)
			ingest := pageFromContent(t, artifact.PhaseIngest, ingestWithAC2(), "ingest done", pipeline.StateDone)
			verify := pageFromContent(t, artifact.PhaseVerify, verifyWithAC2(), "verify GO, needs your review", pipeline.StateNeedsReview)
			ov := overviewForPages("Markdown with goldmark", plan, ingest, verify)
			root := newTestPhaseRoot(t, ov, newStyles(false))
			phase := root.topScreen().(*phaseScreen)
			selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-1" })
			_, cmd := root.Update(keyText('g'))
			require.NotNil(t, cmd)
			root.Update(cmd())
			require.NotNil(t, root.dlg)
			before := root.View().Content
			sendOverview(root, ov)
			assert.Equal(t, before, root.View().Content)
		})

		t.Run("after g into another phase", func(t *testing.T) {
			plan := pageFromContent(t, artifact.PhasePlan,
				strings.Replace(planFiveDecisions(), "Reason one.", "Reason one refers to AC-2.", 1),
				"plan needs your review", pipeline.StateNeedsReview)
			ingest := pageFromContent(t, artifact.PhaseIngest, ingestWithAC2(), "ingest done", pipeline.StateDone)
			verify := pageFromContent(t, artifact.PhaseVerify, verifyWithAC2(), "verify GO, needs your review", pipeline.StateNeedsReview)
			ov := overviewForPages("Markdown with goldmark", plan, ingest, verify)
			root := newTestPhaseRoot(t, ov, newStyles(false))
			phase := root.topScreen().(*phaseScreen)
			selectPhaseNode(t, phase, func(n *phaseNode) bool { return n.id == "DR-1" })
			_, cmd := root.Update(keyText('g'))
			require.NotNil(t, cmd)
			root.Update(cmd())
			root.Update(keyCode(tea.KeyDown))
			_, cmd = root.Update(keyCode(tea.KeyEnter))
			require.NotNil(t, cmd)
			_, cmd = root.Update(cmd())
			executeCmd(cmd)
			require.Equal(t, artifact.PhaseVerify, root.topScreen().(*phaseScreen).phase)
			before := root.View().Content
			sendOverview(root, ov)
			assert.Equal(t, before, root.View().Content)
		})

		t.Run("broken page scrolled down", func(t *testing.T) {
			var raw strings.Builder
			for i := 1; i <= 60; i++ {
				fmt.Fprintf(&raw, "raw %02d\n", i)
			}
			page := app.PhasePage{
				Phase: artifact.PhasePlan, Exists: true, Path: "/project/plan.md",
				State: "plan", Problem: `no frontmatter between two "---" lines`, Raw: raw.String(),
			}
			ov := overviewForPages("Markdown with goldmark", page)
			root := newTestPhaseRoot(t, ov, newStyles(false))
			phase := root.topScreen().(*phaseScreen)
			phase.handleKey(keyCode(tea.KeyPgDown))
			require.Greater(t, phase.offset, 0)
			before := root.View().Content
			sendOverview(root, ov)
			assert.Equal(t, before, root.View().Content)
		})

		t.Run("line of a new version", func(t *testing.T) {
			v1 := pageFromContent(t, artifact.PhasePlan,
				planWithDecisions(1, "Proposal one.", "Proposal two.", false, false, "| 1 | Initial plan |\n"),
				"plan needs your review", pipeline.StateNeedsReview)
			v2 := pageFromContent(t, artifact.PhasePlan,
				planWithDecisions(2, "Proposal one v2.", "Proposal two.", false, false, "| 1 | Initial plan |\n| 2 | I changed DR-1. |\n"),
				"plan needs your review", pipeline.StateNeedsReview)
			ov := overviewForPages("Markdown with goldmark", v1)
			root := newTestPhaseRoot(t, ov, newStyles(false))
			phase := root.topScreen().(*phaseScreen)
			next := overviewForPages("Markdown with goldmark", v2)
			phase.overview.ov = next
			phase.update(overviewMsg{owner: phase.overview, ov: next})
			before := root.View().Content
			sendOverview(root, next)
			assert.Equal(t, before, root.View().Content)
		})
	})
}

func TestPhaseRedoSearchKeepsOccurrenceAndPlace(t *testing.T) {
	v1 := pageFromContent(t, artifact.PhasePlan,
		planWithDecisions(1, "alpha one alpha two alpha three", "beta", false, false, "| 1 | Initial plan |\n"),
		"plan needs your review", pipeline.StateNeedsReview)
	v2 := pageFromContent(t, artifact.PhasePlan,
		planWithDecisions(2, "alpha one alpha two", "beta", false, false, "| 1 | Initial plan |\n| 2 | Changed. |\n"),
		"plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", v1)
	s := newTestPhaseScreen(120, 34, ov, artifact.PhasePlan, false)
	typeSearch(t, s, "alpha")
	s.handleKey(keyText('n'))
	require.Contains(t, s.prompt(), `"alpha" 2 of 3`)
	// close the row and scroll away
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-1" })
	s.handleKey(keyText('h'))
	assert.False(t, s.isOpen(s.findNodeByID("DR-1")))
	s.cursorKey = "section:Decisions for review|Open decisions"
	s.offset = 0
	next := overviewForPages("Markdown with goldmark", v2)
	s.overview.ov = next
	s.update(overviewMsg{owner: s.overview, ov: next})
	assert.Contains(t, s.prompt(), `"alpha" 2 of 2`)
	assert.False(t, s.isOpen(s.findNodeByID("DR-1")))
	assert.Equal(t, "section:Decisions for review|Open decisions", s.cursorKey)
	assert.Equal(t, 0, s.offset)
}

func TestPhaseBreakAndRepairKeepsPlace(t *testing.T) {
	page := pageFromContent(t, artifact.PhasePlan,
		planWithDecisions(1, "Proposal one.", "Proposal two.", false, false, "| 1 | Initial plan |\n"),
		"plan needs your review", pipeline.StateNeedsReview)
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(80, 24, ov, artifact.PhasePlan, false)
	s.handleKey(keyText('z'))
	s.handleKey(keyCode(tea.KeyPgDown))
	s.handleKey(keyCode(tea.KeyPgDown))
	require.Greater(t, s.offset, 0)
	selectPhaseNode(t, s, func(n *phaseNode) bool { return n.id == "DR-2" })
	cursorKey := s.cursorKey
	offset := s.offset
	open := map[string]bool{}
	for _, node := range allPhaseNodes(s.tree) {
		if s.isOpen(node) {
			open[node.key] = true
		}
	}

	var raw strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&raw, "raw %02d\n", i)
	}
	broken := app.PhasePage{
		Phase: artifact.PhasePlan, Exists: true, Path: page.Path,
		State: "plan", Problem: `no frontmatter between two "---" lines`, Raw: raw.String(),
	}
	brokenOv := overviewForPages("Markdown with goldmark", broken)
	s.overview.ov = brokenOv
	s.update(overviewMsg{owner: s.overview, ov: brokenOv})
	assert.Equal(t, 0, s.offset)
	body := phaseBody(s, 80, s.bodyHeight())
	assert.Contains(t, body, "plan")
	assert.Contains(t, body, "no frontmatter between two")

	// The reason and raw text change while the file stays broken.
	s.handleKey(keyCode(tea.KeyPgDown))
	brokenOffset := s.offset
	require.Greater(t, brokenOffset, 0)
	broken2 := broken
	broken2.Problem = `bad field "version"`
	broken2.Raw = raw.String() + "another raw line\n"
	brokenOv2 := overviewForPages("Markdown with goldmark", broken2)
	s.overview.ov = brokenOv2
	s.update(overviewMsg{owner: s.overview, ov: brokenOv2})
	assert.Equal(t, brokenOffset, s.offset)
	assert.Contains(t, s.page.Problem, "bad field")
	assert.Contains(t, s.page.Raw, "another raw line")

	// Repair it: the same place and open rows come back.
	repaired := overviewForPages("Markdown with goldmark", page)
	s.overview.ov = repaired
	s.update(overviewMsg{owner: s.overview, ov: repaired})
	assert.Equal(t, offset, s.offset)
	assert.Equal(t, cursorKey, s.cursorKey)
	for _, node := range allPhaseNodes(s.tree) {
		assert.Equal(t, open[node.key], s.isOpen(node), node.key)
	}
}

func TestPhaseLongIDColumn(t *testing.T) {
	longID := "Integration tests with the database and brokerword"
	content := `---
task_id: M11
phase: implement
version: 1
based_on_plan_version: 1
status: failed
gate: fail
branch: feat/m11
base_commit: a1b2c3d
commits: []
steps_total: 1
steps_done: 1
deviations: 0
---

## Summary

Summary.

## Gate

| Check | Command | Exit code | Result |
|-------|---------|-----------|--------|
| ` + longID + ` | ` + "`go test ./...`" + ` | 1 | fail |
`
	page := pageFromContent(t, artifact.PhaseImplement, content, "implement failed, needs you", pipeline.StateFailed)
	page.Choices = nil
	ov := overviewForPages("Markdown with goldmark", page)
	for _, width := range []int{80, 120} {
		t.Run(strconv.Itoa(width)+" closed and open", func(t *testing.T) {
			s := newTestPhaseScreen(width, 40, ov, artifact.PhaseImplement, false)
			layout := s.buildLines(bodyWidth(width))
			closed, _ := findLayoutLine(layout, func(text string) bool {
				return strings.Contains(text, "go test ./...")
			})
			require.NotEmpty(t, closed)
			assert.Contains(t, closed, "…  go test ./...")
			assert.NotContains(t, closed, "…go test")

			selectPhaseNode(t, s, func(n *phaseNode) bool { return n.firstCell == longID })
			s.handleKey(keyCode(tea.KeyEnter))
			layout = s.buildLines(bodyWidth(width))
			idLine, idIndex := findLayoutLine(layout, func(text string) bool {
				return strings.Contains(text, longID)
			})
			require.NotEmpty(t, idLine, "the complete ID is shown in the open item")
			assert.NotContains(t, idLine, "go test")
			titleLine, _ := findLayoutLineFrom(layout, idIndex+1, func(text string) bool {
				return strings.HasPrefix(strings.TrimSpace(text), "go test")
			})
			require.NotEmpty(t, titleLine)
			assert.True(t, strings.HasPrefix(titleLine, strings.Repeat(" ", 30)+"go test"), "%q", titleLine)
		})
	}
}

func spansText(spans []ovSpan) string {
	var b strings.Builder
	for _, span := range spans {
		b.WriteString(span.text)
	}
	return b.String()
}

func findLayoutLine(layout phaseLayout, match func(string) bool) (string, int) {
	return findLayoutLineFrom(layout, 0, match)
}

func findLayoutLineFrom(layout phaseLayout, start int, match func(string) bool) (string, int) {
	for i := max(start, 0); i < len(layout.lines); i++ {
		text := spansText(layout.lines[i].spans)
		if match(text) {
			return text, i
		}
	}
	return "", -1
}

func long300(c byte) string { return strings.Repeat(string(c), 300) }

func onlyLetters(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, ansi.Strip(text))
}

func TestPhaseEveryLineFitsAndKeepsText(t *testing.T) {
	title := long300('t')
	id := long300('i')
	sectionTitle := long300('S')
	countName := long300('c')
	label := long300('l')
	value := long300('v')
	side := long300('x')
	fact := long300('f')
	failure := long300('r')
	warning := long300('w')
	state := "plan " + strings.Repeat("z", 295)
	model := long300('m')
	change := long300('n')
	reason := long300('q')
	choice := long300('o')
	raw := long300('y')

	page := app.PhasePage{
		Phase: artifact.PhasePlan, Exists: true, Version: 1, Model: model,
		Path: "/project/plan.md", State: state, Symbol: pipeline.StateNeedsReview,
		Warning: warning, Choices: []string{choice},
		Facts:   []string{"Fact  " + fact, "Failure  " + failure},
		Problem: reason, Raw: raw,
		Outline: outline.Outline{
			Phase: artifact.PhasePlan,
			Sections: []outline.Section{{
				Heading: sectionTitle, Level: 2, Title: sectionTitle,
				Items: []outline.Item{
					{
						ID: id, Title: title,
						Key:    artifact.Field{Name: "ID", Value: id},
						Fields: []artifact.Field{{Name: label, Value: value}},
						Side:   side,
					},
					{
						ID: "P-1", Title: "Group",
						Key: artifact.Field{Name: "Phase", Value: "P-1"},
						Items: []outline.Item{{
							Key: artifact.Field{Name: countName, Value: "child"}, Title: "child",
						}},
					},
				},
			}},
		},
	}
	texts := []string{title, id, sectionTitle, countName, label, value, side,
		fact, failure, warning, state, model, change, reason, choice, raw}
	ov := overviewForPages("Markdown with goldmark", page)
	for _, width := range []int{80, 120} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			s := newTestPhaseScreen(width, 60, ov, artifact.PhasePlan, false)
			s.change, s.hasBar, s.hasChange = change, true, true
			s.handleKey(keyText('z'))
			layout := s.buildLines(bodyWidth(width))
			contentWidth := bodyWidth(width)
			var all strings.Builder
			for _, line := range layout.lines {
				lineWidth := spansWidth(line.spans)
				if line.row >= 0 {
					lineWidth++
				}
				assert.LessOrEqual(t, lineWidth, contentWidth, "%q", spansText(line.spans))
				all.WriteString(spansText(line.spans))
				all.WriteByte('\n')
			}
			letters := onlyLetters(all.String())
			for _, text := range texts {
				assert.Contains(t, letters, onlyLetters(text))
			}
		})
	}
}

func TestPhaseClosedSectionTitleCutKeepsRemarks(t *testing.T) {
	longTitle := long300('S')
	page := app.PhasePage{
		Phase: artifact.PhasePlan, Exists: true, Version: 1,
		State: "plan done", Symbol: pipeline.StateDone,
		Outline: outline.Outline{Phase: artifact.PhasePlan, Sections: []outline.Section{{
			Heading: longTitle, Level: 2, Title: longTitle,
			Items: []outline.Item{{
				ID: "P-1", Title: "Group",
				Key:   artifact.Field{Name: "Phase", Value: "P-1"},
				Items: []outline.Item{{Key: artifact.Field{Name: "Step", Value: "S-1"}, Title: "child"}},
			}},
		}}},
	}
	ov := overviewForPages("Markdown with goldmark", page)
	s := newTestPhaseScreen(80, 30, ov, artifact.PhasePlan, false)
	layout := s.buildLines(bodyWidth(80))
	var header string
	for _, line := range layout.lines {
		if strings.Contains(spansText(line.spans), "▸") {
			header = spansText(line.spans)
			break
		}
	}
	require.NotEmpty(t, header)
	assert.Contains(t, header, "…")
	assert.Contains(t, header, "1 step")
}

func TestPhaseKeysOnlyForExpandableRows(t *testing.T) {
	t.Run("wrong task_id with sections and original text", func(t *testing.T) {
		content := planFiveDecisions()
		page := pageFromContent(t, artifact.PhasePlan, content, "plan", pipeline.StateFailed)
		page.Problem = `field "task_id": value "other", want "M11"`
		page.Raw = content
		page.Warning = "pear cannot tell the state, because it cannot read plan.md."
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(120, 40, ov, artifact.PhasePlan, false)
		s.tree = buildPhaseTree(page, "")
		s.cursorKey = rawRowKey
		s.cursorPos = 0
		keys := keysText(s.keys())
		assert.NotContains(t, keys, "enter expand")
		assert.NotContains(t, keys, "enter collapse")
		assert.Contains(t, keys, "z ")
		s.handleKey(keyCode(tea.KeyEnter))
		assert.False(t, s.open[rawRowKey])
		s.handleKey(keyText('l'))
		assert.False(t, s.open[rawRowKey])

		selectPhaseNode(t, s, func(n *phaseNode) bool {
			return n.section && n.title == "Plan phases"
		})
		assert.Contains(t, keysText(s.keys()), "enter expand")
	})

	t.Run("file without frontmatter has no expandable row", func(t *testing.T) {
		page := app.PhasePage{
			Phase: artifact.PhasePlan, Exists: true, Path: "/project/plan.md",
			State: "plan", Problem: `no frontmatter between two "---" lines`, Raw: "---\ntask_id: M11\n",
		}
		ov := overviewForPages("Markdown with goldmark", page)
		s := newTestPhaseScreen(80, 24, ov, artifact.PhasePlan, false)
		keys := keysText(s.keys())
		assert.NotContains(t, keys, "enter")
		assert.NotContains(t, keys, "z expand all")
		assert.NotContains(t, keys, "z collapse all")
		assert.Contains(t, keys, "o editor")
	})
}
