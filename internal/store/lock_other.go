//go:build !windows

package store

// acquire is a no-op outside Windows: the app and the bot are Windows only.
func acquire(string) (func(), error) { return func() {}, nil }
