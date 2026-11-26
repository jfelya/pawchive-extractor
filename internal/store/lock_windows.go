//go:build windows

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

const waitTimeout = 0x00000102 // WAIT_TIMEOUT

// acquire takes a named mutex shared by every process that writes the index.
// The OS releases it if the process dies, so there is no stale lock file.
func acquire(path string) (func(), error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	sum := sha256.Sum256([]byte(strings.ToLower(abs)))
	name, err := windows.UTF16PtrFromString(`Local\PawchiveIndex-` + hex.EncodeToString(sum[:8]))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		return nil, err
	}
	ev, err := windows.WaitForSingleObject(h, 10000)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	if ev == waitTimeout {
		windows.CloseHandle(h)
		return nil, ErrBusy
	}
	return func() {
		_ = windows.ReleaseMutex(h)
		windows.CloseHandle(h)
	}, nil
}
