package ui

import (
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
)

// Phase shows the live area of one running phase.
type Phase struct {
	p     *Printer
	name  string
	model string
	note  string
	start time.Time

	mu        sync.Mutex
	recent    recent
	stopped   bool
	elapsed   time.Duration
	stopCh    chan struct{}
	doneCh    chan struct{}
	lastFrame []string
	lastWidth int
	hasFrame  bool
}

// StartPhase starts the display of one phase.
func (p *Printer) StartPhase(name, model, note string) (*Phase, error) {
	name = clean(name)
	model = clean(model)
	note = clean(note)
	ph := &Phase{
		p:     p,
		name:  name,
		model: model,
		note:  note,
		start: time.Now(),
	}
	if !p.terminal {
		line := runMarker + name + "  running  " + model
		if note != "" {
			line += "  " + note
		}
		if _, err := io.WriteString(p.errOut, line+"\n"); err != nil {
			return nil, err
		}
		return ph, nil
	}
	ph.stopCh = make(chan struct{})
	ph.doneCh = make(chan struct{})
	ph.paint()
	go ph.loop()
	return ph, nil
}

// loop paints every 100 ms while the frame, the elapsed time or the width changed.
func (ph *Phase) loop() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer func() {
		ticker.Stop()
		close(ph.doneCh)
	}()
	for {
		select {
		case <-ph.stopCh:
			return
		case <-ticker.C:
			ph.paint()
		}
	}
}

// Activity adds one activity to the live area or to the lines kept for a failure.
func (ph *Phase) Activity(a activity.Activity) {
	a.Text = clean(a.Text)
	a.Tool = clean(a.Tool)
	a.Target = clean(a.Target)
	ph.mu.Lock()
	defer ph.mu.Unlock()
	if ph.stopped {
		return
	}
	ph.recent.add(a)
}

// Stop ends the live area and fixes the elapsed time. A second call does nothing.
func (ph *Phase) Stop() {
	ph.mu.Lock()
	if ph.stopped {
		ph.mu.Unlock()
		return
	}
	ph.stopped = true
	ph.elapsed = time.Since(ph.start)
	ph.mu.Unlock()
	if !ph.p.terminal {
		return
	}
	close(ph.stopCh)
	<-ph.doneCh
	ph.mu.Lock()
	defer ph.mu.Unlock()
	if !ph.hasFrame {
		return
	}
	width, _ := ph.p.dimensions()
	_, _ = io.WriteString(ph.p.errOut, eraseSequence(ph.lastFrame, width))
	ph.lastFrame = nil
	ph.hasFrame = false
}

// paint draws the live area when its frame or the terminal width changed.
func (ph *Phase) paint() {
	ph.mu.Lock()
	if ph.stopped {
		ph.mu.Unlock()
		return
	}
	now := time.Now()
	width, height := ph.p.dimensions()
	frame := ph.frameLocked(now, width, height)
	if ph.hasFrame && width == ph.lastWidth && slices.Equal(frame, ph.lastFrame) {
		ph.mu.Unlock()
		return
	}
	var b strings.Builder
	if ph.hasFrame {
		b.WriteString(eraseSequence(ph.lastFrame, width))
	}
	for _, line := range frame {
		b.WriteString(ph.colorFrameLine(line))
		b.WriteByte('\n')
	}
	ph.lastFrame = frame
	ph.lastWidth = width
	ph.hasFrame = true
	ph.mu.Unlock()
	_, _ = io.WriteString(ph.p.errOut, b.String())
}

// frameLocked returns the lines of one frame, without color.
func (ph *Phase) frameLocked(now time.Time, width, height int) []string {
	header := runMarker + ph.name + "  running  " + formatElapsed(now.Sub(ph.start)) + "  " + ph.model
	if ph.note != "" {
		header += "  " + ph.note
	}
	limit := height - 2
	if limit < 0 {
		limit = 0
	}
	if limit > 10 {
		limit = 10
	}
	rowWidth := width - 1
	if rowWidth < 0 {
		rowWidth = 0
	}
	frame := make([]string, 0, 1+limit)
	frame = append(frame, header)
	frame = append(frame, ph.recent.rows(rowWidth, limit)...)
	truncate := width - 1
	if truncate < 0 {
		truncate = 0
	}
	for i, line := range frame {
		frame[i] = ansi.Truncate(line, truncate, "")
	}
	return frame
}

// colorFrameLine adds color to a frame line in terminal mode.
func (ph *Phase) colorFrameLine(line string) string {
	if !ph.p.terminal {
		return line
	}
	switch {
	case strings.HasPrefix(line, runMarker):
		return ph.p.colored(colorCyan, runMarker) + strings.TrimPrefix(line, runMarker)
	case strings.HasPrefix(line, statusMarker):
		return ph.p.colored(colorCyan, statusMarker) + strings.TrimPrefix(line, statusMarker)
	case strings.HasPrefix(line, agentMarker):
		rest := strings.TrimPrefix(line, agentMarker)
		marker := ph.p.colored(colorMagenta, agentMarker)
		if strings.HasPrefix(rest, failureMarker) {
			return marker + ph.p.colored(colorRed, failureMarker) + strings.TrimPrefix(rest, failureMarker)
		}
		return marker + rest
	case strings.HasPrefix(line, failureMarker):
		return ph.p.colored(colorRed, failureMarker) + strings.TrimPrefix(line, failureMarker)
	default:
		return line
	}
}

// eraseSequence returns the sequences that erase the last frame at width.
func eraseSequence(frame []string, width int) string {
	if width <= 0 {
		width = 1
	}
	n := 0
	for _, line := range frame {
		w := ansi.StringWidth(line)
		rows := (w + width - 1) / width
		if rows < 1 {
			rows = 1
		}
		n += rows
	}
	return "\r" + ansi.CursorUp(n) + ansi.EraseScreenBelow
}

// Done erases the live area, prints the result to stderr and the message to stdout.
func (ph *Phase) Done(message string) error {
	ph.Stop()
	ph.mu.Lock()
	elapsed := ph.elapsed
	ph.mu.Unlock()
	line := doneMarker + ph.name + "  done  " + formatElapsed(elapsed)
	if ph.note != "" {
		line += "  " + ph.note
	}
	result := line
	if ph.p.terminal {
		result = ph.p.colored(colorCyan, doneMarker) + strings.TrimPrefix(line, doneMarker)
	}
	if _, err := io.WriteString(ph.p.errOut, result+"\n"); err != nil {
		return err
	}
	return ph.p.Agent(message)
}

// Fail erases the live area, prints the failure to stderr and the message to stdout.
func (ph *Phase) Fail(reason, logPath, message string) error {
	ph.Stop()
	reason = clean(reason)
	logPath = clean(logPath)
	ph.mu.Lock()
	elapsed := ph.elapsed
	ph.mu.Unlock()
	line := failureMarker + ph.name + "  failed  " + formatElapsed(elapsed)
	if ph.note != "" {
		line += "  " + ph.note
	}
	result := line
	if ph.p.terminal {
		result = ph.p.colored(colorRed, failureMarker) + strings.TrimPrefix(line, failureMarker)
	}
	if _, err := io.WriteString(ph.p.errOut, result+"\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(ph.p.errOut, "  Reason: "+reason+"\n"); err != nil {
		return err
	}
	ph.mu.Lock()
	rows := ph.recent.rows(0, 10)
	ph.mu.Unlock()
	if len(rows) > 0 {
		if _, err := io.WriteString(ph.p.errOut, "  Last activity:\n"); err != nil {
			return err
		}
		for _, row := range rows {
			if _, err := io.WriteString(ph.p.errOut, ph.colorFrameLine(row)+"\n"); err != nil {
				return err
			}
		}
	}
	if logPath != "" {
		if _, err := io.WriteString(ph.p.errOut, "  Log: "+logPath+"\n"); err != nil {
			return err
		}
	}
	return ph.p.Agent(message)
}
