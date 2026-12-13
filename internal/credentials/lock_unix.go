//go:build unix

package credentials

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

var (
	errLockTimeout = errors.New("credentials lock timeout")
	lockWait       = 30 * time.Second
	lockPoll       = 25 * time.Millisecond

	inProcessMu sync.Mutex
	inProcess   = map[string]*sync.Mutex{}
)

func lockMutexFor(lockPath string) *sync.Mutex {
	key := canonicalLockKey(lockPath)
	inProcessMu.Lock()
	defer inProcessMu.Unlock()
	mu, ok := inProcess[key]
	if !ok {
		mu = &sync.Mutex{}
		inProcess[key] = mu
	}
	return mu
}

func canonicalLockKey(lockPath string) string {
	dir := filepath.Dir(lockPath)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Join(resolved, filepath.Base(lockPath))
	}
	return filepath.Clean(lockPath)
}

// acquireLock serializes store writes across goroutines and processes using
// <dir>/.credentials.lock; it creates dir (0700) first.
func acquireLock(dir string) (func(), error) {
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dir, lockFile)
	inProc := lockMutexFor(lockPath)
	inProc.Lock()

	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		inProc.Unlock()
		return nil, err
	}

	deadline := time.Now().Add(lockWait)
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				_ = file.Close()
				inProc.Unlock()
			}, nil
		}
		if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN && err != syscall.EINTR {
			_ = file.Close()
			inProc.Unlock()
			return nil, err
		}
		if time.Until(deadline) <= 0 {
			_ = file.Close()
			inProc.Unlock()
			return nil, fmt.Errorf("%w after %s on %s", errLockTimeout, lockWait, lockPath)
		}
		time.Sleep(min(lockPoll, time.Until(deadline)))
	}
}
