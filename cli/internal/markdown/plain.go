package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Plain returns text without inline Markdown characters.
func Plain(text string) string {
	return plainInline(text)
}

// plainInline removes inline Markdown markers from text.
func plainInline(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch s[i] {
		case '`':
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			run := j - i
			closeAt := findBacktickRun(s, j, run)
			if closeAt < 0 {
				b.WriteString(s[i:j])
				i = j
				continue
			}
			b.WriteString(s[j:closeAt])
			i = closeAt + run
		case '\\':
			if i+1 < len(s) {
				r, size := utf8.DecodeRuneInString(s[i+1:])
				if unicode.IsPunct(r) {
					b.WriteRune(r)
					i += 1 + size
					continue
				}
			}
			b.WriteByte(s[i])
			i++
		case '[':
			label, url, end, ok := parseLink(s, i)
			if !ok {
				b.WriteByte(s[i])
				i++
				continue
			}
			text := plainInline(label)
			if label == url {
				b.WriteString(text)
			} else {
				b.WriteString(text)
				b.WriteString(" (")
				b.WriteString(url)
				b.WriteByte(')')
			}
			i = end
		case '<':
			if strings.HasPrefix(s[i:], "<br>") {
				b.WriteByte(' ')
				i += len("<br>")
				continue
			}
			if end := strings.IndexByte(s[i:], '>'); end > 1 {
				inner := s[i+1 : i+end]
				if strings.HasPrefix(inner, "http://") || strings.HasPrefix(inner, "https://") {
					b.WriteString(inner)
					i += end + 1
					continue
				}
			}
			b.WriteByte(s[i])
			i++
		case '*', '_', '~':
			marker, length := emphasisMarker(s, i)
			if marker == "" {
				b.WriteByte(s[i])
				i++
				continue
			}
			if !canOpen(s, i, length) {
				b.WriteString(marker)
				i += length
				continue
			}
			closeAt := findClose(s, i+length, marker)
			if closeAt < 0 {
				b.WriteString(marker)
				i += length
				continue
			}
			b.WriteString(plainInline(s[i+length : closeAt]))
			i = closeAt + length
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

// findBacktickRun returns the index of the next run of exactly n backticks.
func findBacktickRun(s string, start, n int) int {
	for i := start; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] == '`' {
			j++
		}
		if j-i == n {
			return i
		}
		i = j
	}
	return -1
}

// parseLink parses [label](url) at s[start].
func parseLink(s string, start int) (label, url string, end int, ok bool) {
	depth := 0
	closeAt := -1
	for i := start; i < len(s) && closeAt < 0; i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				closeAt = i
			}
		}
	}
	if closeAt < 0 || closeAt+1 >= len(s) || s[closeAt+1] != '(' {
		return "", "", 0, false
	}
	urlStart := closeAt + 2
	urlEnd := strings.IndexByte(s[urlStart:], ')')
	if urlEnd < 0 {
		return "", "", 0, false
	}
	urlEnd += urlStart
	return s[start+1 : closeAt], s[urlStart:urlEnd], urlEnd + 1, true
}

// emphasisMarker returns the emphasis marker at s[i].
func emphasisMarker(s string, i int) (string, int) {
	c := s[i]
	if c == '~' {
		if i+1 < len(s) && s[i+1] == '~' {
			return "~~", 2
		}
		return "", 0
	}
	if i+1 < len(s) && s[i+1] == c {
		return s[i : i+2], 2
	}
	return s[i : i+1], 1
}

// canOpen reports whether an emphasis marker at s[i] can open.
func canOpen(s string, i, length int) bool {
	if i > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	if i+length >= len(s) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s[i+length:])
	return !unicode.IsSpace(r)
}

// findClose returns the index of the closing marker for an emphasis span.
func findClose(s string, start int, marker string) int {
	for i := start; i+len(marker) <= len(s); i++ {
		if s[i] == '`' {
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			run := j - i
			closeAt := findBacktickRun(s, j, run)
			if closeAt < 0 {
				i = j - 1
				continue
			}
			i = closeAt + run - 1
			continue
		}
		if !strings.HasPrefix(s[i:], marker) {
			continue
		}
		if i == start {
			continue
		}
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		if unicode.IsSpace(r) {
			continue
		}
		if i+len(marker) < len(s) {
			next, _ := utf8.DecodeRuneInString(s[i+len(marker):])
			if unicode.IsLetter(next) || unicode.IsDigit(next) {
				continue
			}
		}
		return i
	}
	return -1
}
