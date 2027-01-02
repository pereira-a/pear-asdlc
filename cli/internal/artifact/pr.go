package artifact

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// ErrPRChanged is the error for an approval digest that differs from pr.md.
var ErrPRChanged = errors.New("pr.md changed")

// prDigestInput is the content that the approval digest covers.
type prDigestInput struct {
	Title       string
	Description string
	Base        string
	Head        string
	HeadCommit  string
	State       string
	Labels      []string
	Reviewers   []string
}

// prDigest returns the digest of a pull request.
func prDigest(p *PR) string {
	labels := p.Labels
	if labels == nil {
		labels = []string{}
	}
	reviewers := p.Reviewers
	if reviewers == nil {
		reviewers = []string{}
	}
	data, err := json.Marshal(prDigestInput{
		Title: p.Title, Description: p.Description, Base: p.Base,
		Head: p.Head, HeadCommit: p.HeadCommit, State: p.State,
		Labels: labels, Reviewers: reviewers,
	})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf("sha256:%x", sum)
}

// Approved reports whether the user approved the current pull request.
func (p PR) Approved() bool {
	return p.Review == ReviewApproved && p.Digest != "" && p.Approval == p.Digest
}

// PRDescription returns the text below the heading "## Description".
func (d *Document) PRDescription() (string, bool) {
	if !d.exists {
		return "", false
	}
	return prDescriptionSection(d.data)
}

// SubmittedDescription returns the description of an older pr.md: the text from
// "Description (as submitted)" up to the changelog at the end of the file.
func (d *Document) SubmittedDescription() (string, bool) {
	sections := documentSections(d.data)
	start := slices.IndexFunc(sections, func(s markdown.Section) bool {
		return s.Heading == "Description (as submitted)"
	})
	if start < 0 {
		return "", false
	}
	parts := []string{sections[start].Text}
	for i, s := range sections[start+1:] {
		if s.Heading == "Changelog" && start+1+i == len(sections)-1 {
			break
		}
		parts = append(parts, s.Source)
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n")), true
}

// prTitle returns the title from the section Title.
func prTitle(data []byte) (string, error) {
	text, ok := findSection(data, "Title")
	if !ok {
		return "", errors.New("missing")
	}
	title, ok := markdown.CodeSpan(text)
	if !ok {
		return "", errors.New("want one line in a code span")
	}
	return title, nil
}

// prDescriptionSection returns the text below "## Description" to the end of
// the file. It runs over the headings inside the description on purpose.
func prDescriptionSection(data []byte) (string, bool) {
	return markdown.TrailingSection(bodyText(data), 2, "Description")
}

// ApprovePR records the user approval of pr.md when its digest is digest.
func ApprovePR(dir, digest string) error {
	path := filepath.Join(dir, "pr.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	f, err := newFields("pr.md", filepath.Base(filepath.Clean(dir)), "pr", data)
	if err != nil {
		return err
	}
	pr, errs := parsePR(f)
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if pr.Digest != digest {
		return ErrPRChanged
	}
	return updateFields(path, []Field{
		{Name: fieldStatus, Value: string(StatusPrepared)},
		{Name: fieldReview, Value: string(ReviewApproved)},
		{Name: fieldApproval, Value: digest},
		{Name: fieldFailure, Value: ""},
	}, true)
}

// RejectPR removes from pr.md what only pear can write. It reports whether it
// wrote the file. approved is the digest of an open run, or empty.
func RejectPR(dir string, before []byte, approved string) (bool, error) {
	path := filepath.Join(dir, "pr.md")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if len(before) > 0 && string(data) == string(before) {
		return false, nil
	}
	fm, err := NewFrontmatter(data)
	if err != nil {
		return false, fmt.Errorf("pr.md: %w", err)
	}
	approval := fm.Value(fieldApproval)
	if approved != "" && approval == approved {
		if digest, ok := prDigestFromFrontmatter(fm, dir); ok && digest == approved {
			return false, nil
		}
	}
	if fm.Value(fieldStatus) == string(StatusComplete) {
		return rejectCompletePR(dir, fm.Value(fieldPRURL), before)
	}
	if fm.Value(fieldReview) == string(ReviewApproved) || approval != "" {
		if err := updateFields(path, []Field{
			{Name: fieldReview, Value: string(ReviewPending)},
			{Name: fieldApproval, Value: ""},
		}, true); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// prDigestFromFrontmatter returns the digest of pr.md parsed from fm.
func prDigestFromFrontmatter(fm *Frontmatter, dir string) (string, bool) {
	f := &fields{
		file:   "pr.md",
		taskID: filepath.Base(filepath.Clean(dir)),
		phase:  "pr",
		fm:     fm,
	}
	pr, errs := parsePR(f)
	if len(errs) > 0 {
		return "", false
	}
	return pr.Digest, true
}

// rejectCompletePR turns an agent-written complete pr.md into a failed one,
// unless the file before the run was complete for the same pull request.
func rejectCompletePR(dir, url string, before []byte) (bool, error) {
	beforeStatus, beforeURL := "", ""
	if fm, err := NewFrontmatter(before); err == nil {
		beforeStatus = fm.Value(fieldStatus)
		beforeURL = fm.Value(fieldPRURL)
	}
	if beforeStatus == string(StatusComplete) && beforeURL == url {
		return false, nil
	}
	failure := fmt.Sprintf("the agent recorded the pull request %s with content that you did not approve", url)
	if err := updateFields(filepath.Join(dir, "pr.md"), []Field{
		{Name: fieldStatus, Value: string(StatusFailed)},
		{Name: fieldReview, Value: string(ReviewPending)},
		{Name: fieldApproval, Value: ""},
		{Name: fieldPRURL, Value: ""},
		{Name: fieldPRNumber, Value: ""},
		{Name: fieldFailure, Value: failure},
	}, true); err != nil {
		return false, err
	}
	return true, nil
}
