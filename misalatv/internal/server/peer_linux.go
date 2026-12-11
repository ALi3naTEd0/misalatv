//go:build linux && !android

package server

import (
	"bufio"
	"encoding/hex"
	"net"
	"os"
	"strconv"
	"strings"
)

// peerUID is the user that owns the other end of a connection made on this
// machine: the socket whose own address is remote and whose peer is local,
// read from /proc/net/tcp and tcp6. ok is false when it is not found.
func peerUID(local, remote net.Addr) (uid int, ok bool) {
	l, lok := local.(*net.TCPAddr)
	r, rok := remote.(*net.TCPAddr)
	if !lok || !rok {
		return 0, false
	}
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		uid, ok := findPeer(bufio.NewScanner(fh), r, l)
		fh.Close()
		if ok {
			return uid, true
		}
	}
	return 0, false
}

// findPeer looks in one /proc/net/tcp listing for the socket at self
// connected to peer, and gives its owner.
func findPeer(sc *bufio.Scanner, self, peer *net.TCPAddr) (int, bool) {
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 8 || f[0] == "sl" {
			continue
		}
		a, aok := procAddr(f[1])
		b, bok := procAddr(f[2])
		if !aok || !bok || a.Port != self.Port || b.Port != peer.Port || !a.IP.Equal(self.IP) || !b.IP.Equal(peer.IP) {
			continue
		}
		uid, err := strconv.Atoi(f[7])
		return uid, err == nil
	}
	return 0, false
}

// procAddr reads "0100007F:1E77" (IPv4) or its 32-digit IPv6 form: each
// 32-bit word of the address is in the machine's byte order (little-endian
// on the machines MiSalaTV runs on).
func procAddr(s string) (*net.TCPAddr, bool) {
	ip, port, ok := strings.Cut(s, ":")
	if !ok {
		return nil, false
	}
	p, err := strconv.ParseUint(port, 16, 16)
	if err != nil {
		return nil, false
	}
	b, err := hex.DecodeString(ip)
	if err != nil || (len(b) != 4 && len(b) != 16) {
		return nil, false
	}
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+1], b[i+2], b[i+3] = b[i+3], b[i+2], b[i+1], b[i]
	}
	return &net.TCPAddr{IP: net.IP(b), Port: int(p)}, true
}

// otherUser says the connection comes from another user of this machine.
func otherUser(local, remote net.Addr) bool {
	uid, ok := peerUID(local, remote)
	return ok && uid != os.Getuid()
}
