package artifact

import "fmt"

// CheckCounts compares the frontmatter counts with the items of a section.
// It returns no problems when the section cannot be read.
func (d *Document) CheckCounts(s ItemSection) []error {
	if s.Problem != nil || d.fields == nil {
		return nil
	}
	rule, ok := sectionRuleFor(d.phase, s.Heading)
	if !ok {
		return nil
	}
	var problems []error
	for _, check := range rule.counts {
		f := *d.fields
		f.errs = nil
		want, ok := f.integer(check.field, 0, true)
		if !ok {
			problems = append(problems, f.errs...)
			continue
		}
		got := check.count(s.Items)
		if want != got {
			problems = append(problems, fmt.Errorf(`%s: field %q is %d, but the section %q has %d`,
				d.file, check.field, want, s.Heading, got))
		}
	}
	return problems
}

// countItems counts the items that match the predicate.
func countItems(items []Item, match func(Item) bool) int {
	total := 0
	for _, item := range items {
		if match(item) {
			total++
		}
	}
	return total
}
