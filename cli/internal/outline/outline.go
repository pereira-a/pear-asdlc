// Package outline turns an artifact into all of its sections and items.
package outline

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// Outline holds the frontmatter, the sections and the other parts of one
// artifact.
type Outline struct {
	Phase    artifact.Phase
	Fields   []artifact.Field
	Top      []Section
	Sections []Section
	Else     Else
}

// Else holds the parts that the user needs rarely.
type Else struct {
	Fields   []artifact.Field
	Sections []Section
}

// Section is one heading of an artifact with its text and items.
type Section struct {
	Heading    string
	Level      int
	Title      string
	NeedsMe    bool
	StartsOpen bool
	Empty      bool
	Text       string
	Items      []Item
	// Column names the column that holds an item of a known section. It is
	// empty for a section that the templates do not have.
	Column string
	// Prose marks a known section that is text. Its tables are part of the
	// text, so their rows are not items of the section.
	Prose   bool
	Problem error
	Raw     string
}

// Item is one row of a table or one level 3 heading with its content.
type Item struct {
	ID     string
	Remark string
	Title  string
	Side   string
	Key    artifact.Field
	Fields []artifact.Field
	Text   string
	Items  []Item
	None   bool
	Refs   []string
}

// Read returns the outline of one artifact document. A document that does not
// exist gives an outline with only its phase.
func Read(doc *artifact.Document) Outline {
	out := Outline{Phase: doc.Phase()}
	if !doc.Exists() {
		return out
	}
	out.Fields, out.Else.Fields = splitFields(doc.Fields())
	var candidates []*candidate
	for _, fileSection := range fileSections(doc) {
		section, countProblem := readSection(doc, fileSection)
		switch {
		case fileSection.Level < 2 || fileSection.Heading == "Summary":
			out.Top = append(out.Top, section)
		case fileSection.Heading == "Changelog":
			out.Else.Sections = append(out.Else.Sections, section)
		default:
			candidates = append(candidates, &candidate{section: section, countProblem: countProblem})
		}
	}
	out.Sections = knownOutline(doc.Phase(), candidates)
	return out
}

// candidate is one level 2 file section before it is split into known sections.
type candidate struct {
	section        Section
	countProblem   bool
	assigned       map[int][]Item
	total          int
	firstEmitted   bool
	problemEmitted bool
}

// readProblem reports whether the candidate has a read problem.
func (c *candidate) readProblem() bool {
	return c.section.Problem != nil && !c.countProblem
}

// knownOutline splits and orders the level 2 sections with knownSections.
func knownOutline(phase artifact.Phase, candidates []*candidate) []Section {
	byHeading := prepareCandidates(phase, candidates)
	var out []Section
	for i, row := range knownSections {
		if row.phase != phase {
			continue
		}
		for _, c := range byHeading[row.heading] {
			out = append(out, c.rowSections(i, row, phase)...)
		}
	}
	for _, c := range candidates {
		if !isKnownHeading(phase, c.section.Heading) {
			out = append(out, c.section)
		}
	}
	return out
}

// prepareCandidates collects the known candidates and assigns their items.
func prepareCandidates(phase artifact.Phase, candidates []*candidate) map[string][]*candidate {
	byHeading := map[string][]*candidate{}
	for _, c := range candidates {
		if !isKnownHeading(phase, c.section.Heading) {
			continue
		}
		byHeading[c.section.Heading] = append(byHeading[c.section.Heading], c)
		c.prepare(phase)
	}
	return byHeading
}

// prepare assigns the items of one candidate to its known rows.
func (c *candidate) prepare(phase artifact.Phase) {
	if c.readProblem() {
		return
	}
	c.assigned = assignItems(c.section, phase, c.section.Heading)
	for _, items := range c.assigned {
		c.total += len(items)
	}
}

// rowSections returns the sections of one known row for a candidate.
func (c *candidate) rowSections(index int, row knownSection, phase artifact.Phase) []Section {
	if c.readProblem() {
		if c.problemEmitted {
			return nil
		}
		c.problemEmitted = true
		return []Section{c.problemSection(phase)}
	}
	items := c.assigned[index]
	if len(items) == 0 && (c.total > 0 || row.condition != nil) {
		return nil
	}
	return []Section{c.rowSection(row, items)}
}

// problemSection returns the single section of a heading with a read problem.
func (c *candidate) problemSection(phase artifact.Phase) Section {
	section := c.section
	section.Title = section.Heading
	section.NeedsMe, section.StartsOpen = headingFlags(phase, section.Heading)
	section.Empty = isEmptySection(section)
	if section.Empty {
		section.NeedsMe, section.StartsOpen = false, false
	}
	return section
}

// rowSection returns the section of one known row.
func (c *candidate) rowSection(row knownSection, items []Item) Section {
	section := Section{
		Heading:    c.section.Heading,
		Level:      c.section.Level,
		Title:      row.title,
		NeedsMe:    row.needsMe,
		StartsOpen: row.startsOpen || row.needsMe,
		Items:      items,
		Column:     row.titleColumn,
		Prose:      row.titleColumn == "",
	}
	if !c.firstEmitted {
		section.Text = c.section.Text
		if c.countProblem {
			section.Problem = c.section.Problem
			section.Raw = c.section.Raw
		}
		c.firstEmitted = true
	}
	section.Empty = isEmptySection(section)
	if section.Empty {
		section.NeedsMe, section.StartsOpen = false, false
	}
	return section
}

// splitFields separates the fields of "Everything else" from the other fields.
func splitFields(fields []artifact.Field) (main, other []artifact.Field) {
	for _, field := range fields {
		if isElseField(field.Name) {
			other = append(other, field)
			continue
		}
		main = append(main, field)
	}
	return main, other
}

// isElseField reports whether a frontmatter field belongs in "Everything else".
func isElseField(name string) bool {
	return name == "model" || name == "created_at" || strings.HasPrefix(name, "based_on_")
}

// fileSections returns the level 1 and 2 sections of the document body. The
// description of a pull request takes the rest of the file.
func fileSections(doc *artifact.Document) []markdown.Section {
	sections := markdown.Sections(doc.Body(), 2)
	if doc.Phase() != artifact.PhasePR {
		return sections
	}
	i := slices.IndexFunc(sections, func(s markdown.Section) bool {
		return s.Level == 2 && s.Heading == headingDescription
	})
	if i < 0 {
		return sections
	}
	sections = sections[:i+1]
	if text, ok := doc.PRDescription(); ok {
		sections[i].Text = text
	}
	return sections
}

// readSection builds one outline section from one file section.
func readSection(doc *artifact.Document, fileSection markdown.Section) (Section, bool) {
	section := Section{
		Heading: fileSection.Heading,
		Level:   fileSection.Level,
		Title:   fileSection.Heading,
	}
	if doc.Phase() == artifact.PhasePR && fileSection.Level == 2 && fileSection.Heading == headingDescription {
		section.Text = fileSection.Text
		section.Empty = isEmptySection(section)
		return section, false
	}
	var itemSection artifact.ItemSection
	if fileSection.Level == 2 {
		itemSection = doc.Items(fileSection.Heading)
		if itemSection.Problem != nil {
			section.Problem = itemSection.Problem
			section.Raw = fileSection.Source
			return section, false
		}
	}
	text, items, err := parseSectionBody(fileSection.Text)
	if err != nil {
		section.Problem = fmt.Errorf("%s: section %q: %w", doc.Phase().File(), fileSection.Heading, err)
		section.Raw = fileSection.Source
		return section, false
	}
	section.Text = text
	section.Items = items
	countProblem := false
	if fileSection.Level == 2 {
		if errs := doc.CheckCounts(itemSection); len(errs) > 0 {
			section.Problem = errors.Join(errs...)
			section.Raw = fileSection.Source
			countProblem = true
		}
	}
	section.Empty = isEmptySection(section)
	return section, countProblem
}

// isEmptySection reports whether a section has no text and only none items.
func isEmptySection(section Section) bool {
	if section.Problem != nil || !isNoneText(section.Text) {
		return false
	}
	for _, item := range section.Items {
		if !item.None {
			return false
		}
	}
	return true
}

// isNoneText reports whether text is empty or a none marker.
func isNoneText(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "none", "none.":
		return true
	}
	return false
}
