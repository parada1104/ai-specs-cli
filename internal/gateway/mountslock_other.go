//go:build !unix

package gateway

import (
	"os"
	"path/filepath"
	"sync"
)

const mountsLockFileName = ".mounts.lock"

var (
	mountsInProcessMu sync.Mutex
	mountsInProcess   = map[string]*sync.Mutex{}
)

// acquireMountsLock provides in-process serialization per AI_SPECS_HOME on
// non-unix platforms where syscall.Flock is unavailable.
func acquireMountsLock(home string) (func(), error) {
	dir := filepath.Join(home, composeDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lockPath := filepath.Clean(filepath.Join(dir, mountsLockFileName))
	mountsInProcessMu.Lock()
	mu, ok := mountsInProcess[lockPath]
	if !ok {
		mu = &sync.Mutex{}
		mountsInProcess[lockPath] = mu
	}
	mountsInProcessMu.Unlock()

	mu.Lock()
	return func() {
		mu.Unlock()
	}, nil
}
