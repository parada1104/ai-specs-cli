//go:build unix

package gateway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const mountsLockFileName = ".mounts.lock"

var (
	errMountsLockTimeout = errors.New("mounts lock timeout")
	mountsLockWait       = 30 * time.Second
	mountsLockPoll       = 25 * time.Millisecond

	mountsInProcessMu sync.Mutex
	mountsInProcess   = map[string]*sync.Mutex{}
)

func lockMutexFor(lockPath string) *sync.Mutex {
	key := canonicalLockKey(lockPath)
	mountsInProcessMu.Lock()
	defer mountsInProcessMu.Unlock()
	mu, ok := mountsInProcess[key]
	if !ok {
		mu = &sync.Mutex{}
		mountsInProcess[key] = mu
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

// acquireMountsLock serializes compose + mounts.json updates per AI_SPECS_HOME
// across goroutines and processes using <home>/metamcp/.mounts.lock.
func acquireMountsLock(home string) (func(), error) {
	dir := filepath.Join(home, composeDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dir, mountsLockFileName)
	inProc := lockMutexFor(lockPath)
	inProc.Lock()

	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		inProc.Unlock()
		return nil, err
	}

	deadline := time.Now().Add(mountsLockWait)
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
			return nil, fmt.Errorf("%w after %s on %s", errMountsLockTimeout, mountsLockWait, lockPath)
		}
		time.Sleep(min(mountsLockPoll, time.Until(deadline)))
	}
}
