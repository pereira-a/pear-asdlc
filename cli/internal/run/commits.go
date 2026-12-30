package run

import (
	"context"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/gateview"
	"github.com/pereira-a/pear-asdlc/cli/internal/git"
)

// taskCommit is one commit of the task branch with its author and its verification.
type taskCommit struct {
	Hash     string
	Subject  string
	Author   gateview.Author
	Verified bool
}

// taskCommits returns the task commits of the branch, oldest first.
// It returns nil when the branch or implement.md does not exist.
func taskCommits(ctx context.Context, root string, task artifact.Task) ([]taskCommit, error) {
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
	verified, err := verifiedCommits(ctx, root, task, commits)
	if err != nil {
		return nil, err
	}
	result := make([]taskCommit, 0, len(commits))
	for _, c := range commits {
		author := gateview.AuthorYou
		if impl.Commits == nil {
			author = gateview.AuthorUnknown
		} else if hasCommit(impl.Commits, c.Hash) {
			author = gateview.AuthorAgent
		}
		result = append(result, taskCommit{
			Hash:     c.Hash,
			Subject:  c.Subject,
			Author:   author,
			Verified: verified[c.Hash],
		})
	}
	return result, nil
}

// verifiedCommits returns the full hashes of the commits that verify checked.
// It returns an empty set when verify is missing or its verdict is not GO.
func verifiedCommits(ctx context.Context, root string, task artifact.Task, commits []git.Commit) (map[string]bool, error) {
	verified := map[string]bool{}
	if task.Verify == nil || task.Verify.Verdict != artifact.VerdictGo {
		return verified, nil
	}
	after, err := git.Commits(ctx, root, task.Verify.VerifiedCommit, task.Implement.Branch)
	if err != nil {
		return nil, err
	}
	notVerified := map[string]bool{}
	for _, c := range after {
		notVerified[c.Hash] = true
	}
	for _, c := range commits {
		if !notVerified[c.Hash] {
			verified[c.Hash] = true
		}
	}
	return verified, nil
}

// hasCommit reports whether one of the hashes is a prefix of the full hash.
func hasCommit(hashes []string, full string) bool {
	for _, h := range hashes {
		if strings.HasPrefix(full, h) {
			return true
		}
	}
	return false
}
