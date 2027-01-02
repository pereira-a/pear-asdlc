package app

import (
	"context"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/run"
)

// readChanges returns the commits and the changes of one task.
func readChanges(ctx context.Context, root string, task artifact.Task) ([]gateview.Commit, Changes) {
	changes := Changes{}
	if task.PR != nil {
		changes.Base = task.PR.Base
	}
	impl := task.Implement
	if impl == nil {
		return nil, changes
	}
	if changes.Base == "" && impl.BaseBranch != "" {
		changes.Base = impl.BaseBranch
	}
	changes.Branch = impl.Branch
	tip, err := git.BranchTip(ctx, root, impl.Branch)
	if err != nil {
		changes.Problem = err.Error()
		return nil, changes
	}
	changes.Missing = tip == ""
	if changes.Missing {
		return nil, changes
	}
	var commits []gateview.Commit
	commits, err = run.TaskCommits(ctx, root, task)
	if err != nil {
		changes.Problem = err.Error()
		commits = nil
	}
	changes.Commits = len(commits)
	mergeBase := false
	if changes.Base != "" {
		baseTip, baseErr := git.BranchTip(ctx, root, changes.Base)
		if baseErr != nil {
			if changes.Problem == "" {
				changes.Problem = baseErr.Error()
			}
		} else if baseTip != "" {
			changes.PullRequest = true
			mergeBase = true
		}
	}
	from := impl.BaseCommit
	if mergeBase {
		from = changes.Base
	}
	size, sizeErr := git.ShortStat(ctx, root, from, impl.Branch, mergeBase)
	if sizeErr != nil {
		if changes.Problem == "" {
			changes.Problem = sizeErr.Error()
		}
	} else {
		changes.Size = size
	}
	return commits, changes
}
