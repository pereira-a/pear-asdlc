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
	Problem    error
	Raw        string
}

// Item is one row of a table or one level 3 heading with its content.
type Item struct {
	ID     string
	Remark string
	Title  string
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
	for _, fileSection := range fileSections(doc) {
		section := readSection(doc, fileSection)
		switch {
		case fileSection.Level < 2 || fileSection.Heading == "Summary":
			out.Top = append(out.Top, section)
		case fileSection.Heading == "Changelog":
			out.Else.Sections = append(out.Else.Sections, section)
		default:
			out.Sections = append(out.Sections, section)
		}
	}
	return out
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
		return s.Level == 2 && s.Heading == "Description"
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
func readSection(doc *artifact.Document, fileSection markdown.Section) Section {
	section := Section{
		Heading: fileSection.Heading,
		Level:   fileSection.Level,
		Title:   fileSection.Heading,
	}
	if doc.Phase() == artifact.PhasePR && fileSection.Level == 2 && fileSection.Heading == "Description" {
		section.Text = fileSection.Text
		section.Empty = isEmptySection(section)
		return section
	}
	var itemSection artifact.ItemSection
	if fileSection.Level == 2 {
		itemSection = doc.Items(fileSection.Heading)
		if itemSection.Problem != nil {
			section.Problem = itemSection.Problem
			section.Raw = fileSection.Source
			return section
		}
	}
	text, items, err := parseSectionBody(fileSection.Text)
	if err != nil {
		section.Problem = fmt.Errorf("%s: section %q: %w", doc.Phase().File(), fileSection.Heading, err)
		section.Raw = fileSection.Source
		return section
	}
	section.Text = text
	section.Items = items
	if fileSection.Level == 2 {
		if errs := doc.CheckCounts(itemSection); len(errs) > 0 {
			section.Problem = errors.Join(errs...)
			section.Raw = fileSection.Source
		}
	}
	section.Empty = isEmptySection(section)
	return section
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
