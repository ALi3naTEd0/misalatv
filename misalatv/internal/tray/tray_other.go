//go:build !windows

package tray

// Start does nothing here; stop neither.
func Start(Options) (stop func()) { return func() {} }
