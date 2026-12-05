//go:build !unix

package train

import "sync"

var locks sync.Map

// lockFile only guards within one process; the service runs on Linux.
func lockFile(path string) (release func(), err error) {
	if _, busy := locks.LoadOrStore(path, true); busy {
		return nil, ErrBusy
	}
	return func() { locks.Delete(path) }, nil
}
