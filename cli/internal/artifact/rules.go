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
		columns: []string{ColumnID, ColumnDependsOn, ColumnStatus, ColumnBlocking},
		values:  map[string][]string{ColumnBlocking: {BlockingYes, BlockingNo}},
	},
	{
		phase: PhaseIngest, heading: "Open questions",
		columns: []string{ColumnID, ColumnQuestion, ColumnBlocking, ColumnWhoCanAnswer},
		values:  map[string][]string{ColumnBlocking: {BlockingYes, BlockingNo}},
		counts: []countRule{
			{field: "open_questions", count: countOf(Item.open)},
			{field: "blocking_questions", count: countOf(Item.blocks)},
		},
	},
	{
		phase: PhaseIngest, heading: "Assumptions",
		columns: []string{ColumnID, ColumnAssumption, ColumnRiskIfWrong},
		counts: []countRule{
			{field: "assumptions", count: countAll},
		},
	},
	{
		phase: PhaseResearch, heading: "Open questions",
		columns: []string{ColumnID, ColumnQuestion, ColumnBlocking, ColumnWhoCanAnswer},
		values:  map[string][]string{ColumnBlocking: {BlockingYes, BlockingNo}},
		counts: []countRule{
			{field: "blocking_questions", count: countOf(Item.blocks)},
		},
	},
	{
		phase: PhaseResearch, heading: "Assumptions check",
		columns: []string{ColumnIngestID, ColumnStatus, ColumnEvidence},
		values:  map[string][]string{ColumnStatus: {AssumptionConfirmed, AssumptionContradicted, AssumptionUnverified}},
		counts: []countRule{
			{field: "contradicted_assumptions", count: countOf(func(item Item) bool { return item.Status() == AssumptionContradicted })},
		},
	},
	{
		phase: PhasePlan, heading: "Decisions for review",
		columns: []string{ColumnID, ColumnDecision, ColumnProposal, ColumnReason},
		counts: []countRule{
			{field: "decisions_for_review", count: countOf(func(item Item) bool { return !item.Decided() })},
		},
	},
	{
		phase: PhasePlan, heading: "Phases and steps",
		columns: []string{ColumnStep, ColumnInstruction},
		counts: []countRule{
			{field: "phases", count: countAll},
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
		columns: []string{ColumnItem, ColumnReason},
	},
	{
		phase: PhaseImplement, heading: "Phase verification",
		columns: []string{ColumnPhase, ColumnCommand, ColumnResult},
	},
	{
		phase: PhaseImplement, heading: "Gate",
		columns: []string{ColumnCheck, ColumnCommand, ColumnExitCode, ColumnResult},
	},
	{
		phase: PhaseImplement, heading: "Deviations",
		columns: []string{ColumnID, ColumnStep, ColumnWhatHappened, ColumnNeeded},
		counts: []countRule{
			{field: "deviations", count: countAll},
		},
	},
	{
		phase: PhaseVerify, heading: "Acceptance criteria",
		columns: []string{ColumnAC, ColumnVerdict, ColumnNotes},
		values: map[string][]string{ColumnVerdict: {
			CriterionMet, CriterionPartial, CriterionNotMet, CriterionGone, CriterionNotGone,
		}},
	},
	{
		phase: PhaseVerify, heading: "Findings",
		columns: []string{ColumnID, ColumnSeverity, ColumnFinding, ColumnEvidence, ColumnReturnsTo},
		values:  map[string][]string{ColumnSeverity: {SeverityBlocker, SeverityNote}},
		counts: []countRule{
			{field: "blockers", count: countOf(func(item Item) bool { return item.Severity() == SeverityBlocker })},
			{field: "notes", count: countOf(func(item Item) bool { return item.Severity() == SeverityNote })},
		},
	},
	{
		phase: PhasePR, heading: "Needs attention",
		columns: []string{ColumnID, ColumnItem, ColumnNeeded},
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
