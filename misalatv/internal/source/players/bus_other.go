//go:build !linux

package players

import "context"

// MPRIS is Linux's: elsewhere VLC is read by its web interface.
type bus struct{}

func (*bus) close() {}

func hasDesktop() bool { return false }

func (s *Source) mpris(context.Context) []Play { return nil }
