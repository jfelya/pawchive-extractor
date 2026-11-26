//go:build windows

package main

import "golang.org/x/sys/windows"

// singleInstance prevents two bots from reading the same queue. The OS drops
// the mutex when the process exits, so a crash never leaves a stale lock.
func singleInstance() (func(), bool) {
	name, err := windows.UTF16PtrFromString(`Local\PawchiveBot`)
	if err != nil {
		return func() {}, true
	}
	if h, err := windows.OpenMutex(windows.MUTEX_ALL_ACCESS, false, name); err == nil {
		windows.CloseHandle(h)
		return nil, false
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil || h == 0 {
		return func() {}, true
	}
	return func() { windows.CloseHandle(h) }, true
}
