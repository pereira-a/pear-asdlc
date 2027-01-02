package app

import "github.com/pereira-a/pear-asdlc/cli/internal/runstate"

// recordCache remembers run.json by its file stamp.
type recordCache struct {
	state    runstate.State
	exists   bool
	stamp    fileStamp
	hasStamp bool
}

// reset forgets the remembered record and its stamp.
func (c *recordCache) reset() {
	*c = recordCache{}
}

// read returns the record when the stamp of run.json changed since the last call.
func (c *recordCache) read(dir string, stamps map[string]fileStamp) (runstate.State, bool) {
	stamp, hasStamp := stamps[runstate.StatePath(dir)]
	if hasStamp != c.hasStamp || (hasStamp && stamp != c.stamp) {
		if hasStamp {
			state, exists, err := runstate.Read(dir)
			if err != nil {
				exists = false
			}
			c.state = state
			c.exists = exists
		} else {
			c.state = runstate.State{}
			c.exists = false
		}
		c.stamp = stamp
		c.hasStamp = hasStamp
	}
	return c.state, c.exists
}
