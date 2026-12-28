package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// clean removes escape sequences and control characters, keeps LF and
// changes CRLF to LF and a tab to 4 spaces.
func clean(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	s = ansi.Strip(s)
	var b strings.Builder
	for _, r := range s {
		if r == '\n' || (r >= 0x20 && r != 0x7f) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// wrapLines wraps text at width cells. Width 0 means no wrap.
func wrapLines(text string, width int) string {
	if width == 0 {
		return text
	}
	if width < 1 {
		width = 1
	}
	return ansi.Wrap(text, width, "")
}

// formatElapsed returns a duration as mm:ss, or h:mm:ss from one hour.
func formatElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	hours := int(d / time.Hour)
	minutes := int(d/time.Minute) % 60
	seconds := int(d/time.Second) % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}
