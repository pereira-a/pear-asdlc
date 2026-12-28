package run

import (
	"fmt"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

// promptInput holds what the lines of a prompt depend on.
type promptInput struct {
	TaskID      string
	Phase       artifact.Phase
	SpecPath    string // absolute path of the task spec, for ingest
	Headless    bool
	Feedback    bool
	Retry       bool // the run of implement after a NO_GO, or a feedback session after a NO_GO
	UserCommits bool // the branch can contain commits that implement.md does not name
	VerifyAgain bool // the choice verify again
	SkipVerify  bool // the choice skip verification
	PR          bool // the choice pull request
	Unverified  bool // GO verdict with commits without verification
}

// prompt returns the prompt of a pi session.
func prompt(in promptInput) string {
	lines := []string{fmt.Sprintf("/skill:pear-%s Task ID: %s", in.Phase, in.TaskID)}
	if in.Phase == artifact.PhaseIngest && in.SpecPath != "" {
		lines = append(lines, "Task spec: "+in.SpecPath)
	}
	if in.Headless {
		lines = append(lines, "No user is in this session. Do not wait for an answer. Write each question in the artifact.")
	}
	if in.Phase == artifact.PhasePlan {
		lines = append(lines, "The user approves the plan in pear, not in this session.")
	}
	if in.Feedback {
		lines = append(lines, "The user gives feedback in this session. Wait for it before you change a file.")
	}
	if in.Retry {
		lines = append(lines, fmt.Sprintf("The blockers in the Findings section of .agents/work/%s/verify.md are feedback.", in.TaskID))
	}
	if (in.Phase == artifact.PhasePlan || in.Phase == artifact.PhaseImplement) && in.UserCommits {
		lines = append(lines, `The branch can contain commits that implement.md does not name. Keep them, and mark their files as "by feedback".`)
	}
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
	return strings.Join(lines, "\n") + "\n"
}
