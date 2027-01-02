package tui

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/pipeline"
)

// rawRowKey is the key of the original text row of a broken file.
const rawRowKey = "raw"

// phaseScreen shows the artifact of one phase.
type phaseScreen struct {
	styles   styles
	overview *overviewScreen
	phase    artifact.Phase
	prose    *prose

	page             app.PhasePage
	tree             *phaseTree
	gate             pipeline.GateKind
	seen             app.PhasePage
	hasSeen          bool
	rememberedCursor string
	rememberedOffset int
	changed          map[string]int
	change           string
	hasBar           bool
	hasChange        bool

	width  int
	height int
	offset int

	cursorKey string
	cursorPos int
	open      map[string]bool

	searchInput  textinput.Model
	searching    bool
	searchActive bool
	searchQuery  string
	matches      []phaseMatch
	matchIndex   int
}

// phaseScreen returns the remembered phase screen of one phase.
func (m *overviewScreen) phaseScreen(phase artifact.Phase) *phaseScreen {
	if m.phases == nil {
		m.phases = map[artifact.Phase]*phaseScreen{}
	}
	if s, ok := m.phases[phase]; ok {
		s.overview = m
		s.syncPage()
		return s
	}
	s := newPhaseScreen(m, phase)
	m.phases[phase] = s
	return s
}

// newPhaseScreen returns the phase screen of one phase on top of an overview.
func newPhaseScreen(ov *overviewScreen, phase artifact.Phase) *phaseScreen {
	width, height := ov.width, ov.height
	if width == 0 {
		width = 80
	}
	if height == 0 {
		height = 24
	}
	m := &phaseScreen{
		styles: ov.styles, overview: ov, phase: phase,
		prose: newProse(ov.styles.color), width: width, height: height,
		open: map[string]bool{}, searchInput: newSearchInput(ov.styles),
		changed: map[string]int{},
	}
	m.syncPage()
	return m
}

// syncPage reads the page of this phase from the overview data. The screen
// always shows the newest page; seen is the last readable page and the base of
// the next comparison.
func (m *phaseScreen) syncPage() {
	newPage := phasePageFromOverview(m.overview.ov, m.phase)
	newTree := buildPhaseTree(newPage, m.overview.ov.Gate)
	m.gate = m.overview.ov.Gate
	if !newPage.Exists || newPage.Problem != "" {
		m.setUnreadable(newPage, newTree)
		return
	}
	m.setReadable(newPage, newTree)
}

// setUnreadable shows a new page that is missing or cannot be read.
func (m *phaseScreen) setUnreadable(newPage app.PhasePage, newTree *phaseTree) {
	oldReadable := m.page.Exists && m.page.Problem == ""
	if oldReadable {
		if m.cursorKey != "" && m.cursorKey != rawRowKey {
			m.rememberedCursor = m.cursorKey
		}
		m.rememberedOffset = m.offset
		m.offset = 0
		m.cursorKey = ""
		m.cursorPos = 0
	}
	m.page = newPage
	m.tree = newTree
}

// setReadable shows a new readable page and compares it with the last readable
// page.
func (m *phaseScreen) setReadable(newPage app.PhasePage, newTree *phaseTree) {
	oldReadable := m.page.Exists && m.page.Problem == ""
	oldCursor := m.cursorKey
	if m.rememberedCursor != "" {
		oldCursor = m.rememberedCursor
	}
	if !oldReadable {
		m.offset = m.rememberedOffset
		m.rememberedCursor = ""
		m.rememberedOffset = 0
	}
	var oldTree *phaseTree
	higher := m.hasSeen && newPage.Version > m.seen.Version
	if m.hasSeen {
		oldTree = buildPhaseTree(m.seen, m.overview.ov.Gate)
	}
	if higher {
		m.compareVersions(oldTree, newTree, newPage.Version)
		m.setChangeLine(newPage, newPage.Version)
	}
	m.seen = newPage
	m.hasSeen = true
	m.page = newPage
	m.tree = newTree
	if oldCursor != "" {
		m.cursorKey = oldCursor
	}
	if higher {
		m.openMovedSections(oldTree, oldCursor)
	}
}

// compareVersions marks changed and new nodes with the new version.
func (m *phaseScreen) compareVersions(oldTree, newTree *phaseTree, version int) {
	oldByKey := map[string]*phaseNode{}
	for _, node := range allPhaseNodes(oldTree) {
		oldByKey[node.key] = node
	}
	var changed []*phaseNode
	for _, node := range allPhaseNodes(newTree) {
		if node.noChange || !versionNodeChanged(node, oldByKey) {
			continue
		}
		m.changed[node.key] = version
		changed = append(changed, node)
	}
	m.propagateChanges(changed, version)
}

// versionNodeChanged reports whether a node changed in a new version.
func versionNodeChanged(node *phaseNode, oldByKey map[string]*phaseNode) bool {
	old, ok := oldByKey[node.key]
	if node.section && len(node.children) > 0 {
		if ok {
			return nodeSignature(old) != nodeSignature(node)
		}
		return len(node.parts) > 0 || node.problem != ""
	}
	return !ok || nodeSignature(old) != nodeSignature(node)
}

// propagateChanges marks closed parent sections of changed nodes.
func (m *phaseScreen) propagateChanges(nodes []*phaseNode, version int) {
	for _, node := range nodes {
		for parent := node.parent; parent != nil; parent = parent.parent {
			if !parent.section || len(parent.children) == 0 || parent.noChange {
				continue
			}
			if !m.isOpen(parent) {
				m.changed[parent.key] = version
			}
		}
	}
}

// setChangeLine stores the changelog entry of a new version.
func (m *phaseScreen) setChangeLine(page app.PhasePage, version int) {
	if entry := changelogEntry(page.Outline, version); entry != "" {
		m.change = entry
		m.hasBar = true
		m.hasChange = true
		return
	}
	m.change = fmt.Sprintf("Version %d is here.", version)
	m.hasBar = false
	m.hasChange = true
}

// openMovedSections opens the section of an open item or the cursor row when
// it moved to a closed section.
func (m *phaseScreen) openMovedSections(oldTree *phaseTree, cursorKey string) {
	oldByKey := map[string]*phaseNode{}
	for _, node := range allPhaseNodes(oldTree) {
		oldByKey[node.key] = node
	}
	keys := map[string]bool{cursorKey: true}
	for _, node := range allPhaseNodes(oldTree) {
		if !node.section && node.key != "" && m.isOpen(node) {
			keys[node.key] = true
		}
	}
	for key := range keys {
		if key == "" {
			continue
		}
		oldNode, newNode := oldByKey[key], m.nodeByKey(key)
		if oldNode == nil || newNode == nil {
			continue
		}
		if sectionKeyOf(oldNode) == sectionKeyOf(newNode) {
			continue
		}
		for current := newNode; current != nil; current = current.parent {
			if current.section && !m.isOpen(current) {
				m.open[current.key] = true
			}
		}
	}
}

// sectionKeyOf returns the key of the section of a node.
func sectionKeyOf(node *phaseNode) string {
	for current := node; current != nil; current = current.parent {
		if current.section {
			return current.key
		}
	}
	return ""
}

// openNeeds opens the sections of the phase that need the user.
func (m *phaseScreen) openNeeds() {
	anchor := m.takeAnchor(m.cursorKey)
	for _, section := range m.tree.sections {
		if section.needs {
			m.open[section.key] = true
		}
	}
	m.restoreAnchor(anchor)
}

// focusItem opens the node with lookup, and its parents, and puts the cursor
// on it. It looks in the sections that need the user first.
func (m *phaseScreen) focusItem(lookup string) {
	lookup = strings.TrimSpace(lookup)
	if lookup == "" {
		return
	}
	for pass := range 2 {
		for _, section := range m.tree.sections {
			if pass == 0 && !section.needs {
				continue
			}
			if node := findPhaseNode(section, lookup); node != nil {
				m.openPath(node)
				m.cursorKey = node.key
				m.cursorPos = 0
				m.revealCursor()
				return
			}
		}
	}
}

// focusNodeKey opens the node with key, and its parents, and puts the cursor
// on it.
func (m *phaseScreen) focusNodeKey(key string) {
	node := m.nodeByKey(key)
	if node == nil {
		return
	}
	m.openPath(node)
	m.cursorKey = node.key
	m.cursorPos = 0
	m.revealCursor()
}

// findPhaseNode returns the node with lookup in a subtree.
func findPhaseNode(node *phaseNode, lookup string) *phaseNode {
	if phaseNodeMatches(node, lookup) {
		return node
	}
	for _, child := range node.children {
		if found := findPhaseNode(child, lookup); found != nil {
			return found
		}
	}
	return nil
}

// phaseNodeMatches reports whether a node has the ID or first cell text.
func phaseNodeMatches(node *phaseNode, lookup string) bool {
	if node.id != "" && node.id == lookup {
		return true
	}
	if node.firstCell != "" && node.firstCell == lookup {
		return true
	}
	if node.section {
		if strings.EqualFold(node.heading, lookup) || strings.EqualFold(node.title, lookup) {
			return true
		}
	}
	return false
}

// openPath opens a node and all its parents.
func (m *phaseScreen) openPath(node *phaseNode) {
	for current := node; current != nil; current = current.parent {
		m.open[current.key] = true
	}
}

// revealCursor scrolls until the cursor row is on the screen.
func (m *phaseScreen) revealCursor() {
	layout := m.currentLayout()
	m.keepCursorIn(layout.rows)
	if len(layout.rows) == 0 {
		return
	}
	height := m.bodyHeight()
	maxOffset := max(len(layout.lines)-height, 0)
	first := rowFirstLine(layout, m.cursorPos)
	if first < m.offset {
		m.offset = first
	}
	if first >= m.offset+height {
		m.offset = first - height + 1
	}
	m.offset = clampOffset(m.offset, maxOffset)
}

// phasePageFromOverview returns the page of this phase in an overview.
func phasePageFromOverview(ov app.Overview, phase artifact.Phase) app.PhasePage {
	for _, page := range ov.Pages {
		if page.Phase == phase {
			return page
		}
	}
	return app.PhasePage{Phase: phase, State: string(phase)}
}

// update handles one message of the phase screen.
func (m *phaseScreen) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		before := m.takeAnchor(m.cursorKey)
		m.width, m.height = msg.Width, msg.Height
		m.searchInput.SetWidth(max(m.width-12, 1))
		m.restoreAnchor(before)
		if m.searchActive {
			m.redoSearch()
		}
		return nil
	case overviewMsg:
		if msg.owner != m.overview {
			return nil
		}
		newPage := phasePageFromOverview(msg.ov, m.phase)
		if reflect.DeepEqual(newPage, m.page) && msg.ov.Gate == m.gate {
			return nil
		}
		wasReadable := m.page.Exists && m.page.Problem == ""
		var before phaseAnchor
		if wasReadable {
			before = m.takeAnchor(m.cursorKey)
		}
		m.syncPage()
		nowReadable := m.page.Exists && m.page.Problem == ""
		if wasReadable && nowReadable {
			m.restoreAnchor(before)
		}
		m.redoSearch()
		return nil
	case tasksMsg:
		return nil
	case editorMsg:
		return nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		return nil
	}
}

// missing reports whether the artifact of this phase does not exist.
func (m *phaseScreen) missing() bool {
	return !m.page.Exists && m.page.Problem == ""
}

// handleKey handles one key press of the phase screen.
func (m *phaseScreen) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.missing() {
		return noticeCmd(m.missingNotice())
	}
	if m.searching {
		return m.handleSearchKey(msg)
	}
	switch msg.String() {
	case "up", "k":
		m.moveUp()
	case keyDown, "j":
		m.moveDown()
	case keyPgUp:
		m.pageBy(-max(m.bodyHeight()-1, 1))
	case keyPgDown:
		m.pageBy(max(m.bodyHeight()-1, 1))
	case keyEnter:
		m.toggleCurrent()
	case keyRight, "l":
		m.openCurrent()
	case keyLeft, "h":
		m.closeCurrent()
	case "z":
		m.toggleAll()
	case "o":
		return openFile(m.overview.ctx, m.page.Path)
	case "w":
		task, notice := nextTask(m.overview.tasks, m.overview.id, false)
		if notice != "" {
			return noticeCmd(notice)
		}
		return openTaskCmd(task.ID)
	case "q":
		return noticeCmd("This key works only in the task list.")
	case "/":
		return m.startSearch()
	case "n":
		if m.searchActive {
			if len(m.matches) > 0 {
				m.nextMatch()
			}
			return nil
		}
		return noticeCmd("Search first, with /.")
	case "p":
		if m.searchActive {
			if len(m.matches) > 0 {
				m.previousMatch()
			}
			return nil
		}
		return noticeCmd("Search first, with /.")
	case "g":
		return m.openLinks()
	}
	return nil
}

// missingNotice returns the notice of a phase without an artifact.
func (m *phaseScreen) missingNotice() string {
	return absentNotice(m.page, "has no artifact now.")
}

// absentNotice says why a phase without a readable artifact shows nothing.
// idle ends the text when no agent writes the file.
func absentNotice(page app.PhasePage, idle string) string {
	switch {
	case page.Unread:
		return "pear cannot read " + page.Phase.File() + " yet, because the task runs."
	case page.Symbol == pipeline.StateRunning:
		return string(page.Phase) + " is running and has no artifact yet."
	case page.Symbol == pipeline.StateFailed:
		return string(page.Phase) + " failed and has no artifact."
	}
	return string(page.Phase) + " " + idle
}

// phaseNodeExpandable reports whether a row opens. Every row of the tree does,
// also one with only a title: the closed line can cut it at any width. The row
// of the original text is always complete.
func phaseNodeExpandable(node *phaseNode) bool {
	return node != nil && node.key != rawRowKey
}

// isOpen reports whether a node is open.
func (m *phaseScreen) isOpen(node *phaseNode) bool {
	if value, ok := m.open[node.key]; ok {
		return value
	}
	return node.startsOpen
}

// currentLayout returns the layout at the current width.
func (m *phaseScreen) currentLayout() phaseLayout {
	return m.buildLines(bodyWidth(m.width))
}

// currentRow returns the row of the cursor.
func (m *phaseScreen) currentRow() (phaseRow, int) {
	layout := m.currentLayout()
	m.keepCursorIn(layout.rows)
	if len(layout.rows) == 0 {
		return phaseRow{}, -1
	}
	return layout.rows[m.cursorPos], m.cursorPos
}

// keepCursorIn keeps the cursor on its row after the layout changed.
func (m *phaseScreen) keepCursorIn(rows []phaseRow) {
	if len(rows) == 0 {
		m.cursorKey = ""
		m.cursorPos = 0
		return
	}
	if pos := rowIndex(rows, m.cursorKey); pos >= 0 {
		m.cursorPos = pos
		return
	}
	pos := min(max(m.cursorPos, 0), len(rows)-1)
	m.cursorPos = pos
	m.cursorKey = rows[pos].key
}

// phaseAnchor remembers the screen row of the cursor row.
type phaseAnchor struct {
	key     string
	screenY int
	ok      bool
}

// takeAnchor records where the row with key is on the screen.
func (m *phaseScreen) takeAnchor(key string) phaseAnchor {
	layout := m.currentLayout()
	m.keepCursorIn(layout.rows)
	anchor := phaseAnchor{key: key}
	if pos := rowIndex(layout.rows, key); pos >= 0 {
		if line := rowFirstLine(layout, pos); line >= 0 {
			anchor.screenY = line - m.offset
			anchor.ok = true
		}
	}
	return anchor
}

// restoreAnchor puts the anchored row back on the screen when possible.
func (m *phaseScreen) restoreAnchor(anchor phaseAnchor) {
	layout := m.currentLayout()
	if anchor.key != "" && rowIndex(layout.rows, anchor.key) >= 0 {
		m.cursorKey = anchor.key
	}
	m.keepCursorIn(layout.rows)
	height := m.bodyHeight()
	maxOffset := max(len(layout.lines)-height, 0)
	if !anchor.ok {
		m.offset = clampOffset(m.offset, maxOffset)
		return
	}
	line := -1
	if pos := rowIndex(layout.rows, m.cursorKey); pos >= 0 {
		line = rowFirstLine(layout, pos)
	}
	if line < 0 {
		m.offset = clampOffset(m.offset, maxOffset)
		return
	}
	m.offset = clampOffset(line-anchor.screenY, maxOffset)
	// A row that was on the screen stays there, also when closing it removed
	// the lines that were visible.
	if anchor.screenY < height {
		pos := rowIndex(layout.rows, m.cursorKey)
		if m.offset > rowLastLine(layout, pos) || m.offset+height <= line {
			m.offset = clampOffset(line, maxOffset)
		}
	}
}

// rowFirstLine returns the first line index of a row, or -1.
func rowFirstLine(layout phaseLayout, row int) int {
	for i, line := range layout.lines {
		if line.row == row && line.first {
			return i
		}
	}
	return -1
}

// rowLastLine returns the last line index of a row, or -1.
func rowLastLine(layout phaseLayout, row int) int {
	last := -1
	for i, line := range layout.lines {
		if line.row == row {
			last = i
		}
	}
	return last
}

// moveDown moves the cursor or scrolls down one line.
func (m *phaseScreen) moveDown() {
	layout := m.currentLayout()
	m.keepCursorIn(layout.rows)
	if len(layout.rows) == 0 {
		return
	}
	height := m.bodyHeight()
	maxOffset := max(len(layout.lines)-height, 0)
	m.offset = clampOffset(m.offset, maxOffset)
	last := rowLastLine(layout, m.cursorPos)
	if last >= m.offset+height {
		m.offset = min(m.offset+1, maxOffset)
		return
	}
	if m.cursorPos >= len(layout.rows)-1 {
		return
	}
	m.cursorPos++
	m.cursorKey = layout.rows[m.cursorPos].key
	first := rowFirstLine(layout, m.cursorPos)
	if first >= m.offset+height {
		m.offset = first - height + 1
	}
	if first < m.offset {
		m.offset = first
	}
	m.offset = clampOffset(m.offset, maxOffset)
}

// moveUp moves the cursor or scrolls up one line.
func (m *phaseScreen) moveUp() {
	layout := m.currentLayout()
	m.keepCursorIn(layout.rows)
	if len(layout.rows) == 0 {
		return
	}
	height := m.bodyHeight()
	maxOffset := max(len(layout.lines)-height, 0)
	m.offset = clampOffset(m.offset, maxOffset)
	if m.cursorPos == 0 {
		if m.offset > 0 {
			m.offset--
		}
		return
	}
	first := rowFirstLine(layout, m.cursorPos)
	if first < m.offset {
		m.offset--
		return
	}
	m.cursorPos--
	m.cursorKey = layout.rows[m.cursorPos].key
	last := rowLastLine(layout, m.cursorPos)
	if last >= 0 && last < m.offset {
		m.offset = last
	}
	m.offset = clampOffset(m.offset, maxOffset)
}

// pageBy scrolls by delta lines and moves the cursor to the first visible row.
func (m *phaseScreen) pageBy(delta int) {
	layout := m.currentLayout()
	m.keepCursorIn(layout.rows)
	height := m.bodyHeight()
	maxOffset := max(len(layout.lines)-height, 0)
	m.offset = clampOffset(m.offset+delta, maxOffset)
	for i := range layout.rows {
		last := rowLastLine(layout, i)
		first := rowFirstLine(layout, i)
		if last >= m.offset && first < m.offset+height {
			m.cursorPos = i
			m.cursorKey = layout.rows[i].key
			return
		}
	}
}

// toggleCurrent opens or closes the row of the cursor.
func (m *phaseScreen) toggleCurrent() {
	row, pos := m.currentRow()
	if pos < 0 || !phaseNodeExpandable(row.node) {
		return
	}
	anchor := m.takeAnchor(row.key)
	m.open[row.key] = !m.isOpen(row.node)
	m.restoreAnchor(anchor)
}

// openCurrent opens the row of the cursor.
func (m *phaseScreen) openCurrent() {
	row, pos := m.currentRow()
	if pos < 0 || !phaseNodeExpandable(row.node) || m.isOpen(row.node) {
		return
	}
	anchor := m.takeAnchor(row.key)
	m.open[row.key] = true
	m.restoreAnchor(anchor)
}

// closeCurrent closes the row, or goes to the parent and closes it when closed.
func (m *phaseScreen) closeCurrent() {
	row, pos := m.currentRow()
	if pos < 0 || !phaseNodeExpandable(row.node) {
		return
	}
	node := row.node
	if m.isOpen(node) {
		anchor := m.takeAnchor(node.key)
		m.open[node.key] = false
		m.restoreAnchor(anchor)
		return
	}
	parent := node.parent
	if parent == nil {
		return
	}
	anchor := m.takeAnchor(parent.key)
	m.open[parent.key] = false
	m.cursorKey = parent.key
	m.restoreAnchor(anchor)
}

// toggleAll opens everything when something is closed, else closes everything.
func (m *phaseScreen) toggleAll() {
	nodes := allPhaseNodes(m.tree)
	if len(nodes) == 0 {
		return
	}
	anchor := m.takeAnchor(m.cursorKey)
	sectionKey := ""
	if row, pos := m.currentRow(); pos >= 0 && row.node != nil && !row.node.section {
		for node := row.node; node != nil; node = node.parent {
			if node.section {
				sectionKey = node.key
				break
			}
		}
	}
	target := !m.allOpen(nodes)
	var sectionAnchor phaseAnchor
	if !target && sectionKey != "" {
		sectionAnchor = m.takeAnchor(sectionKey)
	}
	for _, node := range nodes {
		m.open[node.key] = target
	}
	if !target && sectionKey != "" {
		m.cursorKey = sectionKey
		m.restoreAnchor(sectionAnchor)
		return
	}
	m.restoreAnchor(anchor)
}

// allOpen reports whether every node is open.
func (m *phaseScreen) allOpen(nodes []*phaseNode) bool {
	return !slices.ContainsFunc(nodes, func(node *phaseNode) bool { return !m.isOpen(node) })
}

// allPhaseNodes returns every node of a tree.
func allPhaseNodes(tree *phaseTree) []*phaseNode {
	var nodes []*phaseNode
	var add func(node *phaseNode)
	add = func(node *phaseNode) {
		nodes = append(nodes, node)
		for _, child := range node.children {
			add(child)
		}
	}
	for _, section := range tree.sections {
		add(section)
	}
	return nodes
}

// header returns the first lines of the phase screen.
func (m *phaseScreen) header(width int) header {
	id := m.overview.ov.ID
	if id == "" {
		id = m.overview.id
	}
	h := header{task: cleanText(id), phase: string(m.phase)}
	if width >= 110 {
		h.gap = strings.Repeat(" ", sidebarWidth) + "│"
		return h
	}
	h.phases = m.overview.phaseLine(string(m.phase))
	return h
}

// keys returns the key bindings of the last row.
func (m *phaseScreen) keys() []key.Binding {
	if m.missing() {
		return []key.Binding{
			key.NewBinding(key.WithKeys("0", "1", "2", "3", "4", "5", "6"), key.WithHelp("0-6", "phase")),
			key.NewBinding(key.WithKeys(keyEsc), key.WithHelp(keyEsc, "back")),
			key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
		}
	}
	if m.searching || m.searchActive {
		return m.searchKeys()
	}
	row, pos := m.currentRow()
	expandable := pos >= 0 && phaseNodeExpandable(row.node)
	var bindings []key.Binding
	if expandable {
		enterHelp := "expand"
		if m.isOpen(row.node) {
			enterHelp = "collapse"
		}
		bindings = append(bindings, key.NewBinding(
			key.WithKeys(keyEnter, keyRight, "l", keyLeft, "h"),
			key.WithHelp(keyEnter, enterHelp)))
	}
	nodes := allPhaseNodes(m.tree)
	if len(nodes) > 0 {
		zHelp := "expand all"
		if m.allOpen(nodes) {
			zHelp = "collapse all"
		}
		bindings = append(bindings, key.NewBinding(key.WithKeys("z"), key.WithHelp("z", zHelp)))
	}
	bindings = append(bindings, key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")))
	if pos >= 0 && row.node != nil && len(row.node.refs) > 0 {
		bindings = append(bindings, key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "IDs")))
	}
	bindings = append(bindings,
		key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "editor")),
		key.NewBinding(key.WithKeys("1", "2", "3", "4", "5", "6"), key.WithHelp("1-6", "phase")),
		key.NewBinding(key.WithKeys(keyEsc), key.WithHelp(keyEsc, "back")),
		key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
	)
	return bindings
}

// prompt returns the notice or search text before the keys in the last row.
func (m *phaseScreen) prompt() string {
	if m.missing() {
		return ""
	}
	return m.searchPrompt()
}

// typing reports whether the search text is being written.
func (m *phaseScreen) typing() bool { return m.searching }

// bodyHeight returns the number of rows in the body.
func (m *phaseScreen) bodyHeight() int {
	height := max(m.height, 16)
	if m.header(m.width).phases != "" {
		return max(height-6, 1)
	}
	return max(height-5, 1)
}
