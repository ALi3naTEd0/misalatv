package main

import "errors"

// reexec: on Windows the installer starts the new version.
func reexec() error { return errors.New("the installer starts the new version") }
