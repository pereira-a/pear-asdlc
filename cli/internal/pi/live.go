package pi

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/atomicfile"
)

// liveWriter keeps the latest running tool output in its file. It writes the
// first update at once, then at most one write for each interval for the whole
// file, also across tools, and a last write after the updates stop. A waiting
// update is dropped when its tool ends. All writes happen under mu, so Close
// waits for a write that runs and no write can happen after it.
type liveWriter struct {
	mu sync.Mutex

	path  string
	every time.Duration
	write func(string, []byte) error

	pending    []byte
	hasPending bool
	liveID     string
	lastWrite  time.Time
	timer      *time.Timer
	timerSet   bool
	timerGen   int
	closed     bool
	err        error
}

// newLiveWriter returns a live writer for path. A write function of nil uses
// the real file. A zero or negative interval means one second.
func newLiveWriter(path string, every time.Duration, write func(string, []byte) error) *liveWriter {
	if every <= 0 {
		every = time.Second
	}
	if write == nil {
		write = func(path string, data []byte) error { return atomicfile.Write(path, data) }
	}
	return &liveWriter{path: path, every: every, write: write}
}

// update keeps the latest running output of the tool.
func (l *liveWriter) update(toolCallID string, raw []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	l.liveID = toolCallID
	l.pending = bytes.Clone(raw)
	l.hasPending = true
	now := time.Now()
	if l.lastWrite.IsZero() || now.Sub(l.lastWrite) >= l.every {
		l.flushLocked(now)
		return
	}
	if !l.timerSet {
		wait := l.every - now.Sub(l.lastWrite)
		l.timerGen++
		gen := l.timerGen
		l.timer = time.AfterFunc(wait, func() { l.onTimer(gen) })
		l.timerSet = true
	}
}

// onTimer writes the latest pending update when the interval has passed.
func (l *liveWriter) onTimer(gen int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || !l.timerSet || gen != l.timerGen {
		return
	}
	l.timer = nil
	l.timerSet = false
	if !l.hasPending {
		return
	}
	l.flushLocked(time.Now())
}

// flushLocked writes the pending update and records the first write error.
func (l *liveWriter) flushLocked(now time.Time) {
	l.stopTimerLocked()
	if !l.hasPending {
		return
	}
	data := l.pending
	l.pending = nil
	l.hasPending = false
	if err := l.write(l.path, data); err != nil && l.err == nil {
		l.err = err
	}
	l.lastWrite = now
}

// stopTimerLocked stops the pending timer and makes an old callback stale.
func (l *liveWriter) stopTimerLocked() {
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	l.timerSet = false
	l.timerGen++
}

// toolEnd deletes the live file when the tool that produced it ends.
func (l *liveWriter) toolEnd(toolCallID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.liveID == "" || l.liveID != toolCallID {
		return
	}
	l.liveID = ""
	l.pending = nil
	l.hasPending = false
	l.stopTimerLocked()
	if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) && l.err == nil {
		l.err = err
	}
}

// close stops the timer, waits for a write that runs, and deletes the file.
func (l *liveWriter) close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return l.err
	}
	l.closed = true
	l.stopTimerLocked()
	l.pending = nil
	l.hasPending = false
	if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) && l.err == nil {
		l.err = err
	}
	return l.err
}

// errValue returns the first write error.
func (l *liveWriter) errValue() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}
