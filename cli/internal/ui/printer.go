// Package ui holds the styles and the output of pear run.
package ui

import (
	"io"
	"os"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"golang.org/x/term"
)

const (
	runMarker     = "● "
	doneMarker    = "✓ "
	failureMarker = "✗ "
	needsMarker   = "▶ "
)

// palette holds the Lip Gloss styles of one printer. Without color, the styles
// keep decoration such as bold and faint but drop every color.
type palette struct {
	cyan    lipgloss.Style
	red     lipgloss.Style
	yellow  lipgloss.Style
	magenta lipgloss.Style

	needsTitle lipgloss.Style
	moreTitle  lipgloss.Style
	warning    lipgloss.Style
	bold       lipgloss.Style
	label      lipgloss.Style
}

func newPalette(color bool) palette {
	p := palette{
		needsTitle: lipgloss.NewStyle().Bold(true).Underline(true).UnderlineSpaces(false),
		moreTitle:  lipgloss.NewStyle().Bold(true),
		warning:    lipgloss.NewStyle().Bold(true),
		bold:       lipgloss.NewStyle().Bold(true),
		label:      lipgloss.NewStyle().Faint(true),
	}
	if color {
		p.cyan = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
		p.red = lipgloss.NewStyle().Foreground(lipgloss.Red)
		p.yellow = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
		p.magenta = lipgloss.NewStyle().Foreground(lipgloss.Magenta)
		p.needsTitle = p.needsTitle.Foreground(lipgloss.Yellow)
		p.moreTitle = p.moreTitle.Foreground(lipgloss.Cyan)
		p.warning = p.warning.Foreground(lipgloss.Yellow)
	}
	return p
}

// Printer writes the output of pear run in terminal or plain mode.
// It remembers its first write error, so a broken terminal stops the loop
// without the caller checking every write.
type Printer struct {
	out      io.Writer
	errOut   io.Writer
	terminal bool
	size     func() (width, height int, err error)
	styles   palette

	mu  sync.Mutex
	err error
}

// write writes text to w and keeps the first write error. It still writes after
// an error, because stderr can work when stdout does not.
func (p *Printer) write(w io.Writer, text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := io.WriteString(w, text); err != nil && p.err == nil {
		p.err = err
	}
}

// Err returns the first write error of the printer, or nil.
func (p *Printer) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

// New returns a printer in terminal mode only when out and errOut are both terminals.
func New(out, errOut io.Writer) *Printer {
	outFile, outOK := out.(*os.File)
	errFile, errOK := errOut.(*os.File)
	if outOK && errOK &&
		term.IsTerminal(int(outFile.Fd())) && term.IsTerminal(int(errFile.Fd())) {
		return NewTerminal(out, errOut, func() (int, int, error) {
			return term.GetSize(int(errFile.Fd()))
		})
	}
	return &Printer{out: out, errOut: errOut}
}

// NewTerminal returns a printer in terminal mode with the given size function.
func NewTerminal(out, errOut io.Writer, size func() (width, height int, err error)) *Printer {
	noColor := os.Getenv("NO_COLOR") != ""
	return &Printer{
		out: out, errOut: errOut, terminal: true, size: size,
		styles: newPalette(!noColor),
	}
}

// dimensions returns the terminal width and height, or 80 columns and 24 rows.
func (p *Printer) dimensions() (int, int) {
	if p.size != nil {
		width, height, err := p.size()
		if err == nil && width > 0 && height > 0 {
			return width, height
		}
	}
	return 80, 24
}

// styled renders text with a style in terminal mode.
func (p *Printer) styled(style lipgloss.Style, text string) string {
	if !p.terminal {
		return text
	}
	return style.Render(text)
}

// styledTitle renders the needs-title style. Lip Gloss leaves bold off spaces
// when it styles underlined text, so the spaces take the same style as the text.
func (p *Printer) styledTitle(text string) string {
	if !p.terminal {
		return text
	}
	const space = "\x00"
	rendered := p.styles.needsTitle.Render(strings.ReplaceAll(text, " ", space))
	return strings.ReplaceAll(rendered, space, " ")
}

// splitLines returns the lines of text and drops the empty line after a final LF.
func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// writeLines writes the lines of text to w with marker before each line.
func (p *Printer) writeLines(w io.Writer, marker, text string) {
	text = clean(text)
	if text == "" {
		return
	}
	for _, line := range splitLines(text) {
		p.write(w, marker+line+"\n")
	}
}

// Info writes pear lines to stdout with a 2-space indent and no marker.
func (p *Printer) Info(lines ...string) {
	for _, text := range lines {
		p.writeLines(p.out, "  ", text)
	}
}

// Agent writes agent text to stdout with the agent marker.
func (p *Printer) Agent(text string) {
	text = clean(text)
	if text == "" {
		return
	}
	if p.terminal {
		width, _ := p.dimensions()
		width = max(width-5, 1)
		text = wrapLines(text, width)
	}
	p.writeLines(p.out, p.styled(p.styles.magenta, agentMarker), text)
}

// Stopped writes the stopped message to stderr with the needs-user style.
func (p *Printer) Stopped(text string) {
	p.needsUser(p.errOut, text)
}

// needsUser writes text with the needs-user marker.
func (p *Printer) needsUser(w io.Writer, text string) {
	p.writeLines(w, p.styled(p.styles.yellow, needsMarker), text)
}

// Failure writes failed pear text to stderr with the failure marker.
func (p *Printer) Failure(text string) {
	p.writeLines(p.errOut, p.styled(p.styles.red, failureMarker), text)
}
