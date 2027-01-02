package outline

import (
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// Texts that the known-section table repeats.
const (
	headingOpenQuestions      = "Open questions"
	headingAssumptionsCheck   = "Assumptions check"
	headingDecisionsForReview = "Decisions for review"
	headingPhaseVerification  = "Phase verification"
	headingGate               = "Gate"
	headingAcceptanceCriteria = "Acceptance criteria"
	headingFindings           = "Findings"
	headingDescription        = "Description"

	columnSource = "Source"

	titleBlockingQuestions = "Blocking questions"
	titleOtherQuestions    = "Other questions"
	titleChecksFailed      = "Checks that did not pass"
	titleDeviations        = "Deviations"
	titleGate              = "Gate"
	titleConstraints       = "Constraints"
	titleRisks             = "Risks"
	titleTests             = "Tests"
)

// knownSection is one outline section of a known heading.
type knownSection struct {
	phase       artifact.Phase
	heading     string
	title       string
	titleColumn string
	sideColumn  string
	condition   func(artifact.Item) bool
	needsMe     bool
	startsOpen  bool
}

// knownSections holds one row for each outline section of a known heading, in
// the order that Sections uses. A row without a condition gets the other items.
var knownSections = [...]knownSection{
	{
		phase: artifact.PhaseIngest, heading: headingOpenQuestions,
		title: titleBlockingQuestions, titleColumn: artifact.ColumnQuestion,
		condition: func(item artifact.Item) bool {
			return !item.Resolved() && item.Blocking() == artifact.BlockingYes
		},
		needsMe: true,
	},
	{
		phase: artifact.PhaseIngest, heading: "Dependencies and blockers",
		title: "Blocking dependencies", titleColumn: artifact.ColumnDependsOn,
		condition: func(item artifact.Item) bool {
			return item.Blocking() == artifact.BlockingYes
		},
		needsMe: true,
	},
	{
		phase: artifact.PhaseIngest, heading: headingOpenQuestions,
		title: titleOtherQuestions, titleColumn: artifact.ColumnQuestion,
	},
	{
		phase: artifact.PhaseIngest, heading: headingAcceptanceCriteria,
		title: "Acceptance criteria", titleColumn: "Criterion (verbatim)",
		sideColumn: artifact.ColumnStatus,
	},
	{
		phase: artifact.PhaseIngest, heading: "Assumptions",
		title: "Assumptions", titleColumn: artifact.ColumnAssumption,
		sideColumn: artifact.ColumnRiskIfWrong,
	},
	{
		phase: artifact.PhaseIngest, heading: "Scope",
		title: "Scope",
	},
	{
		phase: artifact.PhaseIngest, heading: "Dependencies and blockers",
		title: "Other dependencies", titleColumn: artifact.ColumnDependsOn,
	},
	{
		phase: artifact.PhaseIngest, heading: "Referenced material",
		title: "Referenced material", titleColumn: columnSource,
	},
	{
		phase: artifact.PhaseIngest, heading: "Hints for research",
		title: "Hints for research",
	},

	{
		phase: artifact.PhaseResearch, heading: headingOpenQuestions,
		title: titleBlockingQuestions, titleColumn: artifact.ColumnQuestion,
		condition: func(item artifact.Item) bool {
			return !item.Resolved() && item.Blocking() == artifact.BlockingYes
		},
		needsMe: true,
	},
	{
		phase: artifact.PhaseResearch, heading: headingAssumptionsCheck,
		title: "Contradicted assumptions", titleColumn: artifact.ColumnEvidence,
		condition: func(item artifact.Item) bool {
			return item.Status() == artifact.AssumptionContradicted
		},
		needsMe: true,
	},
	{
		phase: artifact.PhaseResearch, heading: headingOpenQuestions,
		title: titleOtherQuestions, titleColumn: artifact.ColumnQuestion,
	},
	{
		phase: artifact.PhaseResearch, heading: "Constraints",
		title: titleConstraints, titleColumn: "Constraint",
	},
	{
		phase: artifact.PhaseResearch, heading: titleRisks,
		title: titleRisks, titleColumn: "Risk", sideColumn: "Impact",
	},
	{
		phase: artifact.PhaseResearch, heading: "Acceptance criteria map",
		title: "Acceptance criteria map", titleColumn: artifact.ColumnAC,
	},
	{
		phase: artifact.PhaseResearch, heading: "Relevant code",
		title: "Relevant code", titleColumn: "Path",
	},
	{
		phase: artifact.PhaseResearch, heading: "Patterns to follow",
		title: "Patterns to follow", titleColumn: "Pattern",
	},
	{
		phase: artifact.PhaseResearch, heading: titleTests,
		title: titleTests,
	},
	{
		phase: artifact.PhaseResearch, heading: headingAssumptionsCheck,
		title: "Other assumptions", titleColumn: artifact.ColumnStatus,
	},
	{
		phase: artifact.PhaseResearch, heading: "Project guidance",
		title: "Project guidance", titleColumn: columnSource,
	},

	{
		phase: artifact.PhasePlan, heading: headingDecisionsForReview,
		title: "Open decisions", titleColumn: artifact.ColumnDecision,
		condition: func(item artifact.Item) bool { return !item.Decided() },
		needsMe:   true,
	},
	{
		phase: artifact.PhasePlan, heading: "Phases and steps",
		title: "Plan phases", titleColumn: artifact.ColumnInstruction,
	},
	{
		phase: artifact.PhasePlan, heading: "Approach",
		title: "Approach",
	},
	{
		phase: artifact.PhasePlan, heading: headingDecisionsForReview,
		title: "Decisions already made", titleColumn: artifact.ColumnDecision,
	},
	{
		phase: artifact.PhasePlan, heading: "Alternatives considered",
		title: "Alternatives considered", titleColumn: "Alternative",
	},
	{
		phase: artifact.PhasePlan, heading: "Test plan",
		title: "Test plan", titleColumn: "Test",
	},
	{
		phase: artifact.PhasePlan, heading: "Not planned",
		title: "Not planned", titleColumn: artifact.ColumnItem,
	},
	{
		phase: artifact.PhasePlan, heading: "Do not change",
		title: "Do not change", titleColumn: artifact.ColumnItem,
	},
	{
		phase: artifact.PhasePlan, heading: "External sources",
		title: "External sources", titleColumn: columnSource,
	},
	{
		phase: artifact.PhasePlan, heading: "Traceability",
		title: "Traceability", titleColumn: artifact.ColumnAC,
	},

	{
		phase: artifact.PhaseImplement, heading: headingGate,
		title: titleChecksFailed, titleColumn: artifact.ColumnResult,
		sideColumn: artifact.ColumnResult, condition: gateFailed,
		needsMe: true,
	},
	{
		phase: artifact.PhaseImplement, heading: headingPhaseVerification,
		title: titleChecksFailed, titleColumn: artifact.ColumnResult,
		sideColumn: artifact.ColumnResult, condition: phaseVerificationFailed,
		needsMe: true,
	},
	{
		phase: artifact.PhaseImplement, heading: titleDeviations,
		title: titleDeviations, titleColumn: artifact.ColumnWhatHappened,
		needsMe: true,
	},
	{
		phase: artifact.PhaseImplement, heading: "Step log",
		title: "Step log", titleColumn: artifact.ColumnStatus,
	},
	{
		phase: artifact.PhaseImplement, heading: headingPhaseVerification,
		title: "Plan phase verification", titleColumn: artifact.ColumnResult,
		sideColumn: artifact.ColumnResult,
	},
	{
		phase: artifact.PhaseImplement, heading: headingGate,
		title: titleGate, titleColumn: artifact.ColumnResult,
		sideColumn: artifact.ColumnResult,
	},
	{
		phase: artifact.PhaseImplement, heading: "Tests: red to green",
		title: "Tests: red to green", titleColumn: "Test",
	},
	{
		phase: artifact.PhaseImplement, heading: "Changed files vs plan",
		title: "Changed files", titleColumn: "File", sideColumn: "In plan",
	},

	{
		phase: artifact.PhaseVerify, heading: headingFindings,
		title: "Blockers", titleColumn: artifact.ColumnFinding,
		condition: func(item artifact.Item) bool {
			return item.Severity() == artifact.SeverityBlocker
		},
		needsMe: true,
	},
	{
		phase: artifact.PhaseVerify, heading: headingAcceptanceCriteria,
		title: "Criteria that are not met", titleColumn: artifact.ColumnVerdict,
		condition: acceptanceNotMet,
		needsMe:   true,
	},
	{
		phase: artifact.PhaseVerify, heading: headingFindings,
		title: "Notes", titleColumn: artifact.ColumnFinding,
	},
	{
		phase: artifact.PhaseVerify, heading: headingAcceptanceCriteria,
		title: "Other criteria", titleColumn: artifact.ColumnVerdict,
	},
	{
		phase: artifact.PhaseVerify, heading: "Gate (re-run)",
		title: "Gate, run again", titleColumn: artifact.ColumnCheck,
		sideColumn: artifact.ColumnResult,
	},
	{
		phase: artifact.PhaseVerify, heading: "Plan adherence",
		title: "Plan adherence",
	},
	{
		phase: artifact.PhaseVerify, heading: titleConstraints,
		title: titleConstraints, titleColumn: artifact.ColumnVerdict,
	},
	{
		phase: artifact.PhaseVerify, heading: "Weakened checks",
		title: "Weakened checks",
	},
	{
		phase: artifact.PhaseVerify, heading: "Conventions",
		title: "Conventions",
	},

	{
		phase: artifact.PhasePR, heading: "Needs attention",
		title: "Needs attention", titleColumn: artifact.ColumnItem,
		needsMe: true,
	},
	{
		phase: artifact.PhasePR, heading: "Title",
		title: "Title", startsOpen: true,
	},
	{
		phase: artifact.PhasePR, heading: headingDescription,
		title: "Description", startsOpen: true,
	},
	{
		phase: artifact.PhasePR, heading: "Conventions used",
		title: "Conventions used", titleColumn: "Part",
	},
}

// gateFailed reports whether a Gate row has an exit code other than 0 and no
// value not configured.
func gateFailed(item artifact.Item) bool {
	if gateRowNotConfigured(item) {
		return false
	}
	code, _ := item.Value(artifact.ColumnExitCode)
	return code != "0"
}

// gateRowNotConfigured reports whether a Gate row has the value not configured.
func gateRowNotConfigured(item artifact.Item) bool {
	if isNotConfigured(item.ID) {
		return true
	}
	for _, cell := range item.Fields {
		if isNotConfigured(cell) {
			return true
		}
	}
	return false
}

// isNotConfigured reports whether a cell value says not configured.
func isNotConfigured(cell string) bool {
	plain := strings.ToLower(strings.TrimSpace(markdown.Plain(cell)))
	return plain == "not configured" || strings.HasPrefix(plain, "not configured,") ||
		strings.HasPrefix(plain, "not configured (")
}

// phaseVerificationFailed reports whether a Phase verification row did not pass.
func phaseVerificationFailed(item artifact.Item) bool {
	result, _ := item.Value(artifact.ColumnResult)
	return result != "pass"
}

// acceptanceNotMet reports whether an acceptance criterion is not met.
func acceptanceNotMet(item artifact.Item) bool {
	verdict, _ := item.Value(artifact.ColumnVerdict)
	return slices.Contains([]string{
		artifact.CriterionPartial, artifact.CriterionNotMet, artifact.CriterionNotGone,
	}, verdict)
}

// contractItem returns the contract view of an outline item for a condition.
func contractItem(item Item) artifact.Item {
	fields := make(map[string]string, len(item.Fields))
	for _, field := range item.Fields {
		fields[field.Name] = field.Value
	}
	return artifact.Item{ID: item.ID, Remark: item.Remark, Fields: fields}
}

// hasTitleColumn reports whether a table item has the named column.
func hasTitleColumn(item Item, column string) bool {
	if column == "" {
		return false
	}
	if item.Key.Name == column {
		return true
	}
	for _, field := range item.Fields {
		if field.Name == column {
			return true
		}
	}
	return false
}

// isKnownHeading reports whether a heading has a known row in a phase.
func isKnownHeading(phase artifact.Phase, heading string) bool {
	for _, row := range knownSections {
		if row.phase == phase && row.heading == heading {
			return true
		}
	}
	return false
}

// rowIndexes returns the knownSections indexes of a phase and heading.
func rowIndexes(phase artifact.Phase, heading string) []int {
	var indexes []int
	for i, row := range knownSections {
		if row.phase == phase && row.heading == heading {
			indexes = append(indexes, i)
		}
	}
	return indexes
}

// headingFlags returns the flags of all rows of a heading.
func headingFlags(phase artifact.Phase, heading string) (needsMe, startsOpen bool) {
	for _, row := range knownSections {
		if row.phase != phase || row.heading != heading {
			continue
		}
		needsMe = needsMe || row.needsMe
		startsOpen = startsOpen || row.startsOpen || row.needsMe
	}
	return needsMe, startsOpen
}

// assignItems puts each item into its known row by its first matching condition.
func assignItems(section Section, phase artifact.Phase, heading string) map[int][]Item {
	indexes := rowIndexes(phase, heading)
	assigned := map[int][]Item{}
	unconditional := -1
	for _, index := range indexes {
		if knownSections[index].condition == nil {
			unconditional = index
		}
	}
	for _, item := range section.Items {
		target := unconditional
		if !item.None && item.Key.Name != "" {
			target = conditionRow(indexes, item, unconditional)
		}
		retitleItem(&item, knownSections[target].titleColumn, knownSections[target].sideColumn)
		assigned[target] = append(assigned[target], item)
	}
	return assigned
}

// conditionRow returns the first condition row that matches an item, or the
// unconditional row.
func conditionRow(indexes []int, item Item, unconditional int) int {
	for _, index := range indexes {
		row := knownSections[index]
		if row.condition == nil || !hasTitleColumn(item, row.titleColumn) {
			continue
		}
		if row.condition(contractItem(item)) {
			return index
		}
	}
	return unconditional
}
