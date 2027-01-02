package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// dialogRow is one row of a dialog with a key text and a description.
type dialogRow struct {
	key  string
	desc string
}

// dialog is a box that sits on top of the frame.
type dialog struct {
	title    string
	rows     []dialogRow
	footer   string
	cursor   int
	offset   int
	onEnter  func(index int) tea.Cmd
	keyWidth int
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
			{key: "0", desc: "task overview"},
			{key: "1 to 6", desc: "phase"},
			{key: "z", desc: "expand all"},
			{key: "g", desc: "IDs in the row"},
			{key: "n p", desc: "next or previous match"},
			{key: "/", desc: "filter, or search in a phase"},
			{key: "q", desc: "quit from the task list"},
			{key: "ctrl+c", desc: "quit from everywhere"},
		},
		footer:   "esc close",
		keyWidth: 19,
	}
}

// width returns the width of the dialog, at most 72 cells.
func (d *dialog) width(termWidth int) int {
	width := min(72, max(termWidth-8, 20))
	return max(width, 8)
}

// view returns the lines of the dialog at a terminal width and height.
func (d *dialog) view(termWidth, termHeight int) []string {
	width := d.width(termWidth)
	inner := width - 2
	lines := []string{d.border("╭", "─", d.title, inner)}
	lines = append(lines, "│"+strings.Repeat(" ", inner)+"│")
	keyWidth := d.keyWidth
	if keyWidth <= 0 {
		keyWidth = 19
	}
	start, end := d.visibleRows(termHeight)
	for i := start; i < end; i++ {
		row := d.rows[i]
		keyText := padCell(row.key, keyWidth)
		content := "  " + keyText + row.desc
		if d.onEnter != nil {
			marker := "  "
			if i == d.cursor {
				marker = "› "
			}
			content = marker + keyText + row.desc
		}
		lines = append(lines, "│"+padCell(content, inner)+"│")
	}
	lines = append(lines, "│"+strings.Repeat(" ", inner)+"│")
	lines = append(lines, d.border("╰", "─", d.footer, inner))
	return lines
}

// visibleRows returns the first and last visible row indexes.
func (d *dialog) visibleRows(termHeight int) (int, int) {
	if len(d.rows) == 0 {
		return 0, 0
	}
	maxRows := max(termHeight-4, 1)
	if len(d.rows) <= maxRows {
		return 0, len(d.rows)
	}
	d.offset = min(max(d.offset, 0), len(d.rows)-maxRows)
	d.offset = min(d.offset, d.cursor)
	if d.cursor >= d.offset+maxRows {
		d.offset = d.cursor - maxRows + 1
	}
	d.offset = min(max(d.offset, 0), len(d.rows)-maxRows)
	return d.offset, d.offset + maxRows
}

// move moves the cursor of a selectable dialog.
func (d *dialog) move(delta, termHeight int) {
	if d.onEnter == nil || len(d.rows) == 0 {
		return
	}
	d.cursor = min(max(d.cursor+delta, 0), len(d.rows)-1)
	d.visibleRows(termHeight)
}

// dialogMsg asks the root to show a dialog.
type dialogMsg struct{ dialog *dialog }

// dialogCmd returns a command that shows a dialog.
func dialogCmd(d *dialog) tea.Cmd {
	return func() tea.Msg { return dialogMsg{dialog: d} }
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
