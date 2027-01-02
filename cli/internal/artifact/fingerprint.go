package artifact

import (
	"crypto/sha256"
	"fmt"
)

// pearWrittenFields returns the frontmatter fields of an artifact that pear
// writes. They are left out of the fingerprint, because an approval is not an
// edit of the text.
func pearWrittenFields(phase Phase) []string {
	switch phase {
	case PhasePlan:
		return []string{fieldReview}
	case PhasePR:
		return []string{
			fieldStatus, fieldReview, fieldApproval,
			fieldFailure, fieldPRURL, fieldPRNumber,
		}
	default:
		return nil
	}
}

// Fingerprint returns the SHA-256 of the artifact bytes, without the fields
// that pear writes for phase. A file without valid frontmatter is hashed as it
// is.
func Fingerprint(phase Phase, data []byte) string {
	content := data
	if fields := pearWrittenFields(phase); len(fields) > 0 {
		if fm, err := NewFrontmatter(data); err == nil {
			content = fm.Without(fields...)
		}
	}
	sum := sha256.Sum256(content)
	return fmt.Sprintf("sha256:%x", sum)
}
