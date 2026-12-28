package artifact

import "strings"

// Section returns the text below the heading "## <heading>" and above the next
// second-level heading. It returns an empty string when the heading is missing.
func Section(data []byte, heading string) string {
	lines := strings.Split(string(data), "\n")
	start := -1
	inFence := false
	var fenceCh byte
	fenceLen := 0
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if inFence {
			if sectionFenceEnd(line, fenceCh, fenceLen) {
				inFence = false
			}
			continue
		}
		if ch, n, ok := sectionFenceStart(line); ok {
			inFence = true
			fenceCh = ch
			fenceLen = n
			continue
		}
		if start < 0 {
			if line == "## "+heading {
				start = i + 1
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			return strings.TrimSpace(strings.Join(lines[start:i], "\n"))
		}
	}
	if start < 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(lines[start:], "\n"))
}

// sectionFenceStart reports whether line starts a fenced code block.
func sectionFenceStart(line string) (byte, int, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0, false
	}
	ch := trimmed[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return ch, n, true
}

// sectionFenceEnd reports whether line ends a fenced code block.
func sectionFenceEnd(line string, ch byte, length int) bool {
	trimmed := strings.TrimSpace(line)
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < length {
		return false
	}
	return strings.TrimSpace(trimmed[n:]) == ""
}
