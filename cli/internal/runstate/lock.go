package runstate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"time"
)

const (
	lockWait  = time.Second
	lockRetry = 20 * time.Millisecond
)

// ErrHeld is returned by Acquire when another process holds the task lock.
var ErrHeld = errors.New("task lock held")

// Lock is the exclusive lock of a task run.
type Lock struct {
	file *os.File
}

// Acquire takes the exclusive lock of dir. It tries for up to one second, then
// returns ErrHeld. It stops early when ctx ends.
func Acquire(ctx context.Context, dir string) (*Lock, error) {
	file, path, err := openLockFile(dir)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		_ = file.Close()
		return nil, err
	}
	deadline := time.NewTimer(lockWait)
	defer deadline.Stop()
	ticker := time.NewTicker(lockRetry)
	defer ticker.Stop()
	for {
		taken, err := tryLock(file)
		if err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if taken {
			return &Lock{file: file}, nil
		}
		select {
		case <-ctx.Done():
			_ = file.Close()
			return nil, ctx.Err()
		case <-deadline.C:
			_ = file.Close()
			return nil, ErrHeld
		case <-ticker.C:
		}
	}
}

// TryAcquire takes the exclusive lock of dir without waiting. It returns
// ErrHeld when another process holds it.
func TryAcquire(dir string) (*Lock, error) {
	file, path, err := openLockFile(dir)
	if err != nil {
		return nil, err
	}
	taken, err := tryLock(file)
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	if !taken {
		_ = file.Close()
		return nil, ErrHeld
	}
	return &Lock{file: file}, nil
}

// openLockFile opens the lock file of dir and returns its path.
func openLockFile(dir string) (*os.File, string, error) {
	path := LockPath(dir)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, path, fmt.Errorf("open %s: %w", path, err)
	}
	return file, path, nil
}

// tryLock tries the exclusive lock without waiting, retrying on EINTR.
func tryLock(file *os.File) (bool, error) {
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return true, nil
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return false, nil
		default:
			return false, err
		}
	}
}

// File returns the open lock file, for passing it to the agent process.
func (l *Lock) File() *os.File { return l.file }

// Release unlocks and closes the lock file.
func (l *Lock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	file := l.file
	l.file = nil
	unlockErr := unlock(file, LockFile)
	closeErr := file.Close()
	if unlockErr != nil {
		return unlockErr
	}
	if closeErr != nil {
		return fmt.Errorf("unlock %s: %w", LockFile, closeErr)
	}
	return nil
}

// Held reports whether another process holds the lock of dir. It does not
// create run.lock. It takes a shared lock for a moment, so that a start that
// waits for the lock is not stopped.
func Held(dir string) (bool, error) {
	path := LockPath(dir)
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
		switch {
		case err == nil:
			return false, unlock(file, path)
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return true, nil
		default:
			return false, fmt.Errorf("lock %s: %w", path, err)
		}
	}
}

// unlock frees the shared lock of file.
func unlock(file *os.File, path string) error {
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return fmt.Errorf("unlock %s: %w", path, err)
		}
		return nil
	}
}
