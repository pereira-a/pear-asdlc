package tui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// doneCursorID is the cursor value on the heading Done.
const doneCursorID = "\x00done"

// keyEsc is the key that closes, clears or goes back.
const keyEsc = "esc"

// The groups of the list in display order.
var groupOrder = []app.TaskGroup{
	app.GroupNeedsYou, app.GroupFailed, app.GroupRunning, app.GroupReady, app.GroupDone,
}

// listRow is one cursorable row of the list: a task or the heading Done.
type listRow struct {
	heading bool
	group   app.TaskGroup
	task    app.TaskSummary
}

// groupView is one visible group of the list.
type groupView struct {
	group   app.TaskGroup
	tasks   []app.TaskSummary
	count   int
	open    bool
	heading bool
}

// listScreen holds the cursor, the open state of Done and the filter.
type listScreen struct {
	styles styles

	tasks     []app.TaskSummary
	loaded    bool
	now       time.Time
	width     int
	height    int
	cursorID  string
	cursorPos int

	doneOpen   bool
	filtering  bool
	filterText string
	filter     textinput.Model
}

// newListScreen returns the screen with the task list.
func newListScreen(st styles) *listScreen {
	m := &listScreen{styles: st, width: 80, height: 24}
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
	m.filter = input
	return m
}

// update handles one message of the list screen.
func (m *listScreen) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.filter.SetWidth(max(m.width-12, 1))
		return nil
	case tasksMsg:
		m.tasks = msg.tasks
		m.now = msg.now
		m.loaded = true
		m.keepCursor()
		return nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		return nil
	}
}

// handleKey handles one key press of the list.
func (m *listScreen) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.filtering {
		return m.handleFilterKey(msg)
	}
	switch msg.String() {
	case "up", "k":
		m.move(-1)
	case keyDown, "j":
		m.move(1)
	case keyPgUp:
		m.move(-m.bodyHeight())
	case keyPgDown:
		m.move(m.bodyHeight())
	case keyEnter:
		if m.onDoneHeading() && m.filterText == "" {
			m.doneOpen = !m.doneOpen
			m.keepCursor()
			break
		}
		if task, ok := m.cursorTask(); ok {
			return openTaskCmd(task.ID)
		}
	case "right", "l":
		if m.onDoneHeading() && m.filterText == "" {
			m.doneOpen = true
			m.keepCursor()
			break
		}
		if task, ok := m.cursorTask(); ok {
			return openTaskCmd(task.ID)
		}
	case keyLeft, "h":
		if m.filterText == "" && (m.onDoneHeading() || m.cursorInDoneTask()) {
			m.doneOpen = false
			m.cursorID = doneCursorID
			m.keepCursor()
		}
	case "/":
		m.filtering = true
		return m.filter.Focus()
	case keyEsc:
		if m.filterText != "" {
			m.filterText = ""
			m.filter.Reset()
			m.keepCursor()
		}
	case "o":
		return noticeCmd("Open a task first.")
	case "w":
		task, notice := nextTask(m.tasks, m.cursorID, true)
		if notice != "" {
			return noticeCmd(notice)
		}
		return openTaskCmd(task.ID)
	case "q":
		return tea.Quit
	}
	return nil
}

// handleFilterKey handles one key press while the filter is being written.
func (m *listScreen) handleFilterKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case keyEnter:
		m.filtering = false
		m.filterText = m.filter.Value()
		m.keepCursor()
		return nil
	case keyEsc:
		m.filtering = false
		m.filterText = ""
		m.filter.Reset()
		m.keepCursor()
		return nil
	case "up":
		m.move(-1)
		return nil
	case keyDown:
		m.move(1)
		return nil
	}
	updated, cmd := m.filter.Update(msg)
	m.filter = updated
	m.filterText = m.filter.Value()
	m.keepCursor()
	return cmd
}

// view renders the body of the list at a width and height.
func (m *listScreen) view(width, height int) string {
	if !m.loaded {
		return ""
	}
	if len(m.tasks) == 0 {
		return truncateCell("No tasks yet. Run pear run <task-id> <spec> to start one.", width)
	}
	if m.filterText != "" && !m.hasMatch() {
		return truncateCell(`No task matches "`+ui.Clean(m.filterText)+`". esc clears the filter.`, width)
	}
	lines, cursorLine := m.renderLines(width)
	if height <= 0 {
		return ""
	}
	offset := 0
	if len(lines) > height && cursorLine >= 0 {
		offset = clampOffset(cursorLine-height/2, len(lines)-height)
	}
	start := min(offset, len(lines))
	end := min(start+height, len(lines))
	return strings.Join(lines[start:end], "\n")
}

// clampOffset keeps a scroll offset between 0 and maxOffset.
func clampOffset(offset, maxOffset int) int {
	if offset < 0 {
		return 0
	}
	if offset > maxOffset {
		return maxOffset
	}
	return offset
}

// hasMatch reports whether at least one task matches the filter.
func (m *listScreen) hasMatch() bool {
	for _, task := range m.tasks {
		if matchesFilter(task, m.filterText) {
			return true
		}
	}
	return false
}

// header returns an empty header for the list.
func (m *listScreen) header(int) header { return header{} }

// cursorTask returns the task under the cursor.
func (m *listScreen) cursorTask() (app.TaskSummary, bool) {
	if m.cursorID == "" || m.onDoneHeading() {
		return app.TaskSummary{}, false
	}
	for _, task := range m.tasks {
		if task.ID == m.cursorID {
			return task, true
		}
	}
	return app.TaskSummary{}, false
}

// keys returns the key bindings of the last row.
func (m *listScreen) keys() []key.Binding {
	if m.filtering {
		return []key.Binding{
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "keep")),
			key.NewBinding(key.WithKeys(keyEsc), key.WithHelp(keyEsc, "clear")),
		}
	}
	bindings := []key.Binding{
		key.NewBinding(key.WithKeys("up", "k", "down", "j"), key.WithHelp("↑↓", "move")),
	}
	doneHeading := m.onDoneHeading() && m.filterText == ""
	if doneHeading {
		action := "open"
		if m.doneOpenEffective() {
			action = "close"
		}
		bindings = append(bindings, key.NewBinding(
			key.WithKeys(keyEnter, keyRight, "l"), key.WithHelp("enter", action)))
	} else if _, ok := m.cursorTask(); ok {
		bindings = append(bindings, key.NewBinding(
			key.WithKeys(keyEnter, keyRight, "l"), key.WithHelp("enter", "open")))
	}
	bindings = append(bindings, key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")))
	if m.filterText != "" {
		bindings = append(bindings, key.NewBinding(key.WithKeys(keyEsc), key.WithHelp(keyEsc, "clear filter")))
	}
	if !doneHeading && m.filterText == "" {
		bindings = append(bindings, key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "next that needs you")))
	}
	bindings = append(bindings,
		key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
		key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
	)
	return bindings
}

// prompt returns the filter text before the keys in the last row.
func (m *listScreen) prompt() string {
	if !m.filtering {
		return ""
	}
	return "Filter: " + m.filterText + "█"
}

// typing reports whether letters go to the filter.
func (m *listScreen) typing() bool {
	return m.filtering
}

// bodyHeight returns the number of rows in the body.
func (m *listScreen) bodyHeight() int {
	height := m.height
	if height <= 0 {
		height = 24
	}
	return max(height-5, 1)
}

// onDoneHeading reports whether the cursor is on the heading Done.
func (m *listScreen) onDoneHeading() bool {
	return m.cursorID == doneCursorID
}

// doneOpenEffective reports whether Done shows its tasks.
func (m *listScreen) doneOpenEffective() bool {
	return m.doneOpen || m.filterText != ""
}

// cursorInDoneTask reports whether the cursor is on a task of Done.
func (m *listScreen) cursorInDoneTask() bool {
	for _, task := range m.tasks {
		if task.ID == m.cursorID {
			return task.Group == app.GroupDone
		}
	}
	return false
}

// move moves the cursor by a number of rows.
func (m *listScreen) move(delta int) {
	rows := m.cursorables()
	if len(rows) == 0 {
		return
	}
	pos := min(max(m.cursorPos+delta, 0), len(rows)-1)
	m.cursorPos = pos
	m.cursorID = cursorIDForRow(rows[pos])
}

// groups returns the visible groups for the current filter and open state.
func (m *listScreen) groups() []groupView {
	var out []groupView
	for _, group := range groupOrder {
		all := tasksInGroup(m.tasks, group)
		if group == app.GroupDone && !m.doneOpenEffective() {
			if len(all) > 0 {
				out = append(out, groupView{group: group, count: len(all), heading: true})
			}
			continue
		}
		matched := filterTasks(all, m.filterText)
		if len(matched) == 0 {
			continue
		}
		out = append(out, groupView{
			group: group, tasks: matched, count: len(matched),
			open: true, heading: true,
		})
	}
	return out
}

// cursorables returns the tasks and the heading Done in display order.
func (m *listScreen) cursorables() []listRow {
	var rows []listRow
	for _, group := range m.groups() {
		if group.group == app.GroupDone && group.heading {
			rows = append(rows, listRow{heading: true, group: group.group})
		}
		for _, task := range group.tasks {
			rows = append(rows, listRow{task: task})
		}
	}
	return rows
}

// keepCursor keeps the cursor on its task when the rows change.
func (m *listScreen) keepCursor() {
	rows := m.cursorables()
	if len(rows) == 0 {
		m.cursorID = ""
		m.cursorPos = 0
		return
	}
	if pos := cursorIndex(rows, m.cursorID); pos >= 0 {
		m.cursorPos = pos
		return
	}
	if m.cursorInClosedDone(m.cursorID) {
		if pos := cursorIndex(rows, doneCursorID); pos >= 0 {
			m.cursorID = doneCursorID
			m.cursorPos = pos
			return
		}
	}
	pos := clampOffset(m.cursorPos, len(rows)-1)
	m.cursorPos = pos
	m.cursorID = cursorIDForRow(rows[pos])
}

// cursorInClosedDone reports whether a task is in the closed group Done.
func (m *listScreen) cursorInClosedDone(id string) bool {
	if id == "" || id == doneCursorID || m.doneOpenEffective() {
		return false
	}
	for _, task := range m.tasks {
		if task.ID == id {
			return task.Group == app.GroupDone
		}
	}
	return false
}

// cursorIndex returns the position of a cursor ID in the rows, or -1.
func cursorIndex(rows []listRow, id string) int {
	if id == "" {
		return -1
	}
	for i, row := range rows {
		if cursorIDForRow(row) == id {
			return i
		}
	}
	return -1
}

// cursorIDForRow returns the cursor ID of a row.
func cursorIDForRow(row listRow) string {
	if row.heading {
		return doneCursorID
	}
	return row.task.ID
}

// tasksInGroup returns the tasks of a group in their list order.
func tasksInGroup(tasks []app.TaskSummary, group app.TaskGroup) []app.TaskSummary {
	var out []app.TaskSummary
	for _, task := range tasks {
		if task.Group == group {
			out = append(out, task)
		}
	}
	return out
}

// filterTasks returns the tasks that match a filter.
func filterTasks(tasks []app.TaskSummary, filter string) []app.TaskSummary {
	if filter == "" {
		return tasks
	}
	var out []app.TaskSummary
	for _, task := range tasks {
		if matchesFilter(task, filter) {
			out = append(out, task)
		}
	}
	return out
}

// matchesFilter reports whether a task matches the filter by ID or title.
func matchesFilter(task app.TaskSummary, filter string) bool {
	if filter == "" {
		return true
	}
	needle := strings.ToLower(filter)
	return strings.Contains(strings.ToLower(task.ID), needle) ||
		strings.Contains(strings.ToLower(task.Title), needle)
}
