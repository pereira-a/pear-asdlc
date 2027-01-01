package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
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
		m.topScreen().update(msg)
		return m, nil
	case readMsg:
		m.handleRead(msg)
		return m, tea.Tick(time.Second, func(time.Time) tea.Msg {
			return tickMsg{}
		})
	case tickMsg:
		return m, m.readCmd
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		return m, m.topScreen().update(msg)
	}
}

// handleRead updates the tasks and screens from a read result.
func (m *rootModel) handleRead(msg readMsg) {
	m.now = msg.at
	if msg.err != nil {
		m.lastErr = msg.err
		return
	}
	m.lastErr = nil
	m.tasks = msg.tasks
	m.loaded = true
	for _, s := range m.screens {
		s.update(tasksMsg{tasks: msg.tasks, now: msg.at})
	}
}

// handleKey handles one key press of the root model.
func (m *rootModel) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	text := msg.String()
	if text == "ctrl+c" {
		return m, tea.Quit
	}
	if m.dlg != nil {
		if text == keyEsc {
			m.dlg = nil
		}
		return m, nil
	}
	top := m.topScreen()
	if text == "?" && !top.typing() {
		m.dlg = keysDialog()
		return m, nil
	}
	if text == keyEsc && !top.typing() && len(m.screens) > 1 {
		m.screens = m.screens[:len(m.screens)-1]
		return m, nil
	}
	return m, top.update(msg)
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
	lines := make([]string, 0, height)
	lines = append(lines, m.topLine())
	lines = append(lines, strings.Repeat("─", width))
	lines = append(lines, m.errorLine())
	bodyHeight := max(height-5, 0)
	lines = append(lines, m.bodyLines(bodyHeight)...)
	lines = append(lines, strings.Repeat("─", width))
	lines = append(lines, m.lastLine())
	if m.dlg != nil {
		return m.composeDialog(lines)
	}
	return strings.Join(lines, "\n")
}

// topLine returns the first row with the project and the tasks that need you.
func (m *rootModel) topLine() string {
	project := m.project
	leftWidth := 8 + ansi.StringWidth(project)
	count := 0
	for _, task := range m.tasks {
		if task.Group == app.GroupNeedsYou {
			count++
		}
	}
	badge := ""
	if count == 1 {
		badge = "◆ 1 needs you"
	} else if count > 1 {
		badge = fmt.Sprintf("◆ %d need you", count)
	}
	badgeWidth := ansi.StringWidth(badge)
	gap := m.width - 1 - leftWidth - badgeWidth
	if gap < 0 {
		project = truncateCell(project, max(len(project)+gap, 0))
		gap = 0
	}
	var b strings.Builder
	b.WriteString(" ")
	b.WriteString(m.styles.pear.Render("pear"))
	b.WriteString("   ")
	b.WriteString(project)
	if badge != "" {
		b.WriteString(strings.Repeat(" ", gap))
		b.WriteString(m.styles.badge.Render(badge))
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
	top := m.topScreen()
	prompt := top.prompt()
	keys := m.shortHelp(top.keys())
	text := " "
	switch {
	case prompt != "" && keys != "":
		text += prompt + "   " + keys
	case prompt != "":
		text += prompt
	default:
		text += keys
	}
	return ansi.Truncate(text, m.width, "")
}

// shortHelp renders the key bindings with three spaces between them.
func (m *rootModel) shortHelp(bindings []key.Binding) string {
	h := help.New()
	h.ShortSeparator = "   "
	h.Styles = help.Styles{}
	return h.ShortHelpView(bindings)
}

// composeDialog draws the dialog over the frame in the center from row 3.
func (m *rootModel) composeDialog(lines []string) string {
	dialogLines := m.dlg.view(m.width)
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
