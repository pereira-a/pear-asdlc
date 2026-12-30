package artifact

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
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
	if d == nil || !d.exists {
		return "", false
	}
	return prDescriptionSection(d.data)
}

// prTitle returns the title from the section Title.
func prTitle(data []byte) (string, error) {
	if !sectionExists(data, "Title") {
		return "", errors.New("missing")
	}
	text := Section(data, "Title")
	lines := strings.Split(text, "\n")
	if len(lines) != 1 || strings.TrimSpace(lines[0]) == "" {
		return "", errors.New("want one line in a code span")
	}
	line := strings.TrimSpace(lines[0])
	if len(line) < 3 || !strings.HasPrefix(line, "`") || !strings.HasSuffix(line, "`") {
		return "", errors.New("want one line in a code span")
	}
	return line[1 : len(line)-1], nil
}

// prDescriptionSection returns the text below "## Description" to the end of
// the file. It skips headings inside fenced code blocks.
func prDescriptionSection(data []byte) (string, bool) {
	lines := strings.Split(string(data), "\n")
	start := -1
	inFence := false
	var fenceCh byte
	fenceLen := 0
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if inFence {
			if sectionFenceEnd(line, fenceCh, fenceLen) {
				inFence = false
			}
			continue
		}
		if ch, n, ok := sectionFenceStart(line); ok {
			inFence = true
			fenceCh = ch
			fenceLen = n
			continue
		}
		if line == "## Description" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", false
	}
	return strings.TrimSpace(strings.Join(lines[start:], "\n")), true
}

// setFields writes the given frontmatter fields in pr.md, then checks them.
func setFields(dir string, updates []Field) error {
	path := filepath.Join(dir, "pr.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) == 0 || strings.TrimSuffix(lines[0], "\r") != "---" {
		return fmt.Errorf("pr.md: no frontmatter between two \"---\" lines")
	}
	closeIndex := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSuffix(lines[i], "\r") == "---" {
			closeIndex = i
			break
		}
	}
	if closeIndex < 0 {
		return fmt.Errorf("pr.md: no frontmatter between two \"---\" lines")
	}
	for _, update := range updates {
		line := update.Name + ":"
		if update.Value != "" || update.Name == "failure" {
			rendered, renderErr := fieldText(update)
			if renderErr != nil {
				return fmt.Errorf("pr.md: field %q: %w", update.Name, renderErr)
			}
			line += " " + rendered
		}
		found := -1
		for i := 1; i < closeIndex; i++ {
			if strings.HasPrefix(lines[i], update.Name+":") {
				found = i
				break
			}
		}
		if found >= 0 {
			lines[found] = line
			continue
		}
		lines = append(lines[:closeIndex], append([]string{line}, lines[closeIndex:]...)...)
		closeIndex++
	}
	updated := []byte(strings.Join(lines, "\n"))
	if err := checkFields(updated, updates); err != nil {
		return err
	}
	return writeFile(dir, path, updated)
}

// fieldText returns the YAML text of an updated field value.
func fieldText(update Field) (string, error) {
	if update.Name == "failure" {
		data, err := json.Marshal(update.Value)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	return update.Value, nil
}

// checkFields checks that the updated fields in data have the wanted values.
func checkFields(data []byte, updates []Field) error {
	block, err := frontmatter(data)
	if err != nil {
		return fmt.Errorf("pr.md: %w", err)
	}
	var values map[string]yaml.Node
	if err := yaml.Unmarshal(block, &values); err != nil {
		return fmt.Errorf("pr.md: read frontmatter: %w", err)
	}
	for _, update := range updates {
		got := ""
		if node, ok := values[update.Name]; ok {
			got = node.Value
		}
		if got != update.Value {
			return fmt.Errorf("pr.md: field %q: value %q after the write, want %q",
				update.Name, got, update.Value)
		}
	}
	return nil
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
	return setFields(dir, []Field{
		{Name: "status", Value: string(StatusPrepared)},
		{Name: "review", Value: string(ReviewApproved)},
		{Name: "approval", Value: digest},
		{Name: "failure", Value: ""},
	})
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
	block, err := frontmatter(data)
	if err != nil {
		return false, fmt.Errorf("pr.md: %w", err)
	}
	var values map[string]yaml.Node
	if err := yaml.Unmarshal(block, &values); err != nil {
		return false, fmt.Errorf("pr.md: read frontmatter: %w", err)
	}
	value := func(name string) string {
		node, ok := values[name]
		if !ok {
			return ""
		}
		return node.Value
	}
	status := value("status")
	review := value("review")
	approval := value("approval")
	url := value("pr_url")

	f, fieldsErr := newFields("pr.md", filepath.Base(filepath.Clean(dir)), "pr", data)
	digest := ""
	if fieldsErr == nil {
		if pr, errs := parsePR(f); len(errs) == 0 {
			digest = pr.Digest
		}
	}
	if approved != "" && digest == approved && approval == approved {
		return false, nil
	}
	if status == string(StatusComplete) {
		beforeStatus, beforeURL := "", ""
		if block, err := frontmatter(before); err == nil {
			if parsed, ok := frontmatterValues(block); ok {
				beforeStatus = parsed["status"]
				beforeURL = parsed["pr_url"]
			}
		}
		if beforeStatus == string(StatusComplete) && beforeURL == url {
			return false, nil
		}
		failure := fmt.Sprintf("the agent recorded the pull request %s with content that you did not approve", url)
		err := setFields(dir, []Field{
			{Name: "status", Value: string(StatusFailed)},
			{Name: "review", Value: string(ReviewPending)},
			{Name: "approval", Value: ""},
			{Name: "pr_url", Value: ""},
			{Name: "pr_number", Value: ""},
			{Name: "failure", Value: failure},
		})
		if err != nil {
			return false, err
		}
		return true, nil
	}
	if review == string(ReviewApproved) || approval != "" {
		err := setFields(dir, []Field{
			{Name: "review", Value: string(ReviewPending)},
			{Name: "approval", Value: ""},
		})
		if err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// frontmatterValues returns the scalar values of a frontmatter block.
func frontmatterValues(block []byte) (map[string]string, bool) {
	var values map[string]yaml.Node
	if err := yaml.Unmarshal(block, &values); err != nil {
		return nil, false
	}
	out := make(map[string]string, len(values))
	for name, node := range values {
		out[name] = node.Value
	}
	return out, true
}
