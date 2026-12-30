package artifact

// Contract table column names.
const (
	ColumnID           = "ID"
	ColumnDependsOn    = "Depends on"
	ColumnStatus       = "Status"
	ColumnBlocking     = "Blocking"
	ColumnQuestion     = "Question"
	ColumnWhoCanAnswer = "Who can answer"
	ColumnAssumption   = "Assumption"
	ColumnRiskIfWrong  = "Risk if wrong"
	ColumnIngestID     = "Ingest ID"
	ColumnEvidence     = "Evidence"
	ColumnDecision     = "Decision"
	ColumnProposal     = "Proposal"
	ColumnReason       = "Reason"
	ColumnStep         = "Step"
	ColumnInstruction  = "Instruction"
	ColumnItem         = "Item"
	ColumnPhase        = "Phase"
	ColumnCommand      = "Command"
	ColumnResult       = "Result"
	ColumnCheck        = "Check"
	ColumnExitCode     = "Exit code"
	ColumnWhatHappened = "What happened"
	ColumnNeeded       = "Needed"
	ColumnAC           = "AC"
	ColumnVerdict      = "Verdict"
	ColumnNotes        = "Notes"
	ColumnSeverity     = "Severity"
	ColumnFinding      = "Finding"
	ColumnReturnsTo    = "Returns to"
	ColumnGoal         = "Goal"
)

// Contract value names.
const (
	BlockingYes = "yes"
	BlockingNo  = "no"

	AssumptionConfirmed    = "confirmed"
	AssumptionContradicted = "contradicted"
	AssumptionUnverified   = "unverified"

	SeverityBlocker = "blocker"
	SeverityNote    = "note"

	CriterionMet     = "met"
	CriterionPartial = "partial"
	CriterionNotMet  = "not met"
	CriterionGone    = "gone"
	CriterionNotGone = "not gone"
)
