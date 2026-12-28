// Package ui holds the styles and the output of pear run.
package ui

import (
	"io"
	"os"
	"strings"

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
type Printer struct {
	out      io.Writer
	errOut   io.Writer
	terminal bool
	size     func() (width, height int, err error)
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
func (p *Printer) Info(lines ...string) error {
	for _, text := range lines {
		text = clean(text)
		if text == "" {
			continue
		}
		for _, line := range splitLines(text) {
			if _, err := io.WriteString(p.out, "  "+line+"\n"); err != nil {
				return err
			}
		}
	}
	return nil
}

// Agent writes agent text to stdout with the agent marker.
func (p *Printer) Agent(text string) error {
	text = clean(text)
	if text == "" {
		return nil
	}
	if p.terminal {
		width, _ := p.dimensions()
		width -= 5
		if width < 1 {
			width = 1
		}
		text = wrapLines(text, width)
	}
	marker := p.colored(colorMagenta, agentMarker)
	for _, line := range splitLines(text) {
		if _, err := io.WriteString(p.out, marker+line+"\n"); err != nil {
			return err
		}
	}
	return nil
}

// NeedsUser writes pear text that needs the user to stdout.
func (p *Printer) NeedsUser(text string) error {
	return p.needsUser(p.out, text)
}

// Stopped writes the stopped message to stderr with the needs-user style.
func (p *Printer) Stopped(text string) error {
	return p.needsUser(p.errOut, text)
}

// needsUser writes text with the needs-user marker.
func (p *Printer) needsUser(w io.Writer, text string) error {
	text = clean(text)
	if text == "" {
		return nil
	}
	marker := p.colored(colorYellow, needsMarker)
	for _, line := range splitLines(text) {
		if _, err := io.WriteString(w, marker+line+"\n"); err != nil {
			return err
		}
	}
	return nil
}

// Failure writes failed pear text to stderr with the failure marker.
func (p *Printer) Failure(text string) error {
	text = clean(text)
	if text == "" {
		return nil
	}
	marker := p.colored(colorRed, failureMarker)
	for _, line := range splitLines(text) {
		if _, err := io.WriteString(p.errOut, marker+line+"\n"); err != nil {
			return err
		}
	}
	return nil
}
