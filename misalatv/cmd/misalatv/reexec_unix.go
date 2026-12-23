//go:build !windows

package main

import (
	"os"
	"syscall"
)

// reexec runs the program that is now in this one's place, as the same
// process (systemd and launchd notice nothing). os.Executable is the path it
// was started from, so it finds the new file there.
func reexec() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, os.Args, os.Environ())
}
