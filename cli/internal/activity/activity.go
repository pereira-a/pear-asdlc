// Package activity holds the harness-independent activity of a running phase.
package activity

import "time"

// Kind is the kind of an activity.
type Kind string

// The activity kinds.
const (
	KindMessage    Kind = "message"
	KindTool       Kind = "tool"
	KindRetry      Kind = "retry"
	KindCompaction Kind = "compaction"
)

// Activity is one item of activity of a running phase.
type Activity struct {
	Kind        Kind
	ID          string        // a later activity with the same ID replaces the earlier one; empty is always new
	Text        string        // full message text so far, or the reason of a retry or compaction
	Tool        string        // tool name
	Target      string        // what the tool acts on
	Failed      bool          // the tool call failed
	Attempt     int           // retry only
	MaxAttempts int           // retry only
	Delay       time.Duration // retry only
}
