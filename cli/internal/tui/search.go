package tui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// searchSegment is the part of a match on one line of a node.
type searchSegment struct {
	line  int // line index within the node
	start int // start cell in the line text, without the cursor marker
	end   int // end cell, exclusive
}

// phaseMatch is one occurrence of the search text in a node.
type phaseMatch struct {
	nodeKey  string
	absolute bool // segment.line is a layout line index, not a line in the node
	segments []searchSegment
}

// newSearchInput returns the text input of the phase search.
func newSearchInput(st styles) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.SetVirtualCursor(false)
	inputStyles := textinput.DefaultDarkStyles()
	inputStyles.Focused.Text = st.filterText
	inputStyles.Blurred.Text = st.filterText
	inputStyles.Focused.Prompt = st.filterPrompt
	inputStyles.Blurred.Prompt = st.filterPrompt
	inputStyles.Cursor.Blink = false
	inputStyles.Cursor.Color = nil
	input.SetStyles(inputStyles)
	return input
}

// startSearch begins a new search input.
func (m *phaseScreen) startSearch() tea.Cmd {
	m.searching = true
	m.searchActive = false
	m.searchInput.Reset()
	m.searchInput.SetWidth(max(m.width-12, 1))
	return m.searchInput.Focus()
}

// handleSearchKey handles one key while the search text is written.
func (m *phaseScreen) handleSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case keyEnter:
		m.searching = false
		m.searchQuery = m.searchInput.Value()
		if strings.TrimSpace(m.searchQuery) == "" {
			m.endSearch()
			return nil
		}
		m.searchActive = true
		m.runSearch()
		return nil
	case keyEsc:
		m.endSearch()
		return nil
	}
	updated, cmd := m.searchInput.Update(msg)
	m.searchInput = updated
	return cmd
}

// endSearch ends the active search and clears the text.
func (m *phaseScreen) endSearch() {
	m.searching = false
	m.searchActive = false
	m.searchQuery = ""
	m.searchInput.Reset()
	m.matches = nil
	m.matchIndex = -1
}

// runSearch finds the matches of the query and goes to the first one.
func (m *phaseScreen) runSearch() {
	m.matches = m.findMatches(m.bodyWidth(), m.searchQuery)
	if len(m.matches) == 0 {
		m.matchIndex = -1
		return
	}
	m.gotoMatch(0)
}

// bodyWidth returns the content width of the phase body.
func (m *phaseScreen) bodyWidth() int {
	return bodyWidth(m.width)
}

// searchGroup is one block of lines that the search joins.
type searchGroup struct {
	key       string
	absolute  bool
	texts     []string
	lineIndex []int
}

// findMatches searches the complete lines that the screen shows when every
// node is open, and the text above the sections. The matches are in screen
// order.
func (m *phaseScreen) findMatches(contentWidth int, query string) []phaseMatch {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	layout := m.buildLinesForce(contentWidth, true)
	var matches []phaseMatch
	var group searchGroup
	active := false
	flush := func() {
		if !active || len(group.texts) == 0 {
			active = false
			return
		}
		matches = appendSearchMatches(matches, group, query)
		active = false
	}
	for lineIndex, line := range layout.lines {
		key, absolute, ok := searchLineGroup(layout, line)
		if !ok {
			flush()
			continue
		}
		if !active || group.absolute != absolute || group.key != key {
			flush()
			active = true
			group = searchGroup{key: key, absolute: absolute}
		}
		group.texts = append(group.texts, spanText(line.spans))
		group.lineIndex = append(group.lineIndex, lineIndex)
	}
	flush()
	return matches
}

// searchLineGroup returns the group key and kind of one layout line.
func searchLineGroup(layout phaseLayout, line ovLine) (string, bool, bool) {
	if line.row >= 0 {
		if line.row >= len(layout.rows) {
			return "", false, false
		}
		return layout.rows[line.row].key, false, true
	}
	if line.search && len(line.spans) > 0 {
		return "", true, true
	}
	return "", false, false
}

// appendSearchMatches adds the matches of one group, with layout line indexes
// for the absolute groups.
func appendSearchMatches(matches []phaseMatch, group searchGroup, query string) []phaseMatch {
	found := matchText(group.key, group.texts, query)
	for i := range found {
		found[i].absolute = group.absolute
		if group.absolute {
			for j := range found[i].segments {
				if index := found[i].segments[j].line; index >= 0 && index < len(group.lineIndex) {
					found[i].segments[j].line = group.lineIndex[index]
				}
			}
		}
	}
	return append(matches, found...)
}

// spanText returns the plain text of a line.
func spanText(spans []ovSpan) string {
	var b strings.Builder
	for _, span := range spans {
		b.WriteString(span.text)
	}
	return ansi.Strip(b.String())
}

// searchRune is one rune of the joined text of a node.
type searchRune struct {
	line  int
	start int
	end   int
	sep   bool
}

// matchText finds the matches in the joined lines of one node.
func matchText(nodeKey string, lines []string, query string) []phaseMatch {
	var runes []rune
	var meta []searchRune
	var previous string
	for i, line := range lines {
		trimmedLeft := strings.TrimLeftFunc(line, unicode.IsSpace)
		leading := ansi.StringWidth(line[:len(line)-len(trimmedLeft)])
		trimmed := strings.TrimRightFunc(trimmedLeft, unicode.IsSpace)
		if i > 0 && !endsWithHyphen(previous) {
			runes = append(runes, ' ')
			meta = append(meta, searchRune{sep: true})
		}
		previous = trimmed
		col := leading
		for _, r := range trimmed {
			width := ansi.StringWidth(string(r))
			runes = append(runes, r)
			meta = append(meta, searchRune{line: i, start: col, end: col + width})
			col += width
		}
	}
	lower := lowerRunes(runes)
	needle := lowerRunes([]rune(query))
	if len(needle) == 0 || len(lower) < len(needle) {
		return nil
	}
	var matches []phaseMatch
	for i := 0; i+len(needle) <= len(lower); i++ {
		if !slices.Equal(lower[i:i+len(needle)], needle) {
			continue
		}
		segments := matchSegments(meta[i : i+len(needle)])
		if len(segments) > 0 {
			matches = append(matches, phaseMatch{nodeKey: nodeKey, segments: segments})
		}
		i += len(needle) - 1
	}
	return matches
}

// endsWithHyphen reports whether the last word of a line ends in a hyphen.
func endsWithHyphen(line string) bool {
	words := strings.Fields(line)
	if len(words) == 0 {
		return false
	}
	return strings.HasSuffix(words[len(words)-1], "-")
}

// lowerRunes returns the lower-case form of each rune.
func lowerRunes(runes []rune) []rune {
	out := make([]rune, 0, len(runes))
	for _, r := range runes {
		lower := []rune(strings.ToLower(string(r)))
		if len(lower) == 1 {
			out = append(out, lower[0])
			continue
		}
		out = append(out, r)
	}
	return out
}

// matchSegments turns matched runes into cell ranges per line.
func matchSegments(meta []searchRune) []searchSegment {
	var segments []searchSegment
	for _, item := range meta {
		if item.sep {
			continue
		}
		if len(segments) == 0 || segments[len(segments)-1].line != item.line {
			segments = append(segments, searchSegment{
				line: item.line, start: item.start, end: item.end,
			})
			continue
		}
		last := &segments[len(segments)-1]
		last.end = max(last.end, item.end)
	}
	return segments
}

// gotoMatch opens the node of a match, moves the cursor there and scrolls to it.
func (m *phaseScreen) gotoMatch(index int) {
	if index < 0 || index >= len(m.matches) {
		return
	}
	m.matchIndex = index
	match := m.matches[index]
	if len(match.segments) == 0 {
		return
	}
	layout := m.currentLayout()
	if match.absolute {
		m.scrollToLine(layout, match.segments[0].line)
		return
	}
	node := m.nodeByKey(match.nodeKey)
	if node != nil {
		m.openPath(node)
	}
	m.cursorKey = match.nodeKey
	layout = m.currentLayout()
	m.keepCursorIn(layout.rows)
	rowPos := rowIndex(layout.rows, match.nodeKey)
	if rowPos < 0 {
		m.revealCursor()
		return
	}
	var own []int
	for i, line := range layout.lines {
		if line.row == rowPos {
			own = append(own, i)
		}
	}
	segmentLine := match.segments[0].line
	if segmentLine < 0 || segmentLine >= len(own) {
		m.revealCursor()
		return
	}
	m.scrollToLine(layout, own[segmentLine])
}

// scrollToLine scrolls until line is on the screen.
func (m *phaseScreen) scrollToLine(layout phaseLayout, line int) {
	height := m.bodyHeight()
	maxOffset := max(len(layout.lines)-height, 0)
	if line < m.offset {
		m.offset = line
	}
	if line >= m.offset+height {
		m.offset = line - height + 1
	}
	m.offset = clampOffset(m.offset, maxOffset)
}

// nodeByKey returns the node with key.
func (m *phaseScreen) nodeByKey(key string) *phaseNode {
	for _, node := range allPhaseNodes(m.tree) {
		if node.key == key {
			return node
		}
	}
	return nil
}

// rowIndex returns the index of a row with key, or -1.
func rowIndex(rows []phaseRow, key string) int {
	return slices.IndexFunc(rows, func(row phaseRow) bool { return row.key == key })
}

// nextMatch goes to the next match, around to the first after the last.
func (m *phaseScreen) nextMatch() {
	if !m.searchActive || len(m.matches) == 0 {
		return
	}
	next := (m.matchIndex + 1) % len(m.matches)
	m.gotoMatch(next)
}

// previousMatch goes to the previous match, around to the last before the first.
func (m *phaseScreen) previousMatch() {
	if !m.searchActive || len(m.matches) == 0 {
		return
	}
	prev := (m.matchIndex - 1 + len(m.matches)) % len(m.matches)
	m.gotoMatch(prev)
}

// searchPrompt returns the prompt text of an active search.
func (m *phaseScreen) searchPrompt() string {
	if m.searching {
		return "Search: " + m.searchInput.Value() + "█"
	}
	if !m.searchActive {
		return ""
	}
	if len(m.matches) == 0 {
		return fmt.Sprintf(`No match for "%s".`, m.searchQuery)
	}
	return fmt.Sprintf(`"%s" %d of %d`, m.searchQuery, m.matchIndex+1, len(m.matches))
}

// searchKeys returns the key bindings of the search.
func (m *phaseScreen) searchKeys() []key.Binding {
	if m.searching {
		return []key.Binding{
			key.NewBinding(key.WithKeys(keyEnter), key.WithHelp(keyEnter, "search")),
			key.NewBinding(key.WithKeys(keyEsc), key.WithHelp(keyEsc, "cancel")),
		}
	}
	var bindings []key.Binding
	if len(m.matches) > 0 {
		bindings = append(bindings,
			key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "next")),
			key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "previous")),
		)
	}
	bindings = append(bindings,
		key.NewBinding(key.WithKeys(keyEsc), key.WithHelp(keyEsc, "end search")),
		key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
	)
	return bindings
}

// currentHighlights returns the highlight ranges of the current match by line.
func (m *phaseScreen) currentHighlights(layout phaseLayout) map[int][]lipgloss.Range {
	if !m.searchActive || m.matchIndex < 0 || m.matchIndex >= len(m.matches) {
		return nil
	}
	match := m.matches[m.matchIndex]
	highlights := map[int][]lipgloss.Range{}
	if match.absolute {
		for _, segment := range match.segments {
			if segment.line < 0 || segment.line >= len(layout.lines) {
				continue
			}
			highlights[segment.line] = append(highlights[segment.line],
				lipgloss.NewRange(segment.start, segment.end, m.styles.match))
		}
		return highlights
	}
	rowPos := rowIndex(layout.rows, match.nodeKey)
	if rowPos < 0 {
		return nil
	}
	var own []int
	for i, line := range layout.lines {
		if line.row == rowPos {
			own = append(own, i)
		}
	}
	for _, segment := range match.segments {
		if segment.line < 0 || segment.line >= len(own) {
			continue
		}
		lineIndex := own[segment.line]
		offset := 0
		if layout.lines[lineIndex].row >= 0 {
			offset = 1
		}
		highlights[lineIndex] = append(highlights[lineIndex],
			lipgloss.NewRange(segment.start+offset, segment.end+offset, m.styles.match))
	}
	return highlights
}

// handleBack handles esc before the root closes the screen: first the search,
// then the link trail, then the stack.
func (m *phaseScreen) handleBack() (bool, screen) {
	if m.searchActive || m.searching {
		m.endSearch()
		return true, nil
	}
	if len(m.overview.trail) > 0 {
		entry := m.overview.trail[len(m.overview.trail)-1]
		m.overview.trail = m.overview.trail[:len(m.overview.trail)-1]
		target := m.overview.phaseScreen(entry.phase)
		target.width, target.height = m.overview.width, m.overview.height
		target.cursorKey = entry.row
		target.offset = entry.offset
		return true, target
	}
	return false, nil
}

// redoSearch runs the active search again after new data and keeps the same
// occurrence in the same node. It never moves the cursor, opens rows, or
// changes the offset.
func (m *phaseScreen) redoSearch() {
	if !m.searchActive || m.searchQuery == "" {
		return
	}
	oldIndex := m.matchIndex
	oldNode := ""
	oldAbsolute := false
	occurrence := 0
	if oldIndex >= 0 && oldIndex < len(m.matches) {
		oldMatch := m.matches[oldIndex]
		oldNode, oldAbsolute = oldMatch.nodeKey, oldMatch.absolute
		for i := range oldIndex {
			if m.matches[i].nodeKey == oldNode && m.matches[i].absolute == oldAbsolute {
				occurrence++
			}
		}
	}
	m.matches = m.findMatches(m.bodyWidth(), m.searchQuery)
	if len(m.matches) == 0 {
		m.matchIndex = -1
		return
	}
	var same []int
	if oldIndex >= 0 {
		for i, match := range m.matches {
			if match.nodeKey == oldNode && match.absolute == oldAbsolute {
				same = append(same, i)
			}
		}
	}
	if len(same) > 0 {
		m.matchIndex = same[min(occurrence, len(same)-1)]
		return
	}
	m.matchIndex = min(max(oldIndex, 0), len(m.matches)-1)
}
