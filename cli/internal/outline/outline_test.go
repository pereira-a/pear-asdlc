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
}

// addItems adds the headings, rows and text of items.
func (c *blockCollector) addItems(items []outline.Item) {
	for _, item := range items {
		if item.Key.Name == "" && item.Key.Value != "" {
			c.headings = append(c.headings, item.Key.Value)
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
				c.headings = append(c.headings, block.Text)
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
		c.headings = append(c.headings, section.Heading)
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

// findSection returns the first section of an outline with the heading.
func findSection(out outline.Outline, heading string) *outline.Section {
	for i := range out.Sections {
		if out.Sections[i].Heading == heading {
			return &out.Sections[i]
		}
	}
	return nil
}
