//go:build !linux || android

package server

import "net"

// otherUser says the connection comes from another user of this machine:
// known on Linux only (the TV app uses its local key instead).
func otherUser(local, remote net.Addr) bool { return false }
