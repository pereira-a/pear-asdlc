package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ReflogCommit is one commit found in a reflog.
type ReflogCommit struct {
	Hash  string
	Agent bool
	At    time.Time
}

// ReflogAction is the reflog action git writes when pear started the agent.
// Git stores no author information in the commit itself for this, so pear
// marks the reflog entry with this action through the environment of the agent.
const ReflogAction = "pear-agent"

// Reflog returns the commits in the reflog of ref in dir between from and to,
// oldest first. It returns false when the ref has no reflog.
//
// Git writes a reflog entry for many actions, not only commits: a checkout,
// reset or branch creation also has an entry and a hash. An entry is a commit
// when the text after the action is the first line of the message of that
// commit, or starts with "Merge made by". Git joins each run of white space in
// the reflog subject to one space, so both texts are compared with white space
// joined. The action is from the agent when it is "pear-agent" or starts with
// "pear-agent ". The reflog has no direct flag for commits, so this rule reads
// %gs and %B together.
func Reflog(ctx context.Context, dir, ref string, from, to time.Time) ([]ReflogCommit, bool, error) {
	exists, err := reflogExists(ctx, dir, ref)
	if err != nil || !exists {
		return nil, false, err
	}
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "log", "-g",
		"--date=unix", "--no-show-signature",
		"--format=%H%x00%gd%x00%gs%x00%B%x00", ref, "--")
	stdout, err := cmd.Output()
	if err != nil {
		return nil, false, gitError(fmt.Sprintf("git log -g %s", ref), err)
	}
	commits, err := parseReflog(stdout, from, to)
	if err != nil {
		return nil, false, fmt.Errorf("git log -g %s: %w", ref, err)
	}
	slices.Reverse(commits)
	return commits, true, nil
}

// reflogExists reports whether ref has a reflog. git reflog exists ends with
// code 1 when there is none.
func reflogExists(ctx context.Context, dir, ref string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "reflog", "exists", ref)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, gitError("git reflog exists "+ref, err)
}

// parseReflog reads the NUL-separated records written by the format of Reflog.
func parseReflog(data []byte, from, to time.Time) ([]ReflogCommit, error) {
	start := from.Unix()
	end := to.Unix()
	if to.Nanosecond() != 0 {
		end++
	}
	var commits []ReflogCommit
	for len(data) > 0 {
		if data[0] == '\n' {
			data = data[1:]
			continue
		}
		fields := make([][]byte, 4)
		for i := range fields {
			at := bytes.IndexByte(data, 0)
			if at < 0 {
				return nil, fmt.Errorf("unexpected record %q", data)
			}
			fields[i] = data[:at]
			data = data[at+1:]
		}
		hash := string(fields[0])
		selector := string(fields[1])
		subject := string(fields[2])
		body := string(fields[3])
		entryTime, err := selectorTime(selector)
		if err != nil {
			return nil, err
		}
		if entryTime < start || entryTime > end {
			continue
		}
		action, ok := reflogCommitAction(subject, body)
		if !ok {
			continue
		}
		commits = append(commits, ReflogCommit{
			Hash:  hash,
			Agent: isAgentAction(action),
			At:    time.Unix(entryTime, 0).UTC(),
		})
	}
	return commits, nil
}

// selectorTime returns the unix time in a reflog selector such as HEAD@{1700000000}.
func selectorTime(selector string) (int64, error) {
	at := strings.LastIndex(selector, "@{")
	if at < 0 || !strings.HasSuffix(selector, "}") {
		return 0, fmt.Errorf("unexpected reflog selector %q", selector)
	}
	seconds := selector[at+2 : len(selector)-1]
	n, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("unexpected reflog selector %q: %w", selector, err)
	}
	return n, nil
}

// reflogCommitAction returns the action of a reflog entry and whether the
// entry is a commit.
func reflogCommitAction(subject, body string) (string, bool) {
	action, rest, ok := strings.Cut(subject, ": ")
	if !ok {
		return "", false
	}
	firstLine, _, _ := strings.Cut(body, "\n")
	rest = strings.Join(strings.Fields(rest), " ")
	firstLine = strings.Join(strings.Fields(firstLine), " ")
	if rest == firstLine || strings.HasPrefix(rest, "Merge made by") {
		return action, true
	}
	return "", false
}

// isAgentAction reports whether a reflog action names pear's agent mark.
func isAgentAction(action string) bool {
	return action == ReflogAction || strings.HasPrefix(action, ReflogAction+" ")
}
