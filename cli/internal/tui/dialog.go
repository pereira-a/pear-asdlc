package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// dialogRow is one row of a dialog with a key text and a description.
type dialogRow struct {
	key  string
	desc string
}

// dialog is a box that sits on top of the frame.
type dialog struct {
	title  string
	rows   []dialogRow
	footer string
}

// keysDialog returns the dialog with all keys that work after this task.
func keysDialog() *dialog {
	return &dialog{
		title: "Keys",
		rows: []dialogRow{
			{key: "↑ ↓  or  j k", desc: "move"},
			{key: "pgup pgdn", desc: "move one page"},
			{key: "enter, →", desc: "open or expand"},
			{key: "←", desc: "collapse"},
			{key: keyEsc, desc: "back, always"},
			{key: "o", desc: "open the file in your editor"},
			{key: "w", desc: "next task that needs you"},
			{key: "/", desc: "filter"},
			{key: "q", desc: "quit from the task list"},
			{key: "ctrl+c", desc: "quit from everywhere"},
		},
		footer: "esc close",
	}
}

// width returns the width of the dialog, at most 72 cells.
func (d *dialog) width(termWidth int) int {
	width := min(72, max(termWidth-8, 20))
	return max(width, 8)
}

// view returns the lines of the dialog at a terminal width.
func (d *dialog) view(termWidth int) []string {
	width := d.width(termWidth)
	inner := width - 2
	lines := []string{d.border("╭", "─", d.title, inner)}
	lines = append(lines, "│"+strings.Repeat(" ", inner)+"│")
	for _, row := range d.rows {
		keyText := padCell(row.key, 19)
		content := "  " + keyText + row.desc
		lines = append(lines, "│"+padCell(content, inner)+"│")
	}
	lines = append(lines, "│"+strings.Repeat(" ", inner)+"│")
	lines = append(lines, d.border("╰", "─", d.footer, inner))
	return lines
}

// border returns the top or bottom border line with a title or footer.
func (d *dialog) border(edge, fill, text string, inner int) string {
	prefix := fill + " " + text + " "
	dashes := max(inner-ansi.StringWidth(prefix), 0)
	return edge + prefix + strings.Repeat(fill, dashes) + edgeRight(edge)
}

// edgeRight returns the right corner of a border.
func edgeRight(edge string) string {
	if edge == "╭" {
		return "╮"
	}
	return "╯"
}
