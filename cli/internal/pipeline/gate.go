package pipeline

import "github.com/pereira-a/pear-asdlc/cli/internal/artifact"

// GateKind names the gate of an action that asks the user.
type GateKind string

// The kinds of gates. A gate is empty when the action is not ActionAsk.
const (
	GateQuestions     GateKind = "questions"
	GatePlanReview    GateKind = "plan review"
	GateFailed        GateKind = "failed"
	GateNoGo          GateKind = "no go"
	GateRepeatedNoGo  GateKind = "repeated no go"
	GateBranchMissing GateKind = "branch missing"
	GateFinalReview   GateKind = "final review"
	GatePRFailed      GateKind = "pr failed"
	GatePRReview      GateKind = "pr review"
	GateOpenFailed    GateKind = "open failed"
)

// ChoiceKind names what a choice of a gate does.
type ChoiceKind string

// The kinds of gate choices.
const (
	ChoiceApprove  ChoiceKind = "approve"
	ChoiceFeedback ChoiceKind = "feedback"
	ChoiceVerify   ChoiceKind = "verify"
	ChoiceSkip     ChoiceKind = "skip"
	ChoicePR       ChoiceKind = "pr"
	ChoiceOpen     ChoiceKind = "open"
)

// Choice is one choice at a gate.
type Choice struct {
	Kind  ChoiceKind
	Phase artifact.Phase
}

// Label returns the text of one choice.
func (c Choice) Label() string {
	switch c.Kind {
	case ChoiceApprove:
		return "approve"
	case ChoiceFeedback:
		return "give feedback with pear-" + string(c.Phase)
	case ChoiceVerify:
		return "verify again"
	case ChoiceSkip:
		return "skip verification"
	case ChoicePR:
		return "open the pull request"
	case ChoiceOpen:
		return "try again"
	default:
		return string(c.Kind)
	}
}

// Choices returns the choices of a gate action, in the order shown to the user.
// It returns nil when the action is not a gate.
func (a Action) Choices() []Choice {
	switch a.Gate {
	case GateQuestions:
		return []Choice{{Kind: ChoiceFeedback, Phase: a.Phase}}
	case GatePlanReview:
		return []Choice{
			{Kind: ChoiceApprove, Phase: artifact.PhasePlan},
			{Kind: ChoiceFeedback, Phase: artifact.PhasePlan},
		}
	case GateFailed:
		return []Choice{
			{Kind: ChoiceFeedback, Phase: artifact.PhaseImplement},
			{Kind: ChoiceFeedback, Phase: artifact.PhasePlan},
		}
	case GateNoGo:
		return []Choice{{Kind: ChoiceFeedback, Phase: a.Phase}}
	case GateRepeatedNoGo:
		return []Choice{
			{Kind: ChoiceFeedback, Phase: artifact.PhaseImplement},
			{Kind: ChoiceFeedback, Phase: artifact.PhasePlan},
			{Kind: ChoiceVerify, Phase: artifact.PhaseVerify},
			{Kind: ChoiceSkip, Phase: artifact.PhaseVerify},
		}
	case GateFinalReview:
		return []Choice{
			{Kind: ChoicePR, Phase: artifact.PhasePR},
			{Kind: ChoiceVerify, Phase: artifact.PhaseVerify},
			{Kind: ChoiceFeedback, Phase: artifact.PhaseImplement},
			{Kind: ChoiceFeedback, Phase: artifact.PhasePlan},
			{Kind: ChoiceFeedback, Phase: artifact.PhaseIngest},
		}
	case GatePRFailed:
		return []Choice{
			{Kind: ChoicePR, Phase: artifact.PhasePR},
			{Kind: ChoiceFeedback, Phase: artifact.PhaseImplement},
		}
	case GatePRReview:
		return []Choice{
			{Kind: ChoiceApprove, Phase: artifact.PhasePR},
			{Kind: ChoiceFeedback, Phase: artifact.PhasePR},
		}
	case GateOpenFailed:
		return []Choice{
			{Kind: ChoiceOpen, Phase: artifact.PhasePR},
			{Kind: ChoiceFeedback, Phase: artifact.PhasePR},
			{Kind: ChoiceFeedback, Phase: artifact.PhaseImplement},
		}
	default:
		return nil
	}
}
