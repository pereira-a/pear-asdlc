package artifact

// countRule is one frontmatter count and how to count its items.
type countRule struct {
	field string
	count func(items []Item) int
}

// sectionRule is the columns, allowed values and count rules of one heading in
// one phase file. The table in the root AGENTS.md is the reference.
type sectionRule struct {
	phase   Phase
	heading string
	columns []string
	values  map[string][]string
	counts  []countRule
}

// sectionRules holds one row for each contract section of the artifact files.
var sectionRules = [...]sectionRule{
	{
		phase: PhaseIngest, heading: "Dependencies and blockers",
		columns: []string{"ID", "Depends on", "Status", "Blocking"},
		values:  map[string][]string{"Blocking": {"yes", "no"}},
	},
	{
		phase: PhaseIngest, heading: "Open questions",
		columns: []string{"ID", "Question", "Blocking", "Who can answer"},
		values:  map[string][]string{"Blocking": {"yes", "no"}},
		counts: []countRule{
			{field: "open_questions", count: func(items []Item) int {
				return countItems(items, func(item Item) bool { return !item.Resolved() })
			}},
			{field: "blocking_questions", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					value, _ := item.Value("Blocking")
					return value == "yes" && !item.Resolved()
				})
			}},
		},
	},
	{
		phase: PhaseIngest, heading: "Assumptions",
		columns: []string{"ID", "Assumption", "Risk if wrong"},
		counts: []countRule{
			{field: "assumptions", count: func(items []Item) int { return len(items) }},
		},
	},
	{
		phase: PhaseResearch, heading: "Open questions",
		columns: []string{"ID", "Question", "Blocking", "Who can answer"},
		values:  map[string][]string{"Blocking": {"yes", "no"}},
		counts: []countRule{
			{field: "blocking_questions", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					value, _ := item.Value("Blocking")
					return value == "yes" && !item.Resolved()
				})
			}},
		},
	},
	{
		phase: PhaseResearch, heading: "Assumptions check",
		columns: []string{"Ingest ID", "Status", "Evidence"},
		values:  map[string][]string{"Status": {"confirmed", "contradicted", "unverified"}},
		counts: []countRule{
			{field: "contradicted_assumptions", count: func(items []Item) int {
				return countItems(items, func(item Item) bool {
					value, _ := item.Value("Status")
					return value == "contradicted"
				})
			}},
		},
	},
	{
		phase: PhasePlan, heading: "Decisions for review",
		columns: []string{"ID", "Decision", "Proposal", "Reason"},
		counts: []countRule{
			{field: "decisions_for_review", count: func(items []Item) int {
				return countItems(items, func(item Item) bool { return !item.Decided() })
			}},
		},
	},
	{
		phase: PhasePlan, heading: "Phases and steps",
		columns: []string{"Step", "Instruction"},
		counts: []countRule{
			{field: "phases", count: func(items []Item) int { return len(items) }},
			{field: "steps", count: func(items []Item) int {
				total := 0
				for _, item := range items {
					total += len(item.Items)
				}
				return total
			}},
		},
	},
	{
		phase: PhasePlan, heading: "Not planned",
		columns: []string{"Item", "Reason"},
	},
	{
		phase: PhaseImplement, heading: "Phase verification",
		columns: []string{"Phase", "Command", "Result"},
	},
	{
		phase: PhaseImplement, heading: "Gate",
		columns: []string{"Check", "Command", "Exit code", "Result"},
	},
	{
		phase: PhaseImplement, heading: "Deviations",
		columns: []string{"ID", "Step", "What happened", "Needed"},
		counts: []countRule{
			{field: "deviations", count: func(items []Item) int { return len(items) }},
		},
	},
	{
		phase: PhaseVerify, heading: "Acceptance criteria",
		columns: []string{"AC", "Verdict", "Notes"},
		values:  map[string][]string{"Verdict": {"met", "partial", "not met", "gone", "not gone"}},
	},
	{
		phase: PhaseVerify, heading: "Findings",
		columns: []string{"ID", "Severity", "Finding", "Evidence", "Returns to"},
		values:  map[string][]string{"Severity": {"blocker", "note"}},
		counts: []countRule{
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
		},
	},
	{
		phase: PhasePR, heading: "Needs attention",
		columns: []string{"ID", "Item", "Needed"},
	},
}

// sectionRuleFor returns the rule of a heading in a phase file.
func sectionRuleFor(phase Phase, heading string) (sectionRule, bool) {
	for _, rule := range sectionRules {
		if rule.phase == phase && rule.heading == heading {
			return rule, true
		}
	}
	return sectionRule{}, false
}
