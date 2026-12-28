package artifact_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pereira-a/pear-asdlc/cli/internal/artifact"
)

func TestSection(t *testing.T) {
	data := []byte("# Plan\n\n" +
		"## Summary\n\nThe summary.\n\n" +
		"## Approach\n\nFirst paragraph.\n\nSecond paragraph.\n\n" +
		"## Fenced\n\n```\n## Example\n```\n\nafter\n\n" +
		"## Last\n\nlast text\n")

	cases := []struct {
		name    string
		heading string
		want    string
	}{
		{name: "middle section", heading: "Approach", want: "First paragraph.\n\nSecond paragraph."},
		{name: "heading in a fence", heading: "Fenced", want: "```\n## Example\n```\n\nafter"},
		{name: "last section", heading: "Last", want: "last text"},
		{name: "missing section", heading: "Missing", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, artifact.Section(data, tc.heading))
		})
	}
}
