//go:build !unix

package credentials

import (
	"path/filepath"
	"sync"
)

var (
	inProcessMu sync.Mutex
	inProcess   = map[string]*sync.Mutex{}
)

// acquireLock provides in-process serialization per store on non-unix
// platforms where syscall.Flock is unavailable; it creates dir (0700) first.
func acquireLock(dir string) (func(), error) {
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	lockPath := filepath.Clean(filepath.Join(dir, lockFile))
	inProcessMu.Lock()
	mu, ok := inProcess[lockPath]
	if !ok {
		mu = &sync.Mutex{}
		inProcess[lockPath] = mu
	}
	inProcessMu.Unlock()

	mu.Lock()
	return func() {
		mu.Unlock()
	}, nil
}
