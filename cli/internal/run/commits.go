package run

import (
	"context"
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
)

// TaskCommits returns the task commits of the branch, oldest first.
// It returns nil when the branch or implement.md does not exist.
func TaskCommits(ctx context.Context, root string, task artifact.Task) ([]gateview.Commit, error) {
	impl := task.Implement
	if impl == nil {
		return nil, nil
	}
	tip, err := git.BranchTip(ctx, root, impl.Branch)
	if err != nil {
		return nil, err
	}
	if tip == "" {
		return nil, nil
	}
	commits, err := git.Commits(ctx, root, impl.BaseCommit, impl.Branch)
	if err != nil {
		return nil, err
	}
	unverified, err := unverifiedCommits(ctx, root, task, commits)
	if err != nil {
		return nil, err
	}
	result := make([]gateview.Commit, 0, len(commits))
	for _, c := range commits {
		author := gateview.AuthorYou
		if impl.Commits == nil {
			author = gateview.AuthorUnknown
		} else if slices.ContainsFunc(impl.Commits, func(short string) bool { return strings.HasPrefix(c.Hash, short) }) {
			author = gateview.AuthorAgent
		}
		result = append(result, gateview.Commit{
			Hash:     c.Hash,
			Subject:  c.Subject,
			Author:   author,
			Verified: !slices.Contains(unverified, c),
		})
	}
	return result, nil
}

// unverifiedCommits returns the commits that verify did not check. These are all
// commits when verify is missing or its verdict is not GO.
func unverifiedCommits(ctx context.Context, root string, task artifact.Task, commits []git.Commit) ([]git.Commit, error) {
	if task.Verify == nil || task.Verify.Verdict != artifact.VerdictGo {
		return commits, nil
	}
	return git.Commits(ctx, root, task.Verify.VerifiedCommit, task.Implement.Branch)
}
