package artifact

import "strings"

// Section returns the text below the heading "## <heading>" and above the next
// second-level heading. It returns an empty string when the heading is missing.
func Section(data []byte, heading string) string {
	lines := strings.Split(string(data), "\n")
	start := -1
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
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
