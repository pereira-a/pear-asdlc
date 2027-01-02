package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

// phaseTrailEntry is where the user was before a link changed the phase.
type phaseTrailEntry struct {
	phase  artifact.Phase
	row    string
	offset int
}

// linkTarget is one place where an ID is defined.
type linkTarget struct {
	phase artifact.Phase
	key   string
}

// pushTrail remembers the cursor row and offset of the current phase.
func (m *phaseScreen) pushTrail() {
	layout := m.currentLayout()
	m.keepCursorIn(layout.rows)
	m.overview.trail = append(m.overview.trail, phaseTrailEntry{
		phase: m.phase, row: m.cursorKey, offset: m.offset,
	})
}

// openLinks lists the places where the IDs of the cursor row are defined.
func (m *phaseScreen) openLinks() tea.Cmd {
	row, pos := m.currentRow()
	if pos < 0 || row.node == nil || len(row.node.refs) == 0 {
		return noticeCmd("This item names no other ID.")
	}
	var rows []dialogRow
	var targets []linkTarget
	for _, ref := range row.node.refs {
		for _, page := range m.overview.ov.Pages {
			tree := buildPhaseTree(page, m.overview.ov.Gate)
			for _, node := range allPhaseNodes(tree) {
				if node.section || node.id == "" || node.id != ref {
					continue
				}
				rows = append(rows, dialogRow{
					key:  padCell(ref, 7) + " " + cleanText(string(page.Phase)),
					desc: m.firstWords(node.title),
				})
				targets = append(targets, linkTarget{phase: page.Phase, key: node.key})
			}
		}
	}
	if len(rows) == 0 {
		return noticeCmd(fmt.Sprintf("No item has the ID %s.", row.node.refs[0]))
	}
	dlg := &dialog{
		title: "IDs", rows: rows, footer: "enter go   esc close",
		keyWidth: 20, onEnter: func(index int) tea.Cmd {
			if index < 0 || index >= len(targets) {
				return nil
			}
			target := targets[index]
			m.pushTrail()
			return openPhaseNodeCmd(target.phase, target.key)
		},
	}
	return dialogCmd(dlg)
}

// firstWords returns the first words of a title for the link list.
func (m *phaseScreen) firstWords(title string) string {
	text := strings.Join(m.prose.cell(title, 32), " ")
	return truncateCell(text, 32)
}
