// Package git reads information from a local git repository.
package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// BranchTip returns the full commit hash of a local branch in the repo at dir.
// It returns "" when the branch does not exist.
func BranchTip(ctx context.Context, dir, branch string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && stderr.Len() == 0 {
			return "", nil
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("git rev-parse %s: %s", branch, msg)
		}
		return "", fmt.Errorf("git rev-parse %s: %w", branch, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}
