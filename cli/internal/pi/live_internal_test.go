package pi

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/atomicfile"
)

func TestLiveWriterUsesAtomicFileWrite(t *testing.T) {
	lw := newLiveWriter(filepath.Join(t.TempDir(), "x.live.json"), time.Second, nil)
	assert.Equal(t,
		reflect.ValueOf(atomicfile.Write).Pointer(),
		reflect.ValueOf(lw.write).Pointer())
	require.NoError(t, lw.close())
}

func TestLiveWriterThrottlesWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.live.json")
	var mu sync.Mutex
	var writes [][]byte
	lw := newLiveWriter(path, 60*time.Millisecond, func(path string, data []byte) error {
		mu.Lock()
		writes = append(writes, append([]byte(nil), data...))
		mu.Unlock()
		return os.WriteFile(path, data, 0o644)
	})
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(writes)
	}
	latest := func() []byte {
		mu.Lock()
		defer mu.Unlock()
		return writes[len(writes)-1]
	}

	lw.update("t1", []byte("first\n"))
	assert.Equal(t, 1, count(), "first update writes at once")
	assert.Equal(t, "first\n", string(latest()))

	for range 50 {
		lw.update("t1", []byte("later\n"))
	}
	assert.Equal(t, 1, count(), "updates inside the interval do not write")
	require.Eventually(t, func() bool { return count() == 2 }, time.Second, 5*time.Millisecond)
	assert.Equal(t, "later\n", string(latest()), "the last update before a pause is written")

	time.Sleep(90 * time.Millisecond)
	assert.Equal(t, 2, count(), "no extra write after the timer")
	lw.update("t1", []byte("next\n"))
	assert.Equal(t, 3, count(), "an update after the interval writes at once")
	require.NoError(t, lw.close())
	assert.LessOrEqual(t, count(), 4)
	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestLiveWriterDeletesOnlyForMatchingTool(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.live.json")
	lw := newLiveWriter(path, time.Millisecond, nil)
	lw.update("t1", []byte("one\n"))
	require.Eventually(t, func() bool {
		_, err := os.Stat(path)
		return err == nil
	}, time.Second, time.Millisecond)

	lw.update("t2", []byte("two\n"))
	lw.toolEnd("t1")
	_, err := os.Stat(path)
	assert.NoError(t, err, "the end of another tool does not delete the file")

	require.Eventually(t, func() bool {
		data, err := os.ReadFile(path)
		return err == nil && string(data) == "two\n"
	}, time.Second, time.Millisecond)
	lw.toolEnd("t2")
	_, err = os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
	require.NoError(t, lw.close())
}

func TestLiveWriterCloseStopsTimerAndNoWriteAfter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.live.json")
	var mu sync.Mutex
	writes := 0
	lw := newLiveWriter(path, 40*time.Millisecond, func(path string, data []byte) error {
		mu.Lock()
		writes++
		mu.Unlock()
		return os.WriteFile(path, data, 0o644)
	})
	lw.update("t1", []byte("one\n"))
	lw.update("t1", []byte("two\n"))
	require.NoError(t, lw.close())
	time.Sleep(80 * time.Millisecond)
	mu.Lock()
	got := writes
	mu.Unlock()
	assert.Equal(t, 1, got, "no write runs after close")
	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestLiveWriterLimitIsForTheFileAcrossTools(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.live.json")
	var mu sync.Mutex
	writes := 0
	lw := newLiveWriter(path, 80*time.Millisecond, func(path string, data []byte) error {
		mu.Lock()
		writes++
		mu.Unlock()
		return os.WriteFile(path, data, 0o644)
	})
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return writes
	}

	for i := range 20 {
		id := fmt.Sprintf("t%d", i)
		lw.update(id, []byte(id+"\n"))
		lw.toolEnd(id)
		time.Sleep(2 * time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)

	assert.LessOrEqual(t, count(), 2, "the limit is for the file, not for each tool")
	assert.GreaterOrEqual(t, count(), 1)
	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
	require.NoError(t, lw.close())
}

func TestLiveWriterDropsPendingUpdateWhenToolEnds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.live.json")
	var mu sync.Mutex
	writes := 0
	lw := newLiveWriter(path, 100*time.Millisecond, func(path string, data []byte) error {
		mu.Lock()
		writes++
		mu.Unlock()
		return os.WriteFile(path, data, 0o644)
	})
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return writes
	}

	lw.update("t1", []byte("one\n"))
	lw.update("t1", []byte("two\n"))
	lw.toolEnd("t1")
	time.Sleep(150 * time.Millisecond)

	assert.Equal(t, 1, count())
	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
	require.NoError(t, lw.close())
}

func TestLiveWriterRemembersFirstError(t *testing.T) {
	first := os.ErrPermission
	var mu sync.Mutex
	calls := 0
	lw := newLiveWriter(filepath.Join(t.TempDir(), "x.live.json"), 20*time.Millisecond, func(string, []byte) error {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			return first
		}
		return nil
	})
	lw.update("t1", []byte("one\n"))
	lw.update("t1", []byte("two\n"))
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return calls >= 2
	}, time.Second, time.Millisecond)
	assert.Equal(t, first, lw.errValue())
	assert.ErrorIs(t, lw.close(), first)
}
