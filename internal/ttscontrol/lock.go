package ttscontrol

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// lockPollInterval is how often a waiter retries the playback lock and checks
// whether it has been told to give up.
const lockPollInterval = 50 * time.Millisecond

// ErrLockAbandoned is returned by LockPlayback when abandon reported true.
var ErrLockAbandoned = errors.New("stopped waiting for the playback lock")

// LockPlayback takes the exclusive flock(2) at path, the one speech holds
// while it plays, waiting while anyone else has it. Both playback and a
// recording take it, so neither happens over the other. The wait ends early
// when ctx does (ctx.Err()) or abandon reports true (ErrLockAbandoned).
func LockPlayback(ctx context.Context, path string, abandon func() bool) (release func(), err error) {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("open playback lock: %w", err)
	}
	for {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			// Closing the only descriptor releases the lock.
			return func() { _ = lock.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			lock.Close()
			return nil, fmt.Errorf("acquire playback lock: %w", err)
		}
		if abandon() {
			lock.Close()
			return nil, ErrLockAbandoned
		}
		select {
		case <-ctx.Done():
			lock.Close()
			return nil, ctx.Err()
		case <-time.After(lockPollInterval):
		}
	}
}
