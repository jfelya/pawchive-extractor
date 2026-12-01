//go:build !windows

package main

import "os/exec"

func singleInstance() (func(), bool) { return func() {}, true }

func instanceExists() bool { return false }

func detachSelf() error { return nil }

func hideChild(*exec.Cmd) {}

func hasConsole() bool { return true }
