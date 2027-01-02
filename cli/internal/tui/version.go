package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
	"github.com/pereira-a/pear-asdlc/cli/internal/outline"
)

// nodeSignature returns the content of a node that decides if it changed
// between two versions.
func nodeSignature(node *phaseNode) string {
	var b strings.Builder
	b.WriteString(node.id)
	b.WriteString("\x00")
	b.WriteString(node.title)
	b.WriteString("\x00")
	b.WriteString(node.problem)
	b.WriteString("\x00")
	b.WriteString(node.raw)
	for _, part := range node.parts {
		b.WriteString("\x00")
		b.WriteString(part.Label)
		b.WriteString("=")
		b.WriteString(part.Text)
	}
	return b.String()
}

// changelogEntry returns the change text of a version in the changelog of an
// outline, or "" when there is none.
func changelogEntry(out outline.Outline, version int) string {
	want := strconv.Itoa(version)
	for i := range out.Else.Sections {
		section := &out.Else.Sections[i]
		if section.Title != "Changelog" && section.Heading != "Changelog" {
			continue
		}
		if entry := changelogSectionEntry(section, want); entry != "" {
			return entry
		}
	}
	return ""
}

// changelogSectionEntry returns the change text of one version in a section.
func changelogSectionEntry(section *outline.Section, want string) string {
	for j := range section.Items {
		item := &section.Items[j]
		if itemVersion(*item) != want {
			continue
		}
		if text := itemChange(*item); text != "" {
			return text
		}
	}
	return ""
}

// itemVersion returns the version cell of a changelog row.
func itemVersion(item outline.Item) string {
	value := item.Key.Value
	for _, field := range item.Fields {
		if field.Name == "Version" {
			value = field.Value
		}
	}
	return strings.TrimSpace(markdown.Plain(value))
}

// itemChange returns the change cell of a changelog row.
func itemChange(item outline.Item) string {
	for _, field := range item.Fields {
		if field.Name == "Change" {
			return strings.TrimSpace(field.Value)
		}
	}
	return ""
}

// changedRemark returns the remark of a changed node, or "".
func (b *layoutBuilder) changedRemark(key string) string {
	if version := b.changed[key]; version > 0 {
		return fmt.Sprintf("changed in v%d", version)
	}
	return ""
}

// nodeSide returns the side remark of a node with its changed remark.
func (b *layoutBuilder) nodeSide(node *phaseNode) string {
	var parts []string
	if node.side != "" && (node.problem == "" || node.side != cannotReadRemark) {
		parts = append(parts, node.side)
	}
	if remark := b.changedRemark(node.key); remark != "" {
		parts = append(parts, remark)
	}
	return strings.Join(parts, ", ")
}
