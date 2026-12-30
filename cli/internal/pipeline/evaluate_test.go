package pipeline_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

const (
	verifiedCommit = "f7a8b9c"
	branchTipMatch = "f7a8b9c0123456789abcdef0123456789abcdef"
	branchTipOther = "1234567890abcdef1234567890abcdef12345678"
	prURL          = "https://github.com/owner/repo/pull/42"
	repeatedNoGo   = "decide how to continue after the repeated NO_GO\n" +
		"  - send it back: run pear-implement with your feedback\n" +
		"  - fix it yourself: commit the fix, then run pear-verify\n" +
		"  - overrule: ask pear-verify to record a skip\n" +
		"  - change the task: edit the task spec, then run pear-ingest"
)

func ingestDone() *artifact.Ingest {
	return &artifact.Ingest{Version: 1, Status: artifact.StatusComplete, Gate: artifact.GatePass}
}

func researchDone() *artifact.Research {
	return &artifact.Research{Version: 1, BasedOnIngest: 1, Status: artifact.StatusComplete, Gate: artifact.GatePass}
}

func planApproved() *artifact.Plan {
	return &artifact.Plan{Version: 1, BasedOnIngest: 1, BasedOnResearch: 1, Status: artifact.StatusComplete, Review: artifact.ReviewApproved}
}

func implementDone() *artifact.Implement {
	return &artifact.Implement{
		Version: 1, BasedOnPlan: 1, Status: artifact.StatusComplete, Gate: artifact.GatePass,
		Branch: "feat/finished-task", StepsTotal: 4, StepsDone: 4,
	}
}

func verifyGo() *artifact.Verify {
	return &artifact.Verify{
		Version: 1, BasedOnPlan: 1, BasedOnImplement: 1, Status: artifact.StatusComplete,
		Verdict: artifact.VerdictGo, VerifiedCommit: verifiedCommit,
	}
}

func prDone() *artifact.PR {
	return &artifact.PR{Version: 1, BasedOnVerify: 1, Status: artifact.StatusComplete, URL: prURL}
}

// taskUntilVerify returns a task where every phase before verify is done.
func taskUntilVerify() artifact.Task {
	return artifact.Task{
		ID:        "finished-task",
		Ingest:    ingestDone(),
		Research:  researchDone(),
		Plan:      planApproved(),
		Implement: implementDone(),
	}
}

func TestEvaluateNextAction(t *testing.T) {
	cases := []struct {
		name      string
		task      artifact.Task
		branchTip string
		states    []pipeline.State
		next      pipeline.Action
	}{
		{
			name: "row 1 missing ingest",
			task: artifact.Task{ID: "finished-task"},
			states: []pipeline.State{
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseIngest,
				Summary: "run pear-ingest", Reason: "ingest.md does not exist",
			},
		},
		{
			name: "row 1 missing research",
			task: artifact.Task{ID: "finished-task", Ingest: ingestDone()},
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateNotStarted, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseResearch,
				Summary: "run pear-research", Reason: "research.md does not exist",
			},
		},
		{
			name: "row 2 input has a newer version",
			task: artifact.Task{
				ID:       "finished-task",
				Ingest:   &artifact.Ingest{Version: 2, Status: artifact.StatusComplete, Gate: artifact.GatePass},
				Research: researchDone(),
			},
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateOutOfDate, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseResearch,
				Summary: "run pear-research",
				Reason:  "research.md is based on ingest version 1, but ingest.md is at version 2",
			},
		},
		{
			name: "row 3 ingest draft",
			task: artifact.Task{
				ID:     "finished-task",
				Ingest: &artifact.Ingest{Version: 1, Status: artifact.StatusDraft},
			},
			states: []pipeline.State{
				pipeline.StateInProgress, pipeline.StateNotStarted, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseIngest,
				Summary: "run pear-ingest", Reason: "ingest.md is not complete",
			},
		},
		{
			name: "row 3 implement in progress",
			task: artifact.Task{
				ID:       "finished-task",
				Ingest:   ingestDone(),
				Research: researchDone(),
				Plan:     planApproved(),
				Implement: &artifact.Implement{
					Version: 1, BasedOnPlan: 1, Status: artifact.StatusInProgress, Gate: artifact.GateNotRun,
					Branch: "feat/finished-task", StepsTotal: 4, StepsDone: 1,
				},
			},
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateInProgress, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseImplement,
				Summary: "run pear-implement", Reason: "implement.md is not complete",
			},
		},
		{
			name: "row 4 ingest blocked",
			task: artifact.Task{
				ID: "finished-task",
				Ingest: &artifact.Ingest{
					Version: 1, Status: artifact.StatusComplete, Gate: artifact.GateBlock, BlockingQuestions: 2,
				},
			},
			states: []pipeline.State{
				pipeline.StateBlocked, pipeline.StateNotStarted, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseIngest,
				Gate:    pipeline.GateQuestions,
				Summary: "answer the questions in ingest.md, then run pear-ingest",
				Reason:  "2 blocking questions",
			},
		},
		{
			name: "row 4 research blocked",
			task: artifact.Task{
				ID:     "finished-task",
				Ingest: ingestDone(),
				Research: &artifact.Research{
					Version: 1, BasedOnIngest: 1, Status: artifact.StatusComplete, Gate: artifact.GateBlock,
					BlockingQuestions: 2, ContradictedAssumptions: 1,
				},
			},
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateBlocked, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseResearch,
				Gate:    pipeline.GateQuestions,
				Summary: "answer the questions in research.md, then run pear-research",
				Reason:  "2 blocking questions, 1 contradicted assumptions",
			},
		},
		{
			name: "row 5 plan needs review",
			task: artifact.Task{
				ID:       "finished-task",
				Ingest:   ingestDone(),
				Research: researchDone(),
				Plan: &artifact.Plan{
					Version: 2, BasedOnIngest: 1, BasedOnResearch: 1, Status: artifact.StatusComplete,
					Review: artifact.ReviewPending, DecisionsForReview: 1,
				},
			},
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateNeedsReview,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePlan,
				Gate:    pipeline.GatePlanReview,
				Summary: "review plan.md, then approve it or give feedback with pear-plan",
				Reason:  "plan.md version 2 waits for approval, with 1 decisions for review",
			},
		},
		{
			name: "row 6 implement failed",
			task: artifact.Task{
				ID:       "finished-task",
				Ingest:   ingestDone(),
				Research: researchDone(),
				Plan:     planApproved(),
				Implement: &artifact.Implement{
					Version: 1, BasedOnPlan: 1, Status: artifact.StatusFailed, Gate: artifact.GateNotRun,
					Branch: "feat/finished-task", StepsTotal: 4, StepsDone: 1,
				},
			},
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateFailed, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseImplement,
				Gate:    pipeline.GateFailed,
				Summary: "read implement.md and decide how to continue",
				Reason:  "implement has status failed and gate not_run, with 1 of 4 steps done",
			},
		},
		{
			name: "row 6 implement complete with gate fail",
			task: artifact.Task{
				ID:       "finished-task",
				Ingest:   ingestDone(),
				Research: researchDone(),
				Plan:     planApproved(),
				Implement: &artifact.Implement{
					Version: 1, BasedOnPlan: 1, Status: artifact.StatusComplete, Gate: artifact.GateFail,
					Branch: "feat/finished-task", StepsTotal: 4, StepsDone: 4,
				},
			},
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateFailed, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseImplement,
				Gate:    pipeline.GateFailed,
				Summary: "read implement.md and decide how to continue",
				Reason:  "implement has status complete and gate fail, with 4 of 4 steps done",
			},
		},
		{
			name: "row 7 first NO_GO returns to implement",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = &artifact.Verify{
					Version: 1, BasedOnPlan: 1, BasedOnImplement: 1, Status: artifact.StatusComplete,
					Verdict: artifact.VerdictNoGo, ReturnsTo: artifact.PhaseImplement,
					Blockers: 2, NoGoCount: 1,
				}
				return task
			}(),
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateFailed, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseImplement,
				Retry:   true,
				Summary: "run pear-implement with the blockers in verify.md as feedback",
				Reason:  "verify gave NO_GO with 2 blockers",
			},
		},
		{
			name: "row 7b repeated NO_GO asks the user",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = &artifact.Verify{
					Version: 1, BasedOnPlan: 1, BasedOnImplement: 1, Status: artifact.StatusComplete,
					Verdict: artifact.VerdictNoGo, ReturnsTo: artifact.PhaseImplement,
					Blockers: 3, NoGoCount: 2,
				}
				return task
			}(),
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateFailed, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseVerify,
				Gate:    pipeline.GateRepeatedNoGo,
				Summary: repeatedNoGo,
				Reason:  "verify gave NO_GO 2 times in a row for plan version 1, now with 3 blockers",
			},
		},
		{
			name: "row 8 NO_GO returns to plan",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = &artifact.Verify{
					Version: 1, BasedOnPlan: 1, BasedOnImplement: 1, Status: artifact.StatusComplete,
					Verdict: artifact.VerdictNoGo, ReturnsTo: artifact.PhasePlan,
					Blockers: 2, NoGoCount: 1,
				}
				return task
			}(),
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateFailed, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePlan,
				Gate:    pipeline.GateNoGo,
				Summary: "read the blockers in verify.md, then run pear-plan with your feedback",
				Reason:  "verify gave NO_GO with 2 blockers that return to plan",
			},
		},
		{
			name: "row 8 NO_GO returns to ingest",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = &artifact.Verify{
					Version: 1, BasedOnPlan: 1, BasedOnImplement: 1, Status: artifact.StatusComplete,
					Verdict: artifact.VerdictNoGo, ReturnsTo: artifact.PhaseIngest,
					Blockers: 1, NoGoCount: 1,
				}
				return task
			}(),
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateFailed, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseIngest,
				Gate:    pipeline.GateNoGo,
				Summary: "read the blockers in verify.md, then run pear-ingest with your feedback",
				Reason:  "verify gave NO_GO with 1 blockers that return to ingest",
			},
		},
		{
			name: "row 9 verify GO and branch missing",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				return task
			}(),
			branchTip: "",
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateOutOfDate, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseVerify,
				Gate:    pipeline.GateBranchMissing,
				Summary: "restore the branch feat/finished-task, or correct implement.md",
				Reason:  "the branch feat/finished-task in implement.md does not exist",
			},
		},
		{
			name: "row 10 verify GO and branch has new commits",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				return task
			}(),
			branchTip: branchTipOther,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateOutOfDate, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhaseVerify,
				Gate:    pipeline.GateFinalReview,
				Summary: "review the new commits, then run pear-verify",
				Reason:  "the branch feat/finished-task is at 1234567, but verify checked f7a8b9c",
			},
		},
		{
			name: "row 12 pr missing after verify GO",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GateFinalReview,
				Summary: "review the change, then run pear-pr",
				Reason:  "verify gave GO, and there is no pull request",
			},
		},
		{
			name: "row 11 verify skipped",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = &artifact.Verify{
					Version: 1, BasedOnPlan: 1, BasedOnImplement: 1, Status: artifact.StatusComplete,
					Verdict: artifact.VerdictSkipped,
				}
				return task
			}(),
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateSkipped, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR, Gate: pipeline.GateFinalReview,
				Summary: "review the change, then run pear-pr",
				Reason:  "verify gave SKIPPED, and there is no pull request",
			},
		},
		{
			name: "row 13 pr is based on an older verify version",
			task: func() artifact.Task {
				task := taskUntilVerify()
				verify := verifyGo()
				verify.Version = 2
				task.Verify = verify
				task.PR = prDone()
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateOutOfDate,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GateFinalReview,
				Summary: "review the change, then update the pull request",
				Reason:  "pr.md is based on verify version 1, but verify.md is at version 2",
			},
		},
		{
			name: "row 14 pr failed",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = &artifact.PR{Version: 1, BasedOnVerify: 1, Status: artifact.StatusFailed}
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateFailed,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GatePRFailed,
				Summary: "read pr.md, correct the problem, then run pear-pr",
				Reason:  "pr.md has status failed",
			},
		},
		{
			name: "row 16 PR complete with head commit is done",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = &artifact.PR{
					Version: 1, BasedOnVerify: 1, Status: artifact.StatusComplete,
					URL: prURL, HeadCommit: branchTipMatch, Head: "feat/finished-task",
				}
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionDone, Phase: artifact.PhasePR,
				Summary: "nothing, the task is done",
				Reason:  "the pull request is open: " + prURL,
			},
		},
		{
			name: "row 17 PR head commit differs from branch tip",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = &artifact.PR{
					Version: 1, BasedOnVerify: 1, Status: artifact.StatusPrepared,
					Review: artifact.ReviewApproved, Approval: "sha256:test", Digest: "sha256:test",
					HeadCommit: branchTipOther, Head: "feat/finished-task",
				}
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateOutOfDate,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GateFinalReview,
				Summary: "review the change, then prepare the pull request again",
				Reason:  "the branch feat/finished-task is at f7a8b9c, but pr.md is for 1234567",
			},
		},
		{
			name: "row 17 PR head commit with missing branch",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = &artifact.Verify{
					Version: 1, BasedOnPlan: 1, BasedOnImplement: 1, Status: artifact.StatusComplete,
					Verdict: artifact.VerdictSkipped,
				}
				task.PR = &artifact.PR{
					Version: 1, BasedOnVerify: 1, Status: artifact.StatusPrepared,
					HeadCommit: branchTipMatch, Head: "feat/finished-task",
				}
				return task
			}(),
			branchTip: "",
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateSkipped, pipeline.StateOutOfDate,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GateFinalReview,
				Summary: "review the change, then prepare the pull request again",
				Reason:  "the branch feat/finished-task does not exist",
			},
		},
		{
			name: "row 18 prepared PR waits for approval",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = &artifact.PR{
					Version: 1, BasedOnVerify: 1, Status: artifact.StatusPrepared,
					Review: artifact.ReviewPending, HeadCommit: branchTipMatch,
					Head: "feat/finished-task",
				}
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateNeedsReview,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GatePRReview,
				Summary: "review the pull request, then approve it or give feedback with pear-pr",
				Reason:  "pr.md version 1 is prepared and waits for your approval",
			},
		},
		{
			name: "row 19 failed open asks to try again",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = &artifact.PR{
					Version: 1, BasedOnVerify: 1, Status: artifact.StatusFailed,
					Review: artifact.ReviewApproved, Approval: "sha256:test", Digest: "sha256:test",
					HeadCommit: branchTipMatch, Head: "feat/finished-task",
					Failure: "the push failed",
				}
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateFailed,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GateOpenFailed,
				Summary: "read the failure, then try again or give feedback",
				Reason:  "the pull request is not open: the push failed",
			},
		},
		{
			name: "row 20 approved prepared PR opens",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = &artifact.PR{
					Version: 1, BasedOnVerify: 1, Status: artifact.StatusPrepared,
					Review: artifact.ReviewApproved, Approval: "sha256:test", Digest: "sha256:test",
					HeadCommit: branchTipMatch, Head: "feat/finished-task",
				}
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateApproved,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionOpen, Phase: artifact.PhasePR,
				Summary: "run pear-pr to push the branch and open the pull request",
				Reason:  "you approved pr.md version 1, but the pull request is not open",
			},
		},
		{
			name: "row 21 skipped verify with a moved branch",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = &artifact.Verify{
					Version: 1, BasedOnPlan: 1, BasedOnImplement: 1, Status: artifact.StatusComplete,
					Verdict: artifact.VerdictSkipped,
				}
				task.PR = &artifact.PR{
					Version: 1, BasedOnVerify: 1, Status: artifact.StatusPrepared,
					Review: artifact.ReviewApproved, Approval: "sha256:test", Digest: "sha256:test",
					HeadCommit: branchTipMatch, Head: "feat/finished-task",
				}
				return task
			}(),
			branchTip: branchTipOther,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateSkipped, pipeline.StateOutOfDate,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GateFinalReview,
				Summary: "review the change, then prepare the pull request again",
				Reason:  "the branch feat/finished-task is at 1234567, but pr.md is for f7a8b9c",
			},
		},
		{
			name: "row 22 prepared PR for a moved branch keeps verify done",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = &artifact.PR{
					Version: 1, BasedOnVerify: 1, Status: artifact.StatusPrepared,
					Review: artifact.ReviewPending, HeadCommit: branchTipOther,
					Head: "feat/finished-task",
				}
				return task
			}(),
			branchTip: branchTipOther,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateNeedsReview,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionAsk, Phase: artifact.PhasePR,
				Gate:    pipeline.GatePRReview,
				Summary: "review the pull request, then approve it or give feedback with pear-pr",
				Reason:  "pr.md version 1 is prepared and waits for your approval",
			},
		},
		{
			name: "row 15 done",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = prDone()
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionDone, Phase: artifact.PhasePR,
				Summary: "nothing, the task is done",
				Reason:  "the pull request is open: " + prURL,
			},
		},
		{
			name: "row 15 done even with new commits when pr is current",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = prDone()
				return task
			}(),
			branchTip: branchTipOther,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
				pipeline.StateDone, pipeline.StateDone, pipeline.StateDone,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionDone, Phase: artifact.PhasePR,
				Summary: "nothing, the task is done",
				Reason:  "the pull request is open: " + prURL,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := pipeline.Evaluate(tc.task, tc.branchTip)

			require.Len(t, status.Phases, 6)
			phases := []artifact.Phase{
				artifact.PhaseIngest, artifact.PhaseResearch, artifact.PhasePlan,
				artifact.PhaseImplement, artifact.PhaseVerify, artifact.PhasePR,
			}
			for i, phase := range phases {
				assert.Equal(t, phase, status.Phases[i].Phase)
				assert.Equal(t, tc.states[i], status.Phases[i].State, "state of %s", phase)
			}
			assert.Equal(t, tc.next, status.Next)
		})
	}
}

func TestEvaluateMarksLaterPhasesOutOfDate(t *testing.T) {
	cases := []struct {
		name      string
		task      artifact.Task
		branchTip string
		states    []pipeline.State
		next      pipeline.Action
	}{
		{
			name: "new ingest version",
			task: artifact.Task{
				ID:       "finished-task",
				Ingest:   &artifact.Ingest{Version: 2, Status: artifact.StatusComplete, Gate: artifact.GatePass},
				Research: researchDone(),
				Plan: &artifact.Plan{
					Version: 1, BasedOnIngest: 2, BasedOnResearch: 1, Status: artifact.StatusComplete,
					Review: artifact.ReviewApproved,
				},
				Implement: implementDone(),
				Verify:    verifyGo(),
				PR:        prDone(),
			},
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateOutOfDate, pipeline.StateOutOfDate,
				pipeline.StateOutOfDate, pipeline.StateOutOfDate, pipeline.StateOutOfDate,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseResearch,
				Summary: "run pear-research",
				Reason:  "research.md is based on ingest version 1, but ingest.md is at version 2",
			},
		},
		{
			name: "missing research.md",
			task: artifact.Task{
				ID:        "finished-task",
				Ingest:    ingestDone(),
				Plan:      planApproved(),
				Implement: implementDone(),
				Verify:    verifyGo(),
				PR:        prDone(),
			},
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateDone, pipeline.StateNotStarted, pipeline.StateOutOfDate,
				pipeline.StateOutOfDate, pipeline.StateOutOfDate, pipeline.StateOutOfDate,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseResearch,
				Summary: "run pear-research", Reason: "research.md does not exist",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := pipeline.Evaluate(tc.task, tc.branchTip)

			require.Len(t, status.Phases, 6)
			for i, state := range tc.states {
				assert.Equal(t, state, status.Phases[i].State, "phase index %d", i)
			}
			assert.Equal(t, tc.next, status.Next)
		})
	}
}

func TestEvaluateGivesReasonOfEachPhase(t *testing.T) {
	task := artifact.Task{
		ID:       "finished-task",
		Ingest:   &artifact.Ingest{Version: 2, Status: artifact.StatusComplete, Gate: artifact.GatePass},
		Research: researchDone(),
		Plan: &artifact.Plan{
			Version: 1, BasedOnIngest: 2, BasedOnResearch: 1, Status: artifact.StatusComplete,
			Review: artifact.ReviewApproved,
		},
		Implement: implementDone(),
		Verify:    verifyGo(),
		PR:        prDone(),
	}

	status := pipeline.Evaluate(task, branchTipMatch)

	require.Len(t, status.Phases, 6)
	want := []struct {
		phase  artifact.Phase
		reason string
	}{
		{artifact.PhaseIngest, ""},
		{artifact.PhaseResearch, "research.md is based on ingest version 1, but ingest.md is at version 2"},
		{artifact.PhasePlan, "research.md is out of date"},
		{artifact.PhaseImplement, "plan.md is out of date"},
		{artifact.PhaseVerify, "plan.md is out of date"},
		{artifact.PhasePR, "verify.md is out of date"},
	}
	for i, tc := range want {
		assert.Equal(t, tc.phase, status.Phases[i].Phase)
		assert.Equal(t, tc.reason, status.Phases[i].Reason, "reason of %s", tc.phase)
	}
}

func TestEvaluateRunsIngestWhenSpecChanged(t *testing.T) {
	cases := []struct {
		name      string
		task      artifact.Task
		branchTip string
		states    []pipeline.State
		next      pipeline.Action
	}{
		{
			name: "finished task with a changed spec",
			task: func() artifact.Task {
				task := taskUntilVerify()
				task.Verify = verifyGo()
				task.PR = prDone()
				task.SpecChanged = true
				return task
			}(),
			branchTip: branchTipMatch,
			states: []pipeline.State{
				pipeline.StateOutOfDate, pipeline.StateOutOfDate, pipeline.StateOutOfDate,
				pipeline.StateOutOfDate, pipeline.StateOutOfDate, pipeline.StateOutOfDate,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseIngest,
				Summary: "run pear-ingest",
				Reason:  "the task spec differs from spec.md",
			},
		},
		{
			name: "blocked ingest with a changed spec",
			task: artifact.Task{
				ID: "finished-task",
				Ingest: &artifact.Ingest{
					Version: 1, Status: artifact.StatusComplete, Gate: artifact.GateBlock, BlockingQuestions: 2,
				},
				SpecChanged: true,
			},
			states: []pipeline.State{
				pipeline.StateOutOfDate, pipeline.StateNotStarted, pipeline.StateNotStarted,
				pipeline.StateNotStarted, pipeline.StateNotStarted, pipeline.StateNotStarted,
			},
			next: pipeline.Action{
				Kind: pipeline.ActionRun, Phase: artifact.PhaseIngest,
				Summary: "run pear-ingest",
				Reason:  "the task spec differs from spec.md",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := pipeline.Evaluate(tc.task, tc.branchTip)

			require.Len(t, status.Phases, 6)
			for i, state := range tc.states {
				assert.Equal(t, state, status.Phases[i].State, "phase index %d", i)
			}
			assert.Equal(t, tc.next, status.Next)
		})
	}
}
