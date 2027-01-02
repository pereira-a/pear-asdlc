package artifact

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The frontmatter delimiter and the field names that pear writes.
const (
	frontmatterDelimiter = "---"
	fieldStatus          = "status"
	fieldReview          = "review"
	fieldApproval        = "approval"
	fieldFailure         = "failure"
	fieldPRURL           = "pr_url"
	fieldPRNumber        = "pr_number"
)

// Frontmatter is the decoded frontmatter block of an artifact file.
type Frontmatter struct {
	Values map[string]yaml.Node // field values by name
	Order  []Field              // fields in file order
	Lines  map[string]int       // zero-based line index of each field in the file
	Body   []byte               // text after the closing "---" line

	raw   []string
	close int
}

// NewFrontmatter parses the block between the first line "---" and a later
// line "---". It returns an error when the block is missing or is not valid
// YAML, and when a key appears twice.
func NewFrontmatter(data []byte) (*Frontmatter, error) {
	lines := strings.Split(string(data), "\n")
	closeAt, ok := frontmatterEnd(lines)
	if !ok {
		return nil, errors.New(`no frontmatter between two "---" lines`)
	}
	block := strings.Join(lines[1:closeAt], "\n")
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(block), &root); err != nil {
		return nil, fmt.Errorf("read frontmatter: %w", err)
	}
	f := &Frontmatter{
		Values: map[string]yaml.Node{},
		Lines:  map[string]int{},
		Body:   []byte(strings.Join(lines[closeAt+1:], "\n")),
		raw:    lines,
		close:  closeAt,
	}
	if len(root.Content) == 0 {
		return f, nil
	}
	mapping := root.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("read frontmatter: yaml: unmarshal errors:\n  line 1: cannot unmarshal into map")
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key, value := mapping.Content[i], mapping.Content[i+1]
		if _, duplicate := f.Values[key.Value]; duplicate {
			return nil, fmt.Errorf("read frontmatter: mapping key %q already defined", key.Value)
		}
		f.Values[key.Value] = *value
		f.Order = append(f.Order, Field{Name: key.Value, Value: nodeValue(value)})
		// The block starts on the line after the opening delimiter, so the
		// one-based YAML line is also the zero-based index in the file lines.
		f.Lines[key.Value] = key.Line
	}
	return f, nil
}

// frontmatterEnd returns the index of the closing "---" line of the frontmatter.
func frontmatterEnd(lines []string) (int, bool) {
	isDelimiter := func(line string) bool {
		return strings.TrimSuffix(line, "\r") == frontmatterDelimiter
	}
	if !isDelimiter(lines[0]) {
		return 0, false
	}
	i := slices.IndexFunc(lines[1:], isDelimiter)
	return i + 1, i >= 0
}

// nodeValue returns the text of one frontmatter value node.
func nodeValue(node *yaml.Node) string {
	if node == nil {
		return ""
	}
	switch node.Kind {
	case yaml.ScalarNode:
		return node.Value
	case yaml.SequenceNode:
		values := make([]string, 0, len(node.Content))
		for _, item := range node.Content {
			values = append(values, item.Value)
		}
		return strings.Join(values, ", ")
	default:
		data, err := yaml.Marshal(node)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(data))
	}
}

// Value returns the scalar value of a field, or "" when it is missing.
func (f *Frontmatter) Value(name string) string {
	node, ok := f.Values[name]
	if !ok {
		return ""
	}
	return node.Value
}

// Without returns the file with the named top-level fields and their
// continuation lines removed. The body and the opening delimiter stay.
func (f *Frontmatter) Without(names ...string) []byte {
	kept := []string{f.raw[0]}
	for i := 1; i < f.close; i++ {
		key, _, ok := strings.Cut(f.raw[i], ":")
		if ok && slices.Contains(names, key) {
			for i+1 < f.close && continuationLine(f.raw[i+1]) {
				i++
			}
			continue
		}
		kept = append(kept, f.raw[i])
	}
	kept = append(kept, f.raw[f.close:]...)
	return []byte(strings.Join(kept, "\n"))
}

// continuationLine reports whether line continues the value of the line above it.
func continuationLine(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") ||
		strings.HasPrefix(line, "- ")
}

// fieldText returns the YAML text of an updated field value.
func fieldText(update Field) (string, error) {
	if update.Name == fieldFailure {
		data, err := json.Marshal(update.Value)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	return update.Value, nil
}

// Update returns the file with the given fields written on their own lines.
// Every other line stays the same. When insertMissing is true, a missing field
// is added just before the closing delimiter; when it is false, Update fails.
func (f *Frontmatter) Update(updates []Field, insertMissing bool) ([]byte, error) {
	lines := slices.Clone(f.raw)
	closeAt := f.close
	for _, update := range updates {
		line := update.Name + ":"
		if update.Value != "" || update.Name == fieldFailure {
			rendered, err := fieldText(update)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", update.Name, err)
			}
			line += " " + rendered
		}
		if at, ok := f.Lines[update.Name]; ok {
			lines[at] = line
			continue
		}
		if !insertMissing {
			return nil, fmt.Errorf("field %q: missing field", update.Name)
		}
		lines = slices.Insert(lines, closeAt, line)
		closeAt++
	}
	return []byte(strings.Join(lines, "\n")), nil
}
