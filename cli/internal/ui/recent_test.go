package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
)

func TestRecentKeepsLastTenLines(t *testing.T) {
	var r recent
	for i := 1; i <= 12; i++ {
		r.add(activity.Activity{
			Kind: activity.KindMessage,
			ID:   fmt.Sprintf("m-%d", i),
			Text: fmt.Sprintf("line %d", i),
		})
	}

	rows := r.rows(0, 10, &Printer{})

	require.Len(t, rows, 10)
	assert.Equal(t, "  ┃ line 3", rows[0])
	assert.Equal(t, "  ┃ line 12", rows[9])
}

func TestRecentReplacesKnownIDInPlace(t *testing.T) {
	var r recent
	r.add(activity.Activity{Kind: activity.KindMessage, ID: "one", Text: "first"})
	r.add(activity.Activity{Kind: activity.KindMessage, ID: "two", Text: "second"})
	r.add(activity.Activity{Kind: activity.KindMessage, ID: "one", Text: "updated"})

	assert.Equal(t, []string{"  ┃ updated", "  ┃ second"}, r.rows(0, 10, &Printer{}))
}

func TestRecentShowsFailedTool(t *testing.T) {
	var r recent
	r.add(activity.Activity{Kind: activity.KindTool, ID: "t1", Tool: "bash", Target: "echo hi"})
	for i := 1; i <= 11; i++ {
		r.add(activity.Activity{
			Kind: activity.KindMessage,
			ID:   fmt.Sprintf("m-%d", i),
			Text: fmt.Sprintf("line %d", i),
		})
	}
	r.add(activity.Activity{Kind: activity.KindTool, ID: "t1", Tool: "bash", Target: "echo hi", Failed: true})

	rows := r.rows(0, 10, &Printer{})

	require.Len(t, rows, 10)
	assert.Equal(t, "  ┃ ✗ failed: bash echo hi", rows[9])
}

func TestRecentShowsRetryAndCompaction(t *testing.T) {
	var r recent
	r.add(activity.Activity{
		Kind:        activity.KindRetry,
		Text:        "529 overloaded",
		Attempt:     1,
		MaxAttempts: 3,
		Delay:       2 * time.Second,
	})
	r.add(activity.Activity{Kind: activity.KindCompaction, Text: "threshold"})

	rows := r.rows(0, 10, &Printer{})

	assert.Equal(t, []string{
		"  ● retry 1 of 3 in 2s: 529 overloaded",
		"  ● compacts the context: threshold",
	}, rows)
}
