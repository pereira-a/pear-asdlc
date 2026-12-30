// Package git reads information from a local git repository.
package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/proc"
)

// Commit is one commit of a branch.
type Commit struct {
	Hash    string
	Subject string
}

// ShortHash returns the first 7 characters of a hash.
func ShortHash(hash string) string {
	if len(hash) < 7 {
		return hash
	}
	return hash[:7]
}

// Commits returns the commits in from..branch, oldest first.
func Commits(ctx context.Context, dir, from, branch string) ([]Commit, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "log", "--reverse", "--format=%H%x09%s", from+"..refs/heads/"+branch, "--")
	stdout, err := cmd.Output()
	if err != nil {
		prefix := fmt.Sprintf("git log %s..%s", from, branch)
		stderr := exitStderr(err)
		if strings.TrimSpace(stderr) != "" {
			return nil, proc.CommandError(prefix, nil, stderr)
		}
		return nil, proc.CommandError(prefix, err, "")
	}
	var commits []Commit
	for line := range strings.SplitSeq(string(stdout), "\n") {
		if line == "" {
			continue
		}
		hash, subject, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("git log %s..%s: unexpected line %q", from, branch, line)
		}
		commits = append(commits, Commit{Hash: hash, Subject: subject})
	}
	return commits, nil
}

// BranchTip returns the full commit hash of a local branch in the repo at dir.
// It returns "" when the branch does not exist.
func BranchTip(ctx context.Context, dir, branch string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	stdout, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) == 0 {
			return "", nil
		}
		prefix := "git rev-parse " + branch
		stderr := exitStderr(err)
		if strings.TrimSpace(stderr) != "" {
			return "", proc.CommandError(prefix, nil, stderr)
		}
		return "", proc.CommandError(prefix, err, "")
	}
	return strings.TrimSpace(string(stdout)), nil
}

// exitStderr returns the stderr text of a failed command, or "".
func exitStderr(err error) string {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(exitErr.Stderr)
	}
	return ""
}
