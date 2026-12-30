// Package ui holds the styles and the output of pear run.
package ui

import (
	"io"
	"os"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

const (
	colorCyan    = "\x1b[36m"
	colorRed     = "\x1b[31m"
	colorYellow  = "\x1b[33m"
	colorMagenta = "\x1b[35m"

	styleNeedsTitle = "\x1b[1;4;33m"
	styleMoreTitle  = "\x1b[1;36m"
	styleWarning    = "\x1b[1;33m"
	styleBold       = "\x1b[1m"
	styleLabel      = "\x1b[2m"

	runMarker     = "● "
	doneMarker    = "✓ "
	failureMarker = "✗ "
	needsMarker   = "▶ "
)

// Printer writes the output of pear run in terminal or plain mode.
// It remembers its first write error, so a broken terminal stops the loop
// without the caller checking every write.
type Printer struct {
	out      io.Writer
	errOut   io.Writer
	terminal bool
	size     func() (width, height int, err error)

	mu  sync.Mutex
	err error
}

// write writes text to w and keeps the first write error.
func (p *Printer) write(w io.Writer, text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return
	}
	if _, err := io.WriteString(w, text); err != nil {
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
	return &Printer{out: out, errOut: errOut, terminal: true, size: size}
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

// colored adds color to text in terminal mode.
func (p *Printer) colored(color, text string) string {
	if !p.terminal || color == "" {
		return text
	}
	return color + text + ansi.ResetStyle
}

// splitLines returns the lines of text and drops the empty line after a final LF.
func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// Info writes pear lines to stdout with a 2-space indent and no marker.
func (p *Printer) Info(lines ...string) {
	for _, text := range lines {
		text = clean(text)
		if text == "" {
			continue
		}
		for _, line := range splitLines(text) {
			p.write(p.out, "  "+line+"\n")
		}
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
	marker := p.colored(colorMagenta, agentMarker)
	for _, line := range splitLines(text) {
		p.write(p.out, marker+line+"\n")
	}
}

// Stopped writes the stopped message to stderr with the needs-user style.
func (p *Printer) Stopped(text string) {
	p.needsUser(p.errOut, text)
}

// needsUser writes text with the needs-user marker.
func (p *Printer) needsUser(w io.Writer, text string) {
	text = clean(text)
	if text == "" {
		return
	}
	marker := p.colored(colorYellow, needsMarker)
	for _, line := range splitLines(text) {
		p.write(w, marker+line+"\n")
	}
}

// Failure writes failed pear text to stderr with the failure marker.
func (p *Printer) Failure(text string) {
	text = clean(text)
	if text == "" {
		return
	}
	marker := p.colored(colorRed, failureMarker)
	for _, line := range splitLines(text) {
		p.write(p.errOut, marker+line+"\n")
	}
}
