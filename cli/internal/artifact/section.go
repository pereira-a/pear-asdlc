package artifact

import (
	"strings"

	"github.com/pereira-a/pear-asdlc/cli/internal/markdown"
)

// Section returns the text below the heading "## <heading>" and above the next
// heading of level 1 or 2. It returns an empty string when the heading is missing.
func Section(data []byte, heading string) string {
	text, _ := findSection(data, heading)
	return text
}

// findSection returns the text of a level-2 section and whether it exists.
func findSection(data []byte, heading string) (string, bool) {
	for _, section := range documentSections(data) {
		if section.Level == 2 && section.Heading == heading {
			return section.Text, true
		}
	}
	return "", false
}

// documentSections splits the body of a document at its level 1 and 2 headings.
func documentSections(data []byte) []markdown.Section {
	return markdown.Sections(bodyText(data), 2)
}

// bodyText returns the text after the frontmatter block, or the whole text when
// the frontmatter is absent or unfinished.
func bodyText(data []byte) string {
	lines := strings.Split(string(data), "\n")
	start := 0
	if len(lines) > 0 && strings.TrimSuffix(lines[0], "\r") == frontmatterDelimiter {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSuffix(lines[i], "\r") == frontmatterDelimiter {
				start = i + 1
				break
			}
		}
	}
	return strings.Join(lines[start:], "\n")
}
