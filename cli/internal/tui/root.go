package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
	"github.com/pereira-a/pear-asdlc/cli/internal/ui"
)

// readMsg carries the result of one read of the task list.
type readMsg struct {
	tasks []app.TaskSummary
	err   error
	at    time.Time
}

// tickMsg starts the next read one second after the last result.
type tickMsg struct{}

// rootModel is the root Bubble Tea model of the task list.
type rootModel struct {
	ctx     context.Context
	root    string
	project string
	list    *app.TaskList
	styles  styles
	readCmd tea.Cmd

	width  int
	height int
	tasks  []app.TaskSummary
	now    time.Time
	loaded bool

	screens []screen
	dlg     *dialog
	lastErr error
	notice  string
}

// newRoot returns the root model with the list screen on its stack.
func newRoot(ctx context.Context, root string, list *app.TaskList, st styles) *rootModel {
	m := &rootModel{
		ctx:     ctx,
		root:    root,
		project: filepath.Base(filepath.Clean(root)),
		list:    list,
		styles:  st,
		width:   80,
		height:  24,
	}
	m.screens = []screen{newListScreen(st)}
	m.readCmd = m.read
	return m
}

// read reads the task list from disk for the read command.
func (m *rootModel) read() tea.Msg {
	tasks, err := m.list.Read(m.ctx)
	return readMsg{tasks: tasks, err: err, at: time.Now()}
}

// Init starts the first read of the task list.
func (m *rootModel) Init() tea.Cmd {
	return m.readCmd
}

// Update handles one message of the root model.
func (m *rootModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, m.broadcast(msg)
	case readMsg:
		cmd := m.handleRead(msg)
		tick := tea.Tick(time.Second, func(time.Time) tea.Msg {
			return tickMsg{}
		})
		return m, batchCmds(tick, cmd)
	case tickMsg:
		return m, m.readCmd
	case tasksMsg:
		return m, m.broadcast(msg)
	case noticeMsg:
		m.notice = msg.text
		return m, nil
	case openTaskMsg:
		return m, m.openTask(msg.id)
	case openPhaseMsg:
		return m, m.openPhase(msg)
	case dialogMsg:
		m.dlg = msg.dialog
		return m, nil
	case openSpecMsg:
		return m, m.openSpec(msg)
	case overviewMsg:
		return m, m.broadcast(msg)
	case editorMsg:
		if msg.err != nil {
			m.notice = msg.err.Error()
		}
		return m, m.broadcast(msg)
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		return m, m.topScreen().update(msg)
	}
}

// openTask opens the overview of one task on top of the task list.
func (m *rootModel) openTask(id string) tea.Cmd {
	m.screens = m.screens[:1]
	s := newOverviewScreen(m.ctx, m.root, id, m.styles)
	m.screens = append(m.screens, s)
	size := s.update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	tasks := s.update(tasksMsg{tasks: m.tasks, now: m.now})
	return batchCmds(size, tasks)
}

// openPhase puts the phase screen of the current task on the stack.
func (m *rootModel) openPhase(msg openPhaseMsg) tea.Cmd {
	var overview *overviewScreen
	for _, entry := range slices.Backward(m.screens) {
		if ov, ok := entry.(*overviewScreen); ok {
			overview = ov
			break
		}
	}
	if overview == nil {
		return noticeCmd("Open a task first.")
	}
	found := false
	var page app.PhasePage
	for _, p := range overview.ov.Pages {
		if p.Phase == msg.phase {
			page = p
			found = true
			break
		}
	}
	if !found || (!page.Exists && page.Problem == "") {
		return noticeCmd(string(msg.phase) + " has not started yet.")
	}
	phase := overview.phaseScreen(msg.phase)
	size := phase.update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	if msg.allNeeds {
		phase.openNeeds()
	}
	if msg.key != "" {
		phase.focusNodeKey(msg.key)
	} else if msg.item != "" {
		phase.focusItem(msg.item)
	}
	list := m.screens[0]
	m.screens = []screen{list, overview, phase}
	return size
}

// openSpec puts the spec screen of one task on the stack.
func (m *rootModel) openSpec(msg openSpecMsg) tea.Cmd {
	s := newSpecScreen(m.ctx, m.root, msg.id, m.styles)
	m.screens = append(m.screens, s)
	size := s.update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	s.overview.tasks = m.tasks
	s.overview.now = m.now
	if msg.ov.ID != "" {
		s.overview.update(overviewMsg{owner: s.overview, ov: msg.ov})
		s.refresh()
	}
	tasks := s.update(tasksMsg{tasks: m.tasks, now: m.now})
	return batchCmds(size, tasks)
}

// handleRead updates the tasks and screens from a read result.
func (m *rootModel) handleRead(msg readMsg) tea.Cmd {
	m.now = msg.at
	if msg.err != nil {
		m.lastErr = msg.err
		return nil
	}
	m.lastErr = nil
	m.tasks = msg.tasks
	m.loaded = true
	return m.broadcast(tasksMsg{tasks: msg.tasks, now: msg.at})
}

// broadcast gives a message to every screen and batches their commands.
func (m *rootModel) broadcast(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(m.screens))
	for _, s := range m.screens {
		cmds = append(cmds, s.update(msg))
	}
	return batchCmds(cmds...)
}

// batchCmds returns nil for no commands, the command itself for one, and a batch for more.
func batchCmds(cmds ...tea.Cmd) tea.Cmd {
	var list []tea.Cmd
	for _, cmd := range cmds {
		if cmd != nil {
			list = append(list, cmd)
		}
	}
	switch len(list) {
	case 0:
		return nil
	case 1:
		return list[0]
	default:
		return tea.Batch(list...)
	}
}

// handleKey handles one key press of the root model.
func (m *rootModel) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	text := msg.String()
	if text == "ctrl+c" {
		return m, tea.Quit
	}
	m.notice = ""
	if m.dlg != nil {
		return m, m.handleDialogKey(text)
	}
	top := m.topScreen()
	if text == "?" && !top.typing() {
		m.dlg = keysDialog()
		return m, nil
	}
	if text == keyEsc && !top.typing() && len(m.screens) > 1 {
		m.handleBack(top)
		return m, nil
	}
	if cmd, ok := m.navKey(text, top); ok {
		return m, cmd
	}
	return m, top.update(msg)
}

// handleDialogKey handles one key while a dialog is open.
func (m *rootModel) handleDialogKey(text string) tea.Cmd {
	if text == keyEsc {
		m.dlg = nil
		return nil
	}
	if m.dlg.onEnter == nil {
		return nil
	}
	switch text {
	case "up", "k":
		m.dlg.move(-1, m.height)
	case keyDown, "j":
		m.dlg.move(1, m.height)
	case keyPgUp:
		m.dlg.move(-max(m.height-4, 1), m.height)
	case keyPgDown:
		m.dlg.move(max(m.height-4, 1), m.height)
	case keyEnter:
		index := m.dlg.cursor
		enter := m.dlg.onEnter
		m.dlg = nil
		return enter(index)
	}
	return nil
}

// handleBack gives the top screen a chance to handle esc first, or removes it.
func (m *rootModel) handleBack(top screen) {
	if back, ok := top.(interface{ handleBack() (bool, screen) }); ok {
		if handled, next := back.handleBack(); handled {
			if next != nil {
				m.screens[len(m.screens)-1] = next
			}
			return
		}
	}
	m.screens = m.screens[:len(m.screens)-1]
}

// navKey handles the keys 0 to 6 for the task screens.
func (m *rootModel) navKey(text string, top screen) (tea.Cmd, bool) {
	if top.typing() || len(text) != 1 || text[0] < '0' || text[0] > '6' {
		return nil, false
	}
	switch s := top.(type) {
	case *listScreen:
		return noticeCmd("Open a task first."), true
	case *overviewScreen:
		s.trail = nil
		if text == "0" {
			return nil, true
		}
		return openPhaseCmd(phaseForDigit(text), ""), true
	case *phaseScreen:
		s.overview.trail = nil
		if text == "0" {
			m.screens = m.screens[:len(m.screens)-1]
			return nil, true
		}
		return openPhaseCmd(phaseForDigit(text), ""), true
	}
	return nil, false
}

// phaseForDigit returns the phase of a digit from 1 to 6.
func phaseForDigit(text string) artifact.Phase {
	n := int(text[0] - '0')
	return artifact.Phases()[n-1]
}

// View renders the whole frame of the task list.
func (m *rootModel) View() tea.View {
	content := m.render()
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

// render returns the screen content of the root model.
func (m *rootModel) render() string {
	width, height := m.width, m.height
	if width < 60 || height < 16 {
		return "Make the window larger. pear needs 60 by 16."
	}
	h := m.topScreen().header(width)
	lines := make([]string, 0, height)
	lines = append(lines, m.topLine(h))
	if h.phases != "" {
		lines = append(lines, ansi.Truncate(h.phases, width, ""))
	}
	lines = append(lines, strings.Repeat("─", width))
	gap := ansi.Truncate(h.gap, width, "")
	if m.lastErr != nil {
		gap = m.errorLine()
	}
	lines = append(lines, gap)
	bodyHeight := max(height-5, 0)
	if h.phases != "" {
		bodyHeight = max(height-6, 0)
	}
	lines = append(lines, m.bodyLines(bodyHeight)...)
	lines = append(lines, strings.Repeat("─", width))
	lines = append(lines, m.lastLine())
	if m.dlg != nil {
		return m.composeDialog(lines)
	}
	return strings.Join(lines, "\n")
}

// topBadge is one count in the top line.
type topBadge struct {
	text  string
	style lipgloss.Style
}

// badges returns the counts in the top line, in display order.
func (m *rootModel) badges() []topBadge {
	counts := map[app.TaskGroup]int{}
	for _, task := range m.tasks {
		counts[task.Group]++
	}
	var out []topBadge
	if n := counts[app.GroupNeedsYou]; n > 0 {
		text := fmt.Sprintf("◆ %d need you", n)
		if n == 1 {
			text = "◆ 1 needs you"
		}
		out = append(out, topBadge{text: text, style: m.styles.badge})
	}
	if n := counts[app.GroupRunning]; n > 0 {
		out = append(out, topBadge{text: fmt.Sprintf("● %d running", n), style: m.styles.badgeCyan})
	}
	if n := counts[app.GroupFailed]; n > 0 {
		out = append(out, topBadge{text: fmt.Sprintf("✗ %d failed", n), style: m.styles.badgeRed})
	}
	return out
}

// badgesWidth returns the width of the badges with their separators.
func badgesWidth(badges []topBadge) int {
	width := 0
	for i, badge := range badges {
		if i > 0 {
			width += 2
		}
		width += ansi.StringWidth(badge.text)
	}
	return width
}

// renderBadges returns the styled badges separated by two spaces.
func renderBadges(badges []topBadge) string {
	parts := make([]string, 0, len(badges))
	for _, badge := range badges {
		parts = append(parts, badge.style.Render(badge.text))
	}
	return strings.Join(parts, "  ")
}

// topLine returns the first row from the screen header.
func (m *rootModel) topLine(h header) string {
	badges := m.badges()
	reserve := 0
	if len(badges) > 0 {
		reserve = 2
	}
	if h.file != "" {
		var b strings.Builder
		b.WriteString(" ")
		b.WriteString(m.styles.pear.Render("pear"))
		b.WriteString(threeSpaces)
		if h.task != "" {
			b.WriteString(m.styles.id.Render(h.task))
			b.WriteString(" › ")
		}
		b.WriteString(h.file)
		left := b.String()
		width := badgesWidth(badges)
		if width == 0 {
			return ansi.Truncate(left, m.width, "")
		}
		maxLeft := max(m.width-1-width, 1)
		left = ansi.Truncate(left, max(maxLeft-reserve, 1), "")
		gap := max(maxLeft-ansi.StringWidth(left), 0)
		return left + strings.Repeat(" ", gap) + renderBadges(badges)
	}
	project := m.project
	badgeWidth := badgesWidth(badges)
	maxLeft := m.width - 1 - badgeWidth
	leftLimit := maxLeft - reserve
	task := h.task
	taskWidth := 0
	if task != "" {
		taskWidth = 3 + ansi.StringWidth(task)
	}
	phaseWidth := 0
	if h.phase != "" {
		phaseWidth = 3 + ansi.StringWidth(h.phase)
	}
	prefixWidth := 8 + ansi.StringWidth(project) + taskWidth + phaseWidth
	title := h.title
	if title != "" {
		space := leftLimit - prefixWidth
		if space <= 2 {
			title = ""
		} else {
			title = truncateCell(title, space-2)
		}
	}
	titleWidth := 0
	if title != "" {
		titleWidth = 2 + ansi.StringWidth(title)
	}
	if prefixWidth+titleWidth > leftLimit {
		available := leftLimit - titleWidth - 8 - taskWidth - phaseWidth
		project = truncateCell(project, max(available, 0))
		prefixWidth = 8 + ansi.StringWidth(project) + taskWidth + phaseWidth
	}
	if prefixWidth+titleWidth > leftLimit && task != "" {
		available := leftLimit - titleWidth - 8 - ansi.StringWidth(project) - phaseWidth - 3
		task = truncateCell(task, max(available, 0))
		taskWidth = 3 + ansi.StringWidth(task)
		prefixWidth = 8 + ansi.StringWidth(project) + taskWidth + phaseWidth
	}
	var b strings.Builder
	b.WriteString(" ")
	b.WriteString(m.styles.pear.Render("pear"))
	b.WriteString(threeSpaces)
	b.WriteString(project)
	if task != "" {
		b.WriteString(" › ")
		b.WriteString(m.styles.id.Render(task))
	}
	if h.phase != "" {
		b.WriteString(" › ")
		b.WriteString(cleanText(h.phase))
	}
	if title != "" {
		b.WriteString("  ")
		b.WriteString(m.styles.needFaint.Render(title))
	}
	if len(badges) > 0 {
		gap := max(leftLimit-prefixWidth-titleWidth, 0) + reserve
		b.WriteString(strings.Repeat(" ", gap))
		b.WriteString(renderBadges(badges))
	}
	return b.String()
}

// errorLine returns the third row with the error of the last read, or empty.
func (m *rootModel) errorLine() string {
	if m.lastErr == nil {
		return ""
	}
	text := strings.ReplaceAll(ui.Clean(m.lastErr.Error()), "\n", " ")
	line := truncateCell(" ✗ "+text, m.width)
	return m.styles.errorStyle.Render(line)
}

// bodyLines returns the body rows of the top screen.
func (m *rootModel) bodyLines(height int) []string {
	if height <= 0 {
		return nil
	}
	lines := make([]string, 0, height)
	text := m.topScreen().view(m.width, height)
	if text != "" {
		for line := range strings.SplitSeq(text, "\n") {
			lines = append(lines, ansi.Truncate(line, m.width, ""))
			if len(lines) == height {
				break
			}
		}
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines
}

// lastLine returns the last row with the prompt and the keys.
func (m *rootModel) lastLine() string {
	if m.notice != "" {
		return ansi.Truncate(" "+m.notice, m.width, "")
	}
	top := m.topScreen()
	prompt := top.prompt()
	keys := m.shortHelp(top.keys())
	text := " "
	switch {
	case prompt != "" && keys != "":
		text += prompt + threeSpaces + keys
	case prompt != "":
		text += prompt
	default:
		text += keys
	}
	return ansi.Truncate(text, m.width, "…")
}

// shortHelp renders the key bindings with three spaces between them.
func (m *rootModel) shortHelp(bindings []key.Binding) string {
	h := help.New()
	h.ShortSeparator = threeSpaces
	h.Styles = help.Styles{}
	return h.ShortHelpView(bindings)
}

// composeDialog draws the dialog over the frame in the center from row 3.
func (m *rootModel) composeDialog(lines []string) string {
	dialogLines := m.dlg.view(m.width, m.height)
	dialogWidth := m.dlg.width(m.width)
	padded := make([]string, len(lines))
	for i, line := range lines {
		if pad := m.width - ansi.StringWidth(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		padded[i] = line
	}
	x := max((m.width-dialogWidth)/2, 0)
	comp := lipgloss.NewCompositor(
		lipgloss.NewLayer(strings.Join(padded, "\n")),
		lipgloss.NewLayer(strings.Join(dialogLines, "\n")).X(x).Y(2),
	)
	return comp.Render()
}

// topScreen returns the screen on top of the stack.
func (m *rootModel) topScreen() screen {
	return m.screens[len(m.screens)-1]
}
