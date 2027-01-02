package tui

import (
	"context"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/pereira-a/pear-asdlc/cli/internal/app"
	"github.com/pereira-a/pear-asdlc/cli/internal/worktree"
)

// preparingState is the state text while the worktree is prepared.
const preparingState = "preparing the worktree"

// overviewScreen shows the overview of one task.
type overviewScreen struct {
	styles styles
	ctx    context.Context
	root   string
	id     string
	reader *app.OverviewReader
	read   func(context.Context) (app.Overview, error)

	tasks        []app.TaskSummary
	now          time.Time
	width        int
	height       int
	ov           app.Overview
	hasOv        bool
	lastErr      error
	reading      bool
	cursorID     string
	cursorPos    int
	worktreeOpen bool

	worktreeCounting  bool
	worktreeRecount   bool
	worktreeSize      int64
	worktreeHasSize   bool
	worktreeCountPath string
	worktreeCountedAt time.Time
	worktreeCountGen  int
}

// newOverviewScreen returns the overview screen of one task.
func newOverviewScreen(ctx context.Context, root, id string, st styles) *overviewScreen {
	reader := app.NewOverviewReader(root, id)
	return &overviewScreen{
		styles: st, ctx: ctx, root: root, id: id,
		reader: reader, read: reader.Read,
		width: 80, height: 24,
	}
}

// update handles one message of the overview screen.
func (m *overviewScreen) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.keepCursor()
		return nil
	case tasksMsg:
		m.tasks = msg.tasks
		m.now = msg.now
		return batchCmds(m.startRead(), m.startWorktreeCount())
	case overviewMsg:
		return m.handleOverviewMsg(msg)
	case worktreeSizeMsg:
		return m.handleWorktreeSizeMsg(msg)
	case editorMsg:
		if msg.err != nil {
			return nil
		}
		return m.startRead()
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		return nil
	}
}

// startRead starts one read of the overview when no read is in flight.
func (m *overviewScreen) startRead() tea.Cmd {
	if m.reading || m.read == nil {
		return nil
	}
	m.reading = true
	ctx := m.ctx
	read := m.read
	return func() tea.Msg {
		ov, err := read(ctx)
		return overviewMsg{owner: m, ov: ov, err: err}
	}
}

// handleKey handles one key press of the overview.
func (m *overviewScreen) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "up", "k":
		m.move(-1)
	case keyDown, "j":
		m.move(1)
	case keyPgUp:
		m.move(-m.bodyHeight())
	case keyPgDown:
		m.move(m.bodyHeight())
	case keyEnter, keyRight, "l":
		row := m.currentRow()
		switch row.enter {
		case actionLink:
			return openLink(m.ctx, m.ov.Link)
		case actionSpec:
			return m.openSpec()
		case actionWorktree:
			if msg.String() == keyEnter {
				m.worktreeOpen = !m.worktreeOpen
			} else {
				m.worktreeOpen = true
			}
			m.keepCursor()
			return nil
		default:
			return noticeCmd("There is nothing to open here yet.")
		}
	case keyLeft:
		row := m.currentRow()
		if row.id == idWorktree || row.id == idWorktreeFolder {
			if m.worktreeOpen {
				m.worktreeOpen = false
				m.cursorID = idWorktree
				m.keepCursor()
			}
			return nil
		}
	case "o":
		row := m.currentRow()
		switch row.open {
		case actionSpec:
			if m.ov.Spec.Path == "" {
				return m.openSpec()
			}
			return openFile(m.ctx, m.ov.Spec.Path)
		case actionWorktree:
			return openFile(m.ctx, m.ov.Worktree.Path)
		case "broken":
			return openFile(m.ctx, m.brokenPath())
		default:
			return noticeCmd("There is no file to open here.")
		}
	case "w":
		task, notice := nextTask(m.tasks, m.id, false)
		if notice != "" {
			return noticeCmd(notice)
		}
		return openTaskCmd(task.ID)
	case "q", "/":
		return noticeCmd("This key works only in the task list.")
	}
	return nil
}

// handleOverviewMsg applies a read result and starts a size count when needed.
func (m *overviewScreen) handleOverviewMsg(msg overviewMsg) tea.Cmd {
	if msg.owner != m {
		return nil
	}
	m.reading = false
	if msg.err != nil {
		m.lastErr = msg.err
		return nil
	}
	m.lastErr = nil
	oldPath := m.ov.Worktree.Path
	wasPreparing := m.ov.State == preparingState
	m.ov = msg.ov
	m.hasOv = true
	if msg.ov.Worktree.Path == "" {
		m.worktreeOpen = false
	}
	if msg.ov.Worktree.Path != oldPath && msg.ov.Worktree.Path != m.worktreeCountPath {
		m.worktreeHasSize = false
		m.worktreeCountedAt = time.Time{}
	}
	if wasPreparing && msg.ov.State != preparingState && msg.ov.Worktree.Path != "" {
		m.worktreeCountGen++
		m.worktreeHasSize = false
		m.worktreeCountedAt = time.Time{}
		m.worktreeCountPath = ""
		m.worktreeRecount = m.worktreeCounting
	}
	m.keepCursor()
	return m.startWorktreeCount()
}

// handleWorktreeSizeMsg applies a size count and ignores a stale one.
func (m *overviewScreen) handleWorktreeSizeMsg(msg worktreeSizeMsg) tea.Cmd {
	if msg.owner != m {
		return nil
	}
	if msg.gen != m.worktreeCountGen {
		m.worktreeCounting = false
		if m.worktreeRecount {
			m.worktreeRecount = false
			return m.startWorktreeCount()
		}
		return nil
	}
	m.worktreeCounting = false
	m.worktreeCountedAt = time.Now()
	if msg.err != nil {
		return nil
	}
	if msg.path == m.ov.Worktree.Path {
		m.worktreeSize = msg.size
		m.worktreeHasSize = true
	}
	return nil
}

// worktreeSizeMsg carries the result of one count of the worktree size.
type worktreeSizeMsg struct {
	owner *overviewScreen
	path  string
	gen   int
	size  int64
	err   error
}

// startWorktreeCount starts a count of the worktree size when there is a
// folder, no count is running, and the last count is missing or a minute old.
func (m *overviewScreen) startWorktreeCount() tea.Cmd {
	path := m.ov.Worktree.Path
	if path == "" || m.worktreeCounting {
		return nil
	}
	if m.worktreeCountPath == path && !m.worktreeCountedAt.IsZero() && time.Since(m.worktreeCountedAt) < time.Minute {
		return nil
	}
	m.worktreeCounting = true
	m.worktreeRecount = false
	m.worktreeCountPath = path
	gen := m.worktreeCountGen
	return func() tea.Msg {
		size, err := worktree.Size(path)
		return worktreeSizeMsg{owner: m, path: path, gen: gen, size: size, err: err}
	}
}

// openSpec opens the spec screen, or says why there is no spec file.
func (m *overviewScreen) openSpec() tea.Cmd {
	if m.ov.Spec.Path == "" {
		if m.ov.Spec.Problem != "" {
			return noticeCmd(m.ov.Spec.Problem)
		}
		return noticeCmd("There is no file to open here.")
	}
	return openSpecCmd(m.id, m.ov)
}

// brokenPath returns the path of the file that pear cannot read.
func (m *overviewScreen) brokenPath() string {
	return strings.Join([]string{m.root, ".agents", "work", m.id, m.ov.Broken}, string('/'))
}

// move moves the cursor by a number of rows.
func (m *overviewScreen) move(delta int) {
	rows := m.rows()
	if len(rows) == 0 {
		return
	}
	pos := min(max(m.cursorPos+delta, 0), len(rows)-1)
	m.cursorPos = pos
	m.cursorID = rows[pos].id
}

// keepCursor keeps the cursor on its row after a new result.
func (m *overviewScreen) keepCursor() {
	rows := m.rows()
	if len(rows) == 0 {
		m.cursorID = ""
		m.cursorPos = 0
		return
	}
	for i, row := range rows {
		if row.id == m.cursorID {
			m.cursorPos = i
			return
		}
	}
	pos := min(max(m.cursorPos, 0), len(rows)-1)
	m.cursorPos = pos
	m.cursorID = rows[pos].id
}

// currentRow returns the row of the cursor.
func (m *overviewScreen) currentRow() ovRow {
	rows := m.rows()
	if len(rows) == 0 {
		return ovRow{}
	}
	pos := min(max(m.cursorPos, 0), len(rows)-1)
	return rows[pos]
}

// rows returns the cursorable rows of the overview.
func (m *overviewScreen) rows() []ovRow {
	_, rows := m.buildRows(m.contentWidth())
	return rows
}

// contentWidth returns the width of the content part of the body.
func (m *overviewScreen) contentWidth() int {
	if m.width >= 110 {
		return max(m.width-27, 1)
	}
	return max(m.width, 1)
}

// header returns the first lines of the overview.
func (m *overviewScreen) header(width int) header {
	id := m.ov.ID
	if id == "" {
		id = m.id
	}
	h := header{task: cleanText(id)}
	if width >= 110 {
		h.gap = strings.Repeat(" ", 26) + "│"
		return h
	}
	h.title = cleanText(m.ov.Title)
	h.phases = m.phaseLine()
	return h
}

// phaseLine returns the one-line sidebar of the header.
func (m *overviewScreen) phaseLine() string {
	if m.ov.Broken != "" || len(m.ov.Phases) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(" 0 task  ")
	for i, phase := range m.ov.Phases {
		if i > 0 {
			b.WriteString(" ")
		}
		state := displayState(m.ov.Gate, phase.Phase, phase.State)
		symbol, symbolStyle := m.styles.symbolFor(state)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(symbolStyle.Render(symbol))
		b.WriteString(cleanText(string(phase.Phase)))
	}
	return b.String()
}

// keys returns the key bindings of the last row.
func (m *overviewScreen) keys() []key.Binding {
	bindings := []key.Binding{
		key.NewBinding(key.WithKeys("up", "k", "down", "j"), key.WithHelp("↑↓", "move")),
	}
	row := m.currentRow()
	if row.enter != "" {
		bindings = append(bindings, key.NewBinding(key.WithKeys(keyEnter, keyRight, "l"), key.WithHelp("enter", "open")))
	}
	if row.open != "" {
		bindings = append(bindings, key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "editor")))
	}
	bindings = append(bindings,
		key.NewBinding(key.WithKeys(keyEsc), key.WithHelp(keyEsc, "tasks")),
		key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "next that needs you")),
		key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
	)
	return bindings
}

// prompt returns an empty prompt.
func (m *overviewScreen) prompt() string { return "" }

// typing reports that the overview has no text input.
func (m *overviewScreen) typing() bool { return false }

// bodyHeight returns the number of rows in the body.
func (m *overviewScreen) bodyHeight() int {
	height := max(m.height, 16)
	if m.header(m.width).phases != "" {
		return max(height-6, 1)
	}
	return max(height-5, 1)
}
