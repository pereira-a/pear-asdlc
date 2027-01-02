package pipeline_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

func TestActionChoices(t *testing.T) {
	cases := []struct {
		name   string
		action pipeline.Action
		want   []pipeline.Choice
	}{
		{
			name:   "questions gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GateQuestions, Phase: artifact.PhaseIngest},
			want:   []pipeline.Choice{{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseIngest}},
		},
		{
			name:   "questions gate for research",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GateQuestions, Phase: artifact.PhaseResearch},
			want:   []pipeline.Choice{{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseResearch}},
		},
		{
			name:   "plan review gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GatePlanReview, Phase: artifact.PhasePlan},
			want: []pipeline.Choice{
				{Kind: pipeline.ChoiceApprove, Phase: artifact.PhasePlan},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhasePlan},
			},
		},
		{
			name:   "failed gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GateFailed, Phase: artifact.PhaseImplement},
			want: []pipeline.Choice{
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseImplement},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhasePlan},
			},
		},
		{
			name:   "no go gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GateNoGo, Phase: artifact.PhasePlan},
			want:   []pipeline.Choice{{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhasePlan}},
		},
		{
			name:   "repeated no go gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GateRepeatedNoGo, Phase: artifact.PhaseVerify},
			want: []pipeline.Choice{
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseImplement},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhasePlan},
				{Kind: pipeline.ChoiceVerify, Phase: artifact.PhaseVerify},
				{Kind: pipeline.ChoiceSkip, Phase: artifact.PhaseVerify},
			},
		},
		{
			name:   "branch missing gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GateBranchMissing, Phase: artifact.PhaseVerify},
			want:   nil,
		},
		{
			name:   "final review gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GateFinalReview, Phase: artifact.PhasePR},
			want: []pipeline.Choice{
				{Kind: pipeline.ChoicePR, Phase: artifact.PhasePR},
				{Kind: pipeline.ChoiceVerify, Phase: artifact.PhaseVerify},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseImplement},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhasePlan},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseIngest},
			},
		},
		{
			name:   "pr failed gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GatePRFailed, Phase: artifact.PhasePR},
			want: []pipeline.Choice{
				{Kind: pipeline.ChoicePR, Phase: artifact.PhasePR},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseImplement},
			},
		},
		{
			name:   "pr review gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GatePRReview, Phase: artifact.PhasePR},
			want: []pipeline.Choice{
				{Kind: pipeline.ChoiceApprove, Phase: artifact.PhasePR},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhasePR},
			},
		},
		{
			name:   "open failed gate",
			action: pipeline.Action{Kind: pipeline.ActionAsk, Gate: pipeline.GateOpenFailed, Phase: artifact.PhasePR},
			want: []pipeline.Choice{
				{Kind: pipeline.ChoiceOpen, Phase: artifact.PhasePR},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhasePR},
				{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseImplement},
			},
		},
		{
			name:   "run action",
			action: pipeline.Action{Kind: pipeline.ActionRun, Phase: artifact.PhasePlan},
			want:   nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.action.Choices())
		})
	}
}

func TestChoiceLabel(t *testing.T) {
	cases := []struct {
		name   string
		choice pipeline.Choice
		want   string
	}{
		{
			name:   "approve",
			choice: pipeline.Choice{Kind: pipeline.ChoiceApprove, Phase: artifact.PhasePlan},
			want:   "approve",
		},
		{
			name:   "feedback",
			choice: pipeline.Choice{Kind: pipeline.ChoiceFeedback, Phase: artifact.PhaseImplement},
			want:   "give feedback with pear-implement",
		},
		{
			name:   "verify",
			choice: pipeline.Choice{Kind: pipeline.ChoiceVerify, Phase: artifact.PhaseVerify},
			want:   "verify again",
		},
		{
			name:   "skip",
			choice: pipeline.Choice{Kind: pipeline.ChoiceSkip, Phase: artifact.PhaseVerify},
			want:   "skip verification",
		},
		{
			name:   "pr",
			choice: pipeline.Choice{Kind: pipeline.ChoicePR, Phase: artifact.PhasePR},
			want:   "open the pull request",
		},
		{
			name:   "open",
			choice: pipeline.Choice{Kind: pipeline.ChoiceOpen, Phase: artifact.PhasePR},
			want:   "try again",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.choice.Label())
		})
	}
}
