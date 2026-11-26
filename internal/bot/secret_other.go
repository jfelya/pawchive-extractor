//go:build !windows

package bot

import "encoding/base64"

// Outside Windows the app is not supported; this keeps tests portable.
func protect(s string) (string, error)   { return base64.StdEncoding.EncodeToString([]byte(s)), nil }
func unprotect(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	return string(b), err
}
