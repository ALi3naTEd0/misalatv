//go:build !windows

package chromium

import (
	"os/exec"
	"syscall"
)

// closeWindow asks the browser to quit, as closing its window would.
func closeWindow(c *exec.Cmd) { c.Process.Signal(syscall.SIGTERM) }
