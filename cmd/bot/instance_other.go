//go:build !windows

package main

func singleInstance() (func(), bool) { return func() {}, true }
