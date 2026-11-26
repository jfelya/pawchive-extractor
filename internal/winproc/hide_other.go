//go:build !windows

package winproc

import "os/exec"

// Hide is a no-op outside Windows.
func Hide(cmd *exec.Cmd) {}
