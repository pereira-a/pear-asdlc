package artifact

import "fmt"

// countCheck is one frontmatter count and how to count its items.
type countCheck struct {
	field string
	count func(items []Item) int
}

// CheckCounts compares the frontmatter counts with the items of a section.
// It returns no text when the section has a problem.
func (d *Document) CheckCounts(s ItemSection) []string {
	if s.Problem != "" || d == nil || d.fields == nil {
		return nil
	}
	checks := countChecks(d.phase, s.Heading)
	var problems []string
	for _, check := range checks {
		f := *d.fields
		f.errs = nil
		want, ok := f.integer(check.field, 0, true)
		if !ok {
			for _, err := range f.errs {
				problems = append(problems, err.Error())
			}
			continue
		}
		got := check.count(s.Items)
		if want != got {
			problems = append(problems, fmt.Sprintf(`%s: field %q is %d, but the section %q has %d`,
				d.file, check.field, want, s.Heading, got))
		}
	}
	return problems
}

// countChecks returns the frontmatter counts for a file and section.
func countChecks(phase Phase, heading string) []countCheck {
	switch {
	case phase == PhaseIngest && heading == "Open questions":
		return []countCheck{
			{field: "open_questions", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					return !item.Resolved()
				})
			}},
			{field: "blocking_questions", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					value, _ := item.Value("Blocking")
					return value == "yes" && !item.Resolved()
				})
			}},
		}
	case phase == PhaseResearch && heading == "Open questions":
		return []countCheck{
			{field: "blocking_questions", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					value, _ := item.Value("Blocking")
					return value == "yes" && !item.Resolved()
				})
			}},
		}
	case phase == PhaseIngest && heading == "Assumptions":
		return []countCheck{
			{field: "assumptions", count: func(items []Item) int { return len(items) }},
		}
	case phase == PhaseResearch && heading == "Assumptions check":
		return []countCheck{
			{field: "contradicted_assumptions", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					value, _ := item.Value("Status")
					return value == "contradicted"
				})
			}},
		}
	case phase == PhasePlan && heading == "Decisions for review":
		return []countCheck{
			{field: "decisions_for_review", count: func(items []Item) int {
				return countItems(items, func(item Item) bool { return !item.Decided() })
			}},
		}
	case phase == PhasePlan && heading == "Phases and steps":
		return []countCheck{
			{field: "phases", count: func(items []Item) int { return len(items) }},
			{field: "steps", count: func(items []Item) int {
				total := 0
				for _, item := range items {
					total += len(item.Items)
				}
				return total
			}},
		}
	case phase == PhaseImplement && heading == "Deviations":
		return []countCheck{
			{field: "deviations", count: func(items []Item) int { return len(items) }},
		}
	case phase == PhaseVerify && heading == "Findings":
		return []countCheck{
			{field: "blockers", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					value, _ := item.Value("Severity")
					return value == "blocker"
				})
			}},
			{field: "notes", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					value, _ := item.Value("Severity")
					return value == "note"
				})
			}},
		}
	default:
		return nil
	}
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
