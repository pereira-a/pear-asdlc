package artifact

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Field is one frontmatter field in file order.
type Field struct {
	Name  string
	Value string
}

// fields reads the fields of one artifact file and collects its problems.
type fields struct {
	file    string
	taskID  string
	phase   string
	data    []byte
	values  map[string]yaml.Node
	ordered []Field
	errs    []error
}

// newFields reads the frontmatter of one artifact file.
func newFields(file, taskID, phase string, data []byte) (*fields, error) {
	block, err := frontmatter(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var values map[string]yaml.Node
	if err := yaml.Unmarshal(block, &values); err != nil {
		return nil, fmt.Errorf("%s: read frontmatter: %w", file, err)
	}
	if values == nil {
		values = map[string]yaml.Node{}
	}
	var root yaml.Node
	if err := yaml.Unmarshal(block, &root); err != nil {
		return nil, fmt.Errorf("%s: read frontmatter: %w", file, err)
	}
	return &fields{
		file: file, taskID: taskID, phase: phase, data: data, values: values,
		ordered: orderedFields(&root),
	}, nil
}

// orderedFields returns the root mapping fields in file order.
func orderedFields(root *yaml.Node) []Field {
	if root == nil || len(root.Content) == 0 {
		return nil
	}
	mapping := root.Content[0]
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	fields := make([]Field, 0, len(mapping.Content)/2)
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key, value := mapping.Content[i], mapping.Content[i+1]
		fields = append(fields, Field{Name: key.Value, Value: nodeValue(value)})
	}
	return fields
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

// frontmatter returns the text between the first line "---" and a later line "---".
func frontmatter(data []byte) ([]byte, error) {
	lines := strings.Split(string(data), "\n")
	if strings.TrimSuffix(lines[0], "\r") != "---" {
		return nil, errors.New(`no frontmatter between two "---" lines`)
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSuffix(lines[i], "\r") == "---" {
			return []byte(strings.Join(lines[1:i], "\n")), nil
		}
	}
	return nil, errors.New(`no frontmatter between two "---" lines`)
}

// errf records one problem with the file and the field.
func (f *fields) errf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	f.errs = append(f.errs, fmt.Errorf("%s: %s", f.file, msg))
}

// value returns the text of a field and whether it has a value.
func (f *fields) value(name string) (string, bool) {
	n, ok := f.values[name]
	if !ok || n.Value == "" {
		return "", false
	}
	return n.Value, true
}

// text returns the value of a field. A missing or empty value records a problem when required.
func (f *fields) text(name string, required bool) (string, bool) {
	v, ok := f.value(name)
	if !ok {
		if required {
			f.errf("field %q: missing value", name)
		}
		return "", false
	}
	return v, true
}

// enumValue returns the value of a field when it is one of the allowed values.
func enumValue[T ~string](f *fields, name string, allowed []T) (T, bool) {
	v, ok := f.text(name, true)
	if !ok {
		var zero T
		return zero, false
	}
	if slices.Contains(allowed, T(v)) {
		return T(v), true
	}
	var zero T
	f.errf("field %q: unknown value %q, want %s", name, v, joinOptions(allowed))
	return zero, false
}

// integer returns the value of a numeric field that is at least min.
func (f *fields) integer(name string, min int, required bool) (int, bool) {
	v, ok := f.text(name, required)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min {
		f.errf("field %q: invalid value %q, want an integer of %d or more", name, v, min)
		return 0, false
	}
	return n, true
}

// list returns the values of a list field. A missing field or a value that
// is not a list records a problem.
func (f *fields) list(name string) []string {
	n, ok := f.values[name]
	if !ok {
		f.errf("field %q: missing value", name)
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		f.errf("field %q: invalid value %q, want a list", name, n.Value)
		return nil
	}
	values := []string{}
	for _, item := range n.Content {
		if item.Kind != yaml.ScalarNode {
			f.errf("field %q: invalid value, want a list of text values", name)
			continue
		}
		values = append(values, item.Value)
	}
	return values
}

// commits returns the hashes of a list field. A missing field gives nil.
func (f *fields) commits(name string) []string {
	n, ok := f.values[name]
	if !ok {
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		f.errf("field %q: invalid value %q, want a list of commits", name, n.Value)
		return nil
	}
	hashes := []string{}
	for _, item := range n.Content {
		if !isCommit(item.Value) {
			f.errf("field %q: invalid value %q, want 7 to 64 lowercase hexadecimal characters", name, item.Value)
			continue
		}
		hashes = append(hashes, item.Value)
	}
	return hashes
}

// identity checks that task_id and phase match the folder and the file name.
func (f *fields) identity() {
	id, ok := f.text("task_id", true)
	if ok && id != f.taskID {
		f.errf("field %q: value %q, want %q", "task_id", id, f.taskID)
	}
	phase, ok := f.text("phase", true)
	if ok && phase != f.phase {
		f.errf("field %q: value %q, want %q", "phase", phase, f.phase)
	}
}

// joinOptions gives the list of allowed values for an error text.
func joinOptions[T ~string](allowed []T) string {
	parts := make([]string, len(allowed))
	for i, value := range allowed {
		parts[i] = string(value)
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
}
