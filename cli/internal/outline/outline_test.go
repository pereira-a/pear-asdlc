package outline_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
	"github.com/pereira-a/pear-asdlc/cli/internal/outline"
)

// writeDoc writes one artifact file into a temporary task folder and returns
// the document of the phase.
func writeDoc(t *testing.T, phase artifact.Phase, content string) *artifact.Document {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, phase.File()), []byte(content), 0o644))
	docs, err := artifact.ReadDocuments(dir)
	require.NoError(t, err)
	doc := docs[phase]
	require.NotNil(t, doc)
	return doc
}

// allSections returns every section of an outline, in its groups.
func allSections(out outline.Outline) []outline.Section {
	sections := append([]outline.Section{}, out.Top...)
	sections = append(sections, out.Sections...)
	return append(sections, out.Else.Sections...)
}

// row is one table row with the column names and cells in order.
type row struct {
	Columns []string
	Cells   []string
}

// normalText collapses all white space to one space.
func normalText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// blockCollector collects the headings, table rows and other text of an outline.
type blockCollector struct {
	headings []string
	rows     []row
	texts    []string
	seen     map[string]bool
}

// addHeading adds a heading one time.
func (c *blockCollector) addHeading(heading string) {
	if c.seen == nil {
		c.seen = map[string]bool{}
	}
	if c.seen[heading] {
		return
	}
	c.seen[heading] = true
	c.headings = append(c.headings, heading)
}

// addItems adds the headings, rows and text of items.
func (c *blockCollector) addItems(items []outline.Item) {
	for _, item := range items {
		if item.Key.Name == "" && item.Key.Value != "" {
			c.addHeading(item.Key.Value)
		}
		if item.Key.Name != "" {
			columns := []string{item.Key.Name}
			cells := []string{item.Key.Value}
			for _, field := range item.Fields {
				columns = append(columns, field.Name)
				cells = append(cells, field.Value)
			}
			c.rows = append(c.rows, row{Columns: columns, Cells: cells})
		}
		if item.Text != "" {
			c.texts = append(c.texts, normalText(item.Text))
		}
		c.addItems(item.Items)
	}
}

// addRaw adds the blocks of the source of a section with a read problem.
func (c *blockCollector) addRaw(section outline.Section) {
	for _, block := range markdown.Blocks(section.Raw) {
		switch block.Kind {
		case markdown.KindHeading:
			if block.Text != section.Heading {
				c.addHeading(block.Text)
			}
		case markdown.KindTable:
			for _, cells := range block.Rows {
				c.rows = append(c.rows, row{Columns: block.Columns, Cells: cells})
			}
		default:
			c.texts = append(c.texts, normalText(block.Text))
		}
	}
}

// addSection adds the blocks of one outline section.
func (c *blockCollector) addSection(section outline.Section) {
	if section.Heading != "" {
		c.addHeading(section.Heading)
	}
	if section.Problem != nil && section.Text == "" && len(section.Items) == 0 && section.Raw != "" {
		c.addRaw(section)
		return
	}
	if section.Text != "" {
		c.texts = append(c.texts, normalText(section.Text))
	}
	c.addItems(section.Items)
}

// outlineBlocks returns the headings, table rows and other text of an outline.
func outlineBlocks(out outline.Outline) (headings []string, rows []row, texts []string) {
	var collector blockCollector
	for _, section := range allSections(out) {
		collector.addSection(section)
	}
	return collector.headings, collector.rows, collector.texts
}

// requireComplete checks that the outline holds every block and field of doc.
func requireComplete(t *testing.T, doc *artifact.Document, out outline.Outline) {
	t.Helper()
	blocks := markdown.Blocks(doc.Body())

	var wantHeadings []string
	var wantRows []row
	var wantTexts []string
	for _, block := range blocks {
		switch {
		case block.Kind == markdown.KindHeading && block.Level <= 3:
			wantHeadings = append(wantHeadings, block.Text)
		case block.Kind == markdown.KindTable:
			for _, cells := range block.Rows {
				wantRows = append(wantRows, row{Columns: block.Columns, Cells: cells})
			}
		case block.Kind == markdown.KindHeading:
			wantTexts = append(wantTexts, normalText(block.Text))
		default:
			wantTexts = append(wantTexts, normalText(block.Text))
		}
	}

	gotHeadings, gotRows, texts := outlineBlocks(out)
	assert.ElementsMatch(t, wantHeadings, gotHeadings, "headings")
	assert.ElementsMatch(t, wantRows, gotRows, "table rows")
	for _, want := range wantTexts {
		if want == "" {
			continue
		}
		found := false
		for _, text := range texts {
			if strings.Contains(text, want) {
				found = true
				break
			}
		}
		assert.True(t, found, "text %q is missing from the outline", want)
	}

	fields := append(append([]artifact.Field{}, out.Fields...), out.Else.Fields...)
	assert.ElementsMatch(t, doc.Fields(), fields, "frontmatter fields")
}

// problemHeadings returns the headings of the sections with a problem.
func problemHeadings(out outline.Outline) []string {
	var headings []string
	for _, section := range allSections(out) {
		if section.Problem != nil {
			headings = append(headings, section.Heading)
		}
	}
	return headings
}

// templateDoc copies one skill template into a task folder and reads it.
func templateDoc(t *testing.T, phase artifact.Phase) *artifact.Document {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("..", "..", "..", "skills", "pear-"+string(phase), "assets", phase.File())
	data, err := os.ReadFile(src)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, phase.File()), data, 0o644))
	docs, err := artifact.ReadDocuments(dir)
	require.NoError(t, err)
	doc := docs[phase]
	require.NotNil(t, doc)
	return doc
}

func TestReadKeepsTemplates(t *testing.T) {
	problems := map[artifact.Phase][]string{
		artifact.PhaseIngest:   {"Open questions", "Assumptions"},
		artifact.PhaseResearch: {"Assumptions check", "Open questions"},
	}
	for _, phase := range artifact.Phases() {
		t.Run(phase.File(), func(t *testing.T) {
			doc := templateDoc(t, phase)
			out := outline.Read(doc)

			requireComplete(t, doc, out)
			assert.ElementsMatch(t, problems[phase], problemHeadings(out))
		})
	}
}

func TestReadKeepsTestdata(t *testing.T) {
	problems := map[string][]string{
		"finished-task/ingest.md":   {"Open questions", "Assumptions"},
		"finished-task/research.md": {"Assumptions check", "Open questions"},
		"failed-task/plan.md":       {"Not planned", "Phases and steps"},
	}
	for _, task := range []string{"finished-task", "ran-task", "failed-task"} {
		dir := filepath.Join("..", "artifact", "testdata", task)
		docs, err := artifact.ReadDocuments(dir)
		require.NoError(t, err)
		for _, phase := range artifact.Phases() {
			t.Run(task+"/"+phase.File(), func(t *testing.T) {
				doc := docs[phase]
				if !doc.Exists() {
					return
				}
				out := outline.Read(doc)

				requireComplete(t, doc, out)
				assert.ElementsMatch(t, problems[task+"/"+phase.File()], problemHeadings(out))
			})
		}
	}
}

func TestReadUnknownSection(t *testing.T) {
	doc := writeDoc(t, artifact.PhaseIngest, "---\n"+
		"task_id: task\nphase: ingest\nversion: 1\nstatus: complete\ngate: pass\n"+
		"open_questions: 1\nblocking_questions: 0\nassumptions: 0\n"+
		"---\n\n# Ingest: task\n\n"+
		"## Open questions\n\n"+
		"| ID | Question | Blocking | Who can answer | Extra |\n"+
		"|----|----------|----------|----------------|-------|\n"+
		"| Q-1 | Why? | no | PO | note |\n\n"+
		"## Custom table\n\n"+
		"| Key | Value |\n|-----|-------|\n| one | two |\n\n"+
		"## Custom text\n\nSome free text.\n")
	out := outline.Read(doc)

	var open *outline.Section
	var customTable *outline.Section
	var customText *outline.Section
	for i := range out.Sections {
		section := &out.Sections[i]
		switch section.Heading {
		case "Open questions":
			open = section
		case "Custom table":
			customTable = section
		case "Custom text":
			customText = section
		}
	}
	require.NotNil(t, open)
	require.NoError(t, open.Problem)
	require.Len(t, open.Items, 1)
	assert.Equal(t, artifact.Field{Name: "Extra", Value: "note"}, open.Items[0].Fields[3])

	require.NotNil(t, customTable)
	require.NoError(t, customTable.Problem)
	assert.Equal(t, "Custom table", customTable.Title)
	assert.False(t, customTable.NeedsMe)
	assert.False(t, customTable.StartsOpen)
	require.Len(t, customTable.Items, 1)
	assert.Equal(t, "one", customTable.Items[0].Title)
	assert.Equal(t, "one", customTable.Items[0].Key.Value)
	assert.Equal(t, []artifact.Field{{Name: "Value", Value: "two"}}, customTable.Items[0].Fields)

	require.NotNil(t, customText)
	require.NoError(t, customText.Problem)
	assert.Equal(t, "Custom text", customText.Title)
	assert.Equal(t, "Some free text.", customText.Text)
	assert.Empty(t, customText.Items)
}

func TestReadReportsProblem(t *testing.T) {
	cases := []struct {
		name       string
		phase      artifact.Phase
		content    string
		heading    string
		problem    string
		rawSection string
		other      string
		keepsItems bool
	}{
		{
			name:  "broken table in an unknown section",
			phase: artifact.PhasePlan,
			content: "---\ntask_id: task\nphase: plan\n---\n\n# Plan: task\n\n" +
				"## Broken\n\n| Item | Reason |\n|------|--------|\n| x | y | z |\n\n" +
				"## Not planned\n\n| Item | Reason |\n|------|--------|\n| keep | it |\n",
			heading:    "Broken",
			problem:    `plan.md: section "Broken": row "x" has 3 cells, want 2`,
			rawSection: "Broken",
			other:      "Not planned",
		},
		{
			name:  "broken table in Not planned",
			phase: artifact.PhasePlan,
			content: "---\ntask_id: task\nphase: plan\ndecisions_for_review: 1\n---\n\n# Plan: task\n\n" +
				"## Not planned\n\n| Item | Reason |\n|------|--------|\n| x | y | z |\n\n" +
				"## Decisions for review\n\n| ID | Decision | Proposal | Reason |\n" +
				"|----|----------|----------|--------|\n| DR-1 | Which one? | This one. | It is short. |\n",
			heading:    "Not planned",
			problem:    `plan.md: section "Not planned": row "x" has 3 cells, want 2`,
			rawSection: "Not planned",
			other:      "Decisions for review",
		},
		{
			name:  "unknown value in Blocking",
			phase: artifact.PhaseIngest,
			content: "---\ntask_id: task\nphase: ingest\n---\n\n# Ingest: task\n\n" +
				"## Open questions\n\n| ID | Question | Blocking | Who can answer |\n" +
				"|----|----------|----------|----------------|\n| Q-1 | Why? | maybe | PO |\n\n" +
				"## Dependencies and blockers\n\n| ID | Depends on | Status | Blocking |\n" +
				"|----|------------|--------|----------|\n| D-1 | Core task | done | no |\n",
			heading:    "Open questions",
			problem:    `ingest.md: section "Open questions": row "Q-1": column "Blocking": unknown value "maybe", want yes or no`,
			rawSection: "Open questions",
			other:      "Dependencies and blockers",
		},
		{
			name:  "wrong decisions for review keeps items",
			phase: artifact.PhasePlan,
			content: "---\ntask_id: task\nphase: plan\ndecisions_for_review: 2\n---\n\n# Plan: task\n\n" +
				"## Decisions for review\n\n| ID | Decision | Proposal | Reason |\n" +
				"|----|----------|----------|--------|\n| DR-1 | Which one? | This one. | It is short. |\n\n" +
				"## Not planned\n\n| Item | Reason |\n|------|--------|\n| keep | it |\n",
			heading:    "Decisions for review",
			problem:    `plan.md: field "decisions_for_review" is 2, but the section "Decisions for review" has 1`,
			rawSection: "Decisions for review",
			other:      "Not planned",
			keepsItems: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := writeDoc(t, tc.phase, tc.content)
			out := outline.Read(doc)

			var problem *outline.Section
			var other *outline.Section
			for i := range out.Sections {
				section := &out.Sections[i]
				if section.Problem != nil && section.Heading == tc.heading {
					problem = section
				}
				if section.Heading == tc.other {
					other = section
				}
			}
			require.NotNil(t, problem)
			assert.Equal(t, tc.heading, problem.Heading)
			assert.EqualError(t, problem.Problem, tc.problem)
			assert.Contains(t, problem.Raw, "## "+tc.rawSection)
			if tc.keepsItems {
				assert.NotEmpty(t, problem.Items, "a count problem keeps the items")
			} else {
				assert.Empty(t, problem.Items)
			}

			require.NotNil(t, other)
			assert.Empty(t, other.Problem)
			assert.NotEmpty(t, other.Items)
		})
	}
}

func TestReadItems(t *testing.T) {
	t.Run("table without IDs", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePlan, "---\ntask_id: task\nphase: plan\n---\n\n# Plan: task\n\n"+
			"## Custom\n\n| Key | Value |\n|-----|-------|\n| one | two |\n")
		out := outline.Read(doc)
		require.Len(t, out.Sections, 1)
		item := out.Sections[0].Items[0]
		assert.Empty(t, item.ID)
		assert.Empty(t, item.Remark)
		assert.Equal(t, "one", item.Title)
		assert.Equal(t, artifact.Field{Name: "Key", Value: "one"}, item.Key)
		assert.Equal(t, []artifact.Field{{Name: "Value", Value: "two"}}, item.Fields)
	})

	t.Run("first cell with an ID and more text", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePlan, "---\ntask_id: task\nphase: plan\n---\n\n# Plan: task\n\n"+
			"## Custom\n\n| Item | Reason |\n|------|--------|\n| T-1 `name` | why |\n")
		out := outline.Read(doc)
		item := out.Sections[0].Items[0]
		assert.Empty(t, item.ID)
		assert.Empty(t, item.Remark)
		assert.Equal(t, "T-1 `name`", item.Title)
	})

	t.Run("remark after an ID", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePR, "---\ntask_id: task\nphase: pr\n---\n\n# PR: task\n\n"+
			"## Needs attention\n\n| ID | Item | Needed |\n|----|------|--------|\n"+
			"| NA-1 (note) | Look | Fix it. |\n")
		out := outline.Read(doc)
		section := findSection(out, "Needs attention")
		require.NotNil(t, section)
		require.Len(t, section.Items, 1)
		item := section.Items[0]
		assert.Equal(t, "NA-1", item.ID)
		assert.Equal(t, "note", item.Remark)
		assert.Equal(t, "Look", item.Title)
	})

	t.Run("phase heading with a version and steps", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePlan, "---\ntask_id: task\nphase: plan\n---\n\n# Plan: task\n\n"+
			"## Phases and steps\n\n### P-1 (v2): Goal\n\n| Step | Instruction |\n|------|-------------|\n"+
			"| S-1 | Do it. |\n")
		out := outline.Read(doc)
		section := findSection(out, "Phases and steps")
		require.NotNil(t, section)
		require.Len(t, section.Items, 1)
		phase := section.Items[0]
		assert.Equal(t, "P-1", phase.ID)
		assert.Equal(t, "v2", phase.Remark)
		assert.Equal(t, "Goal", phase.Title)
		assert.Equal(t, artifact.Field{Value: "P-1 (v2): Goal"}, phase.Key)
		require.Len(t, phase.Items, 1)
		assert.Equal(t, "S-1", phase.Items[0].ID)
		assert.Equal(t, "Do it.", phase.Items[0].Title)
	})

	t.Run("level 3 heading without an ID", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePlan, "---\ntask_id: task\nphase: plan\n---\n\n# Plan: task\n\n"+
			"## Approach\n\n### Detail: one\n\nMore text.\n")
		out := outline.Read(doc)
		section := findSection(out, "Approach")
		require.NotNil(t, section)
		require.Len(t, section.Items, 1)
		item := section.Items[0]
		assert.Empty(t, item.ID)
		assert.Empty(t, item.Remark)
		assert.Equal(t, "Detail: one", item.Title)
		assert.Equal(t, "Detail: one", item.Key.Value)
		assert.Equal(t, "More text.", item.Text)
	})

	t.Run("refs without duplicates and without the own ID", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePlan, "---\ntask_id: task\nphase: plan\n---\n\n# Plan: task\n\n"+
			"## Links\n\n| ID | Thing |\n|----|-------|\n| X-1 | See X-1 and V-2 and Q-3 and V-2. |\n\n"+
			"### S-4: Read V-9\n\nBody names R-4.\n")
		out := outline.Read(doc)
		section := findSection(out, "Links")
		require.NotNil(t, section)
		require.Len(t, section.Items, 2)
		assert.ElementsMatch(t, []string{"V-2", "Q-3"}, section.Items[0].Refs)
		assert.ElementsMatch(t, []string{"V-9", "R-4"}, section.Items[1].Refs)
	})

	t.Run("none row and None text are empty", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePlan, "---\ntask_id: task\nphase: plan\n---\n\n# Plan: task\n\n"+
			"## Custom none\n\n| Item | Reason |\n|------|--------|\n| none | |\n\n"+
			"## Custom text\n\nNone.\n")
		out := outline.Read(doc)
		none := findSection(out, "Custom none")
		require.NotNil(t, none)
		assert.True(t, none.Empty)
		require.Len(t, none.Items, 1)
		assert.True(t, none.Items[0].None)
		text := findSection(out, "Custom text")
		require.NotNil(t, text)
		assert.True(t, text.Empty)
		assert.Empty(t, text.Items)
	})

	t.Run("pr description with headings and a table", func(t *testing.T) {
		content := "---\ntask_id: task\nphase: pr\n---\n\n# PR: task\n\n" +
			"## Title\n\n`feat: x`\n\n## Description\n\nIntro.\n\n### Inner\n\n" +
			"| A | B |\n|---|---|\n| 1 | 2 |\n\n## Changes\n\nMore text.\n"
		doc := writeDoc(t, artifact.PhasePR, content)
		out := outline.Read(doc)
		description := findSection(out, "Description")
		require.NotNil(t, description)
		assert.Empty(t, description.Items)
		assert.Contains(t, description.Text, "### Inner")
		assert.Contains(t, description.Text, "| A | B |")
		assert.Contains(t, description.Text, "## Changes")
		assert.NotNil(t, findSection(out, "Title"))
		assert.Nil(t, findSection(out, "Inner"))
		assert.Nil(t, findSection(out, "Changes"))
	})

	t.Run("document that does not exist", func(t *testing.T) {
		docs, err := artifact.ReadDocuments(t.TempDir())
		require.NoError(t, err)
		out := outline.Read(docs[artifact.PhasePlan])
		assert.Equal(t, outline.Outline{Phase: artifact.PhasePlan}, out)
	})
}

func TestReadKeepsRepeatedSections(t *testing.T) {
	t.Run("repeated known text section", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePlan, "---\ntask_id: task\nphase: plan\n---\n\n# Plan: task\n\n"+
			"## Approach\n\nFirst.\n\n## Approach\n\nSECOND TEXT.\n")
		out := outline.Read(doc)
		require.Len(t, out.Sections, 2)
		assert.Equal(t, "Approach", out.Sections[0].Heading)
		assert.Equal(t, "First.", out.Sections[0].Text)
		assert.Equal(t, "Approach", out.Sections[1].Heading)
		assert.Equal(t, "SECOND TEXT.", out.Sections[1].Text)
	})

	t.Run("open decision in a repeated known section", func(t *testing.T) {
		doc := writeDoc(t, artifact.PhasePlan, "---\ntask_id: task\nphase: plan\ndecisions_for_review: 0\n---\n\n# Plan: task\n\n"+
			"## Decisions for review\n\n| ID | Decision | Proposal | Reason |\n"+
			"|----|----------|----------|--------|\n"+
			"| DR-1 (decided) | Done? | Yes. | It is settled. |\n\n"+
			"## Decisions for review\n\n| ID | Decision | Proposal | Reason |\n"+
			"|----|----------|----------|--------|\n"+
			"| DR-2 | Which one? | This one. | It is short. |\n")
		out := outline.Read(doc)
		open := findSectionByTitle(out, "Open decisions")
		require.NotNil(t, open)
		require.Len(t, open.Items, 1)
		assert.Equal(t, "DR-2", open.Items[0].ID)
		decided := findSectionByTitle(out, "Decisions already made")
		require.NotNil(t, decided)
		require.Len(t, decided.Items, 1)
		assert.Equal(t, "DR-1", decided.Items[0].ID)
	})
}

// findSection returns the first section of an outline with the heading.
func findSection(out outline.Outline, heading string) *outline.Section {
	for i := range out.Sections {
		if out.Sections[i].Heading == heading {
			return &out.Sections[i]
		}
	}
	return nil
}

func TestReadPutsOpenDecisionsFirst(t *testing.T) {
	docs, err := artifact.ReadDocuments(filepath.Join("..", "artifact", "testdata", "ran-task"))
	require.NoError(t, err)
	out := outline.Read(docs[artifact.PhasePlan])

	require.NotEmpty(t, out.Sections)
	first := out.Sections[0]
	assert.Equal(t, "Open decisions", first.Title)
	assert.True(t, first.NeedsMe)
	assert.True(t, first.StartsOpen)
	require.Len(t, first.Items, 1)
	assert.Equal(t, "DR-3", first.Items[0].ID)

	decided := findSectionByTitle(out, "Decisions already made")
	require.NotNil(t, decided)
	assert.False(t, decided.NeedsMe)
	assert.False(t, decided.StartsOpen)
	var ids []string
	for _, item := range decided.Items {
		ids = append(ids, item.ID)
	}
	assert.Equal(t, []string{"DR-1", "DR-2"}, ids)
}

// sectionFacts is the title and the flags of one section.
type sectionFacts struct {
	Title      string
	NeedsMe    bool
	StartsOpen bool
}

func TestReadKnownSections(t *testing.T) {
	ranDocs, err := artifact.ReadDocuments(filepath.Join("..", "artifact", "testdata", "ran-task"))
	require.NoError(t, err)
	failedDocs, err := artifact.ReadDocuments(filepath.Join("..", "artifact", "testdata", "failed-task"))
	require.NoError(t, err)

	cases := []struct {
		name     string
		doc      *artifact.Document
		sections []sectionFacts
	}{
		{
			name: "ingest template",
			doc:  templateDoc(t, artifact.PhaseIngest),
			sections: []sectionFacts{
				{"Blocking questions", true, true},
				{"Blocking dependencies", true, true},
				{"Acceptance criteria", false, false},
				{"Assumptions", false, false},
				{"Scope", false, false},
				{"Referenced material", false, false},
				{"Hints for research", false, false},
			},
		},
		{
			name: "research template",
			doc:  templateDoc(t, artifact.PhaseResearch),
			sections: []sectionFacts{
				{"Open questions", true, true},
				{"Assumptions check", true, true},
				{"Constraints", false, false},
				{"Risks", false, false},
				{"Acceptance criteria map", false, false},
				{"Relevant code", false, false},
				{"Patterns to follow", false, false},
				{"Tests", false, false},
				{"Project guidance", false, false},
			},
		},
		{
			name: "plan template",
			doc:  templateDoc(t, artifact.PhasePlan),
			sections: []sectionFacts{
				{"Open decisions", true, true},
				{"Plan phases", false, false},
				{"Approach", false, false},
				{"Alternatives considered", false, false},
				{"Test plan", false, false},
				{"Not planned", false, false},
				{"Do not change", false, false},
				{"External sources", false, false},
				{"Traceability", false, false},
			},
		},
		{
			name: "implement template",
			doc:  templateDoc(t, artifact.PhaseImplement),
			sections: []sectionFacts{
				{"Deviations", false, false},
				{"Step log", false, false},
				{"Plan phase verification", false, false},
				{"Gate", false, false},
				{"Tests: red to green", false, false},
				{"Changed files", false, false},
			},
		},
		{
			name: "verify template",
			doc:  templateDoc(t, artifact.PhaseVerify),
			sections: []sectionFacts{
				{"Notes", false, false},
				{"Other criteria", false, false},
				{"Gate, run again", false, false},
				{"Plan adherence", false, false},
				{"Constraints", false, false},
				{"Weakened checks", false, false},
				{"Conventions", false, false},
			},
		},
		{
			name: "pr template",
			doc:  templateDoc(t, artifact.PhasePR),
			sections: []sectionFacts{
				{"Needs attention", true, true},
				{"Title", false, true},
				{"Description", false, true},
				{"Conventions used", false, false},
			},
		},
		{
			name: "implement failed",
			doc:  failedDocs[artifact.PhaseImplement],
			sections: []sectionFacts{
				{"Checks that did not pass", true, true},
				{"Checks that did not pass", true, true},
				{"Deviations", true, true},
				{"Gate", false, false},
			},
		},
		{
			name: "verify failed",
			doc:  failedDocs[artifact.PhaseVerify],
			sections: []sectionFacts{
				{"Blockers", true, true},
				{"Criteria that are not met", true, true},
				{"Notes", false, false},
				{"Other criteria", false, false},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := outline.Read(tc.doc)
			var got []sectionFacts
			for _, section := range out.Sections {
				got = append(got, sectionFacts{section.Title, section.NeedsMe, section.StartsOpen})
			}
			assert.Equal(t, tc.sections, got)
		})
	}

	titles := []struct {
		name     string
		doc      *artifact.Document
		section  string
		heading  string
		index    int
		hasChild bool
		want     string
	}{
		{"question", templateDoc(t, artifact.PhaseIngest), "Blocking questions", "", 0, false,
			`What latency counts as "fast enough" for AC-2?`},
		{"depends on", templateDoc(t, artifact.PhaseIngest), "Blocking dependencies", "", 0, false,
			"PROJ-118 (schema change)"},
		{"criterion", templateDoc(t, artifact.PhaseIngest), "Acceptance criteria", "", 0, false, "..."},
		{"assumption", templateDoc(t, artifact.PhaseIngest), "Assumptions", "", 0, false, "..."},
		{"source", templateDoc(t, artifact.PhaseIngest), "Referenced material", "", 0, false,
			"<link or path>"},
		{"evidence", ranDocs[artifact.PhaseResearch], "Contradicted assumptions", "", 0, false,
			"The code does not repeat the text."},
		{"constraint", templateDoc(t, artifact.PhaseResearch), "Constraints", "", 0, false,
			"Event schemas must stay backward compatible"},
		{"risk", templateDoc(t, artifact.PhaseResearch), "Risks", "", 0, false, "..."},
		{"ac", templateDoc(t, artifact.PhaseResearch), "Acceptance criteria map", "", 0, false, "AC-1"},
		{"path", templateDoc(t, artifact.PhaseResearch), "Relevant code", "", 0, false,
			"`src/main/kotlin/.../OrderConsumer.kt`"},
		{"pattern", templateDoc(t, artifact.PhaseResearch), "Patterns to follow", "", 0, false,
			"Retry with backoff"},
		{"status", ranDocs[artifact.PhaseResearch], "Other assumptions", "", 0, false, "confirmed"},
		{"decision", ranDocs[artifact.PhasePlan], "Open decisions", "", 0, false,
			"Which output format do you want?"},
		{"instruction", templateDoc(t, artifact.PhasePlan), "Plan phases", "", 0, true,
			"Add the test `retriesFailedOrder` to `OrderConsumerTest`."},
		{"alternative", templateDoc(t, artifact.PhasePlan), "Alternatives considered", "", 0, false, "..."},
		{"test plan", templateDoc(t, artifact.PhasePlan), "Test plan", "", 0, false,
			"`retriesFailedOrder`"},
		{"not planned item", templateDoc(t, artifact.PhasePlan), "Not planned", "", 0, false, "none"},
		{"do not change item", templateDoc(t, artifact.PhasePlan), "Do not change", "", 0, false,
			"`OrderEvent` schema"},
		{"external source", templateDoc(t, artifact.PhasePlan), "External sources", "", 0, false,
			"<https://docs.example.com/retry>"},
		{"traceability ac", templateDoc(t, artifact.PhasePlan), "Traceability", "", 0, false, "AC-1"},
		{"result failed", failedDocs[artifact.PhaseImplement], "Checks that did not pass", "Gate",
			0, false, "Tests"},
		{"result verification", failedDocs[artifact.PhaseImplement], "Checks that did not pass",
			"Phase verification", 0, false, "fail"},
		{"what happened", failedDocs[artifact.PhaseImplement], "Deviations", "", 0, false,
			"The parser did not compile."},
		{"step status", templateDoc(t, artifact.PhaseImplement), "Step log", "", 0, false, "done"},
		{"phase result", templateDoc(t, artifact.PhaseImplement), "Plan phase verification", "", 0,
			false, "pass"},
		{"gate result", templateDoc(t, artifact.PhaseImplement), "Gate", "", 0, false, "Format"},
		{"test red green", templateDoc(t, artifact.PhaseImplement), "Tests: red to green", "", 0,
			false, "T-1 `retriesFailedOrder`"},
		{"file", templateDoc(t, artifact.PhaseImplement), "Changed files", "", 0, false,
			"`src/main/kotlin/.../RetryPolicy.kt`"},
		{"finding", failedDocs[artifact.PhaseVerify], "Blockers", "", 0, false,
			"The plan misses the import."},
		{"verdict", failedDocs[artifact.PhaseVerify], "Criteria that are not met", "", 0, false,
			"partial"},
		{"verdict other", failedDocs[artifact.PhaseVerify], "Other criteria", "", 0, false, "met"},
		{"check", templateDoc(t, artifact.PhaseVerify), "Gate, run again", "", 0, false, "Format"},
		{"constraint verdict", templateDoc(t, artifact.PhaseVerify), "Constraints", "", 0, false,
			"honored"},
		{"attention item", templateDoc(t, artifact.PhasePR), "Needs attention", "", 0, false,
			"Commit `f7a8b9c` does not follow the commit format."},
		{"part", templateDoc(t, artifact.PhasePR), "Conventions used", "", 0, false, "Title format"},
	}
	for _, tc := range titles {
		t.Run("title "+tc.name, func(t *testing.T) {
			out := outline.Read(tc.doc)
			var section *outline.Section
			if tc.heading == "" {
				section = findSectionByTitle(out, tc.section)
			} else {
				section = findSectionByTitleAndHeading(out, tc.section, tc.heading)
			}
			require.NotNil(t, section, tc.section)
			require.Greater(t, len(section.Items), tc.index)
			item := section.Items[tc.index]
			if tc.hasChild {
				require.NotEmpty(t, item.Items)
				item = item.Items[0]
			}
			assert.Equal(t, tc.want, item.Title)
		})
	}
}

// findSectionByTitleAndHeading returns the first section with the title and heading.
func findSectionByTitleAndHeading(out outline.Outline, title, heading string) *outline.Section {
	for i := range out.Sections {
		if out.Sections[i].Title == title && out.Sections[i].Heading == heading {
			return &out.Sections[i]
		}
	}
	return nil
}

// findSectionByTitle returns the first section of an outline with the title.
func findSectionByTitle(out outline.Outline, title string) *outline.Section {
	for i := range out.Sections {
		if out.Sections[i].Title == title {
			return &out.Sections[i]
		}
	}
	return nil
}

func TestReadSideRemarks(t *testing.T) {
	cases := []struct {
		name    string
		doc     *artifact.Document
		section string
		index   int
		want    string
	}{
		{"ingest assumptions", templateDoc(t, artifact.PhaseIngest), "Assumptions", 0, "low / medium / high"},
		{"ingest criteria", templateDoc(t, artifact.PhaseIngest), "Acceptance criteria", 0, "active"},
		{"research risks", templateDoc(t, artifact.PhaseResearch), "Risks", 0, "low / medium / high"},
		{"implement gate", templateDoc(t, artifact.PhaseImplement), "Gate", 0, "no changes"},
		{"implement phase verification", templateDoc(t, artifact.PhaseImplement), "Plan phase verification", 0, "pass"},
		{"implement changed files", templateDoc(t, artifact.PhaseImplement), "Changed files", 0, "yes (S-2, NEW)"},
		{"verify gate rerun", templateDoc(t, artifact.PhaseVerify), "Gate, run again", 0, "no issues"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := outline.Read(tc.doc)
			section := findSectionByTitle(out, tc.section)
			require.NotNil(t, section)
			require.Greater(t, len(section.Items), tc.index)
			assert.Equal(t, tc.want, section.Items[tc.index].Side)
		})
	}

	t.Run("field stays in fields", func(t *testing.T) {
		out := outline.Read(templateDoc(t, artifact.PhaseIngest))
		section := findSectionByTitle(out, "Assumptions")
		require.NotNil(t, section)
		require.NotEmpty(t, section.Items)
		var found bool
		for _, field := range section.Items[0].Fields {
			if field.Name == "Risk if wrong" {
				found = true
			}
		}
		assert.True(t, found)
	})

	t.Run("no side for other sections", func(t *testing.T) {
		out := outline.Read(templateDoc(t, artifact.PhasePlan))
		section := findSectionByTitle(out, "Test plan")
		require.NotNil(t, section)
		require.NotEmpty(t, section.Items)
		assert.Empty(t, section.Items[0].Side)
	})
}

func TestRefs(t *testing.T) {
	assert.Equal(t, []string{"AC-2", "S-4"}, outline.Refs("See AC-2 and S-4, also AC-2."))
	assert.Empty(t, outline.Refs("no ids here"))
}
