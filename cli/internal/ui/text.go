package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Clean removes escape sequences and control characters, keeps LF and
// changes CRLF to LF and a tab to 4 spaces.
func Clean(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r == '\n' || (r >= 0x20 && r != 0x7f) {
			return r
		}
		return -1
	}, ansi.Strip(s))
}

// WrapLines wraps text at width cells. Width 0 means no wrap.
// It keeps the spaces at the start of a line.
func WrapLines(text string, width int) string {
	if width == 0 {
		return text
	}
	width = max(width, 1)
	return ansi.Wrap(text, width, "")
}

// formatElapsed returns a duration as mm:ss, or h:mm:ss from one hour.
func formatElapsed(d time.Duration) string {
	d = max(d, 0)
	hours := int(d / time.Hour)
	minutes := int(d/time.Minute) % 60
	seconds := int(d/time.Second) % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}

// WrapWords wraps text at spaces. It divides a word only when the word is wider than width.
// It does not use ansi.Wrap, because ansi.Wrap can split AC-7 after the hyphen.
func WrapWords(text string, width int) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if width <= 0 {
		return strings.Split(text, "\n")
	}
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		words := strings.Fields(line)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := ""
		curWidth := 0
		for _, word := range words {
			wordWidth := ansi.StringWidth(word)
			if cur != "" && curWidth+1+wordWidth <= width {
				cur += " " + word
				curWidth += 1 + wordWidth
				continue
			}
			if cur != "" {
				out = append(out, cur)
			}
			if wordWidth <= width {
				cur = word
				curWidth = wordWidth
				continue
			}
			parts := splitLongWord(word, width)
			out = append(out, parts[:len(parts)-1]...)
			cur = parts[len(parts)-1]
			curWidth = ansi.StringWidth(cur)
		}
		if cur != "" {
			out = append(out, cur)
		}
	}
	return out
}

// splitLongWord divides a word into lines of at most width cells.
func splitLongWord(word string, width int) []string {
	parts := strings.Split(ansi.Hardwrap(word, width, false), "\n")
	if len(parts) > 1 && parts[0] == "" {
		parts = parts[1:]
	}
	if len(parts) == 0 {
		return []string{word}
	}
	return parts
}
