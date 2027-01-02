package run

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
)

// promptInput holds what the lines of a prompt depend on.
type promptInput struct {
	TaskID         string
	Phase          artifact.Phase
	SpecPath       string // absolute path of the task spec, for ingest
	Headless       bool
	Feedback       string   // text of the user
	Continue       bool     // the prompt goes to a session that exists
	Changed        []string // task files that changed after the session last ran
	Branch         string
	BranchTip      string // full hash of the branch tip
	Retry          bool   // the run of implement after a NO_GO, or a feedback session after a NO_GO
	UserCommits    bool   // the branch can contain commits that implement.md does not name
	VerifyAgain    bool   // the choice verify again
	SkipVerify     bool   // the choice skip verification
	PR             bool   // the choice pull request
	Unverified     bool   // GO verdict with commits without verification
	Open           bool   // the run after the pull request approval
	Commit         string // full hash of the approved commit, for an open run
	FirstImplement bool   // the first run of implement, before implement.md exists
	StartBranch    string // the branch that the task started from
}

// phasePrompt returns the input of a headless run of one phase.
func phasePrompt(taskID string, phase artifact.Phase, specPath string, retry bool) promptInput {
	in := promptInput{TaskID: taskID, Phase: phase, Headless: true, Retry: retry}
	if phase == artifact.PhaseIngest {
		in.SpecPath = specPath
	}
	return in
}

// skipVerifyPrompt returns the input of the skip-verification choice.
func skipVerifyPrompt(taskID string) promptInput {
	return promptInput{TaskID: taskID, Phase: artifact.PhaseVerify, Headless: true, SkipVerify: true}
}

// verifyAgainPrompt returns the input of the verify-again choice.
func verifyAgainPrompt(taskID string) promptInput {
	return promptInput{TaskID: taskID, Phase: artifact.PhaseVerify, Headless: true, VerifyAgain: true}
}

// preparePRPrompt returns the input of a pear-pr run that prepares pr.md.
func preparePRPrompt(taskID string) promptInput {
	return promptInput{TaskID: taskID, Phase: artifact.PhasePR, Headless: true, PR: true}
}

// openPRPrompt returns the input of a pear-pr run that opens the pull request.
func openPRPrompt(taskID, commit string) promptInput {
	return promptInput{
		TaskID: taskID, Phase: artifact.PhasePR, Headless: true,
		PR: true, Open: true, Commit: commit,
	}
}

// feedbackPrompt returns the input of a feedback session.
func feedbackPrompt(taskID string, phase artifact.Phase, specPath, text string, continues bool) promptInput {
	in := promptInput{
		TaskID: taskID, Phase: phase, Headless: true,
		Feedback: text, Continue: continues,
	}
	if phase == artifact.PhaseIngest {
		in.SpecPath = specPath
	}
	if phase == artifact.PhasePR {
		in.PR = true
	}
	return in
}

// prompt returns the prompt of a pi session.
func prompt(in promptInput) string {
	lines := slices.Concat(
		[]string{promptHead(in)},
		promptSpec(in),
		promptSession(in),
		promptFeedbackText(in),
		promptRequest(in),
	)
	return strings.Join(lines, "\n") + "\n"
}

// promptHead returns the first line of the prompt.
func promptHead(in promptInput) string {
	if in.Continue {
		return fmt.Sprintf("The user gives feedback on your work in this session. Phase: pear-%s. Task ID: %s", in.Phase, in.TaskID)
	}
	return fmt.Sprintf("/skill:pear-%s Task ID: %s", in.Phase, in.TaskID)
}

// promptSpec returns the task spec line of an ingest prompt.
func promptSpec(in promptInput) []string {
	if in.Phase == artifact.PhaseIngest && in.SpecPath != "" {
		return []string{"Task spec: " + in.SpecPath}
	}
	return nil
}

// promptSession returns the lines about the session and the phase.
func promptSession(in promptInput) []string {
	var lines []string
	if in.Headless {
		lines = append(lines, "No user is in this session. Do not wait for an answer. Write each question in the artifact.")
	}
	if in.FirstImplement {
		if in.StartBranch != "" {
			lines = append(lines, fmt.Sprintf("The task started from the branch %s. Write it as base_branch in implement.md.", in.StartBranch))
		}
		lines = append(lines, "Create the branch of the task from the commit that is checked out.")
	}
	if in.Phase == artifact.PhasePR && !in.Open {
		lines = append(lines, "The user approves the pull request in pear, not in this session. Write it in pr.md with status prepared. Do not push and do not open a pull request.")
	}
	if in.Open {
		lines = append(lines,
			"The user approved pr.md in pear. Push the branch and open the pull request with exactly the content of pr.md.",
			fmt.Sprintf("The approved commit is %s. If the branch is at a different commit, push nothing and record the failure.", in.Commit),
			"An earlier run can have opened the pull request. Look for it before you push.",
			"In pr.md, change only status, pr_url, pr_number and failure.",
		)
	}
	if in.Phase == artifact.PhasePlan {
		lines = append(lines, "The user approves the plan in pear, not in this session.")
	}
	if in.Retry {
		lines = append(lines, fmt.Sprintf("The blockers in the Findings section of .agents/work/%s/verify.md are feedback.", in.TaskID))
	}
	if (in.Phase == artifact.PhasePlan || in.Phase == artifact.PhaseImplement) && in.UserCommits {
		lines = append(lines, `The branch can contain commits that implement.md does not name. Keep them, and mark their files as "by feedback".`)
	}
	return lines
}

// promptFeedbackText returns the feedback lines of the prompt.
func promptFeedbackText(in promptInput) []string {
	if in.Feedback == "" {
		return nil
	}
	var lines []string
	if in.Continue && len(in.Changed) > 0 {
		lines = append(lines, fmt.Sprintf("These files in .agents/work/%s/ changed after this session last ran: %s. Read them again before you use them.", in.TaskID, strings.Join(in.Changed, ", ")))
	}
	if in.Continue && in.BranchTip != "" {
		lines = append(lines, fmt.Sprintf("The branch %s is at %s. It can have changed after this session last ran.", in.Branch, git.ShortHash(in.BranchTip)))
	}
	lines = append(lines,
		fmt.Sprintf("Apply the feedback as a re-run of pear-%s. If it only asks a question, answer in your final message and change no file.", in.Phase),
	)
	if in.Phase == artifact.PhaseVerify {
		lines = append(lines, "This feedback is about the findings in verify.md. Record each decision of the user in verify.md. Do not check new code. Keep based_on_plan_version, based_on_implement_version and verified_commit.")
	}
	return append(lines,
		"The feedback of the user is the text between the two feedback tags.",
		"<feedback>",
		in.Feedback,
		"</feedback>",
	)
}

// promptRequest returns the lines about the user's request.
func promptRequest(in promptInput) []string {
	var lines []string
	if in.VerifyAgain {
		lines = append(lines, "The user reviewed the branch. The commits that are not in the field commits of implement.md are from the user.")
	}
	if in.SkipVerify {
		lines = append(lines, "The user asks to skip verification. Reason: not given.")
	}
	if in.PR {
		lines = append(lines, "The user reviewed the change and wants the pull request.")
	}
	if in.PR && in.Unverified {
		lines = append(lines, "The user wants no new verification.")
	}
	return lines
}
