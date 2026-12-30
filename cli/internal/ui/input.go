package ui

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"
)

var (
	// ErrCancelled is returned when the user cancels the input.
	ErrCancelled = errors.New("input cancelled")
	// ErrInterrupted is returned when the user interrupts the input.
	ErrInterrupted = errors.New("input interrupted")
)

const (
	keyText           = "Enter sends. Shift+Enter adds a line. Ctrl+D cancels."
	keyTextNoTerminal = "Enter sends. Ctrl+D cancels."
)

// inputModel is the Bubble Tea model around the feedback text area.
type inputModel struct {
	p       *Printer
	area    textarea.Model
	keyRows []string
	done    bool
	err     error
}

// newInputModel makes the model of the feedback input.
func newInputModel(p *Printer) inputModel {
	area := textarea.New()
	area.Prompt = "  "
	area.ShowLineNumbers = false
	area.DynamicHeight = true
	area.MaxContentHeight = 10000
	area.SetVirtualCursor(false)
	styles := area.Styles()
	styles.Focused.CursorLine = styles.Focused.Text
	styles.Cursor.Color = nil
	area.SetStyles(styles)
	area.KeyMap.InsertNewline.SetKeys("shift+enter", "alt+enter", "ctrl+enter", "ctrl+j")
	area.Focus()
	m := inputModel{p: p, area: area, err: ErrInterrupted}
	m.resize(p.dimensions())
	return m
}

// resize sets the size of the text area for the terminal size.
func (m *inputModel) resize(width, height int) {
	keyWidth := max(width-3, 1)
	m.keyRows = wrapWords(keyText, keyWidth)
	if len(m.keyRows) < 1 {
		m.keyRows = []string{keyText}
	}
	maxHeight := max(height-1-len(m.keyRows), 1)
	m.area.MaxHeight = maxHeight
	m.area.SetWidth(width)
}

// Init returns nil.
func (m inputModel) Init() tea.Cmd {
	return nil
}

// Update handles one message of the input.
func (m inputModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.done {
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "enter":
			m.err = nil
			m.done = true
			return m, tea.Quit
		case "ctrl+d":
			m.err = ErrCancelled
			m.done = true
			return m, tea.Quit
		case "ctrl+c":
			m.done = true
			return m, tea.Quit
		}
	}
	area, cmd := m.area.Update(msg)
	m.area = area
	return m, cmd
}

// View returns the key text and the text area, or an empty view when the input is done.
func (m inputModel) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	var b strings.Builder
	for _, row := range m.keyRows {
		b.WriteString("  ")
		b.WriteString(m.p.styled(m.p.styles.label, row))
		b.WriteString("\n")
	}
	b.WriteString(m.area.View())
	view := tea.NewView(b.String())
	cursor := m.area.Cursor()
	if cursor != nil {
		cursor.Y += len(m.keyRows)
	}
	view.Cursor = cursor
	return view
}

// runInput runs the input model and returns the text when the user sends it.
func runInput(m inputModel, input io.Reader, options ...tea.ProgramOption) (string, error) {
	opts := []tea.ProgramOption{tea.WithInput(input), tea.WithOutput(m.p.errOut)}
	opts = append(opts, options...)
	final, err := tea.NewProgram(m, opts...).Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) {
			return "", ErrInterrupted
		}
		return "", fmt.Errorf("read the input: %w", err)
	}
	model, ok := final.(inputModel)
	if !ok {
		return "", errors.New("read the input: unexpected model")
	}
	if model.err != nil {
		return "", model.err
	}
	return model.area.Value(), nil
}

// ReadText reads one text from the user in terminal or plain mode.
func (p *Printer) ReadText(in *bufio.Reader, source io.Reader) (string, error) {
	if p.terminal {
		text, ok, err := p.readTerminalText(source)
		if ok {
			return text, err
		}
	}
	p.Info(keyTextNoTerminal)
	if err := p.Err(); err != nil {
		return "", err
	}
	line, err := in.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) {
			return "", ErrCancelled
		}
		return "", fmt.Errorf("read the input: %w", err)
	}
	line = strings.TrimSuffix(line, "\n")
	line = strings.TrimSuffix(line, "\r")
	return line, nil
}

// readTerminalText reads one text in the terminal input area.
// It reports whether the terminal input was used.
func (p *Printer) readTerminalText(source io.Reader) (string, bool, error) {
	file, ok := source.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return "", false, nil
	}
	text, err := runInput(newInputModel(p), source)
	if err != nil {
		return "", true, err
	}
	p.Info(text)
	return text, true, p.Err()
}
