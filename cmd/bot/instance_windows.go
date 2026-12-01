//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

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

// instanceExists reports whether another bot already holds the mutex.
func instanceExists() bool {
	name, err := windows.UTF16PtrFromString(`Local\PawchiveBot`)
	if err != nil {
		return false
	}
	h, err := windows.OpenMutex(windows.MUTEX_ALL_ACCESS, false, name)
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}

// detachSelf relaunches this binary with no console window and returns.
func detachSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := make([]string, 0, len(os.Args)-1)
	for _, a := range os.Args[1:] {
		if a == "-background" || a == "-background=true" {
			continue
		}
		args = append(args, a)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir, _ = os.Getwd()
	cmd.Env = append(os.Environ(), "PAWCHIVE_BOT_DAEMON=1")
	hideChild(cmd)
	return cmd.Start()
}

// hideChild keeps a child process from creating a console window.
func hideChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
)

// hasConsole reports whether this process owns a console. A windowsgui build
// (PawchiveBotTray.exe) does not, so it runs the tray in place instead of
// relaunching itself.
func hasConsole() bool {
	h, _, _ := procGetConsoleWindow.Call()
	return h != 0
}
