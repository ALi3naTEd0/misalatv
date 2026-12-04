package androidtv

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// Run runs one shell command on a box over a new ADB connection. It is for
// one-off jobs the dashboard asks for (installing SmartTube, asking for a
// package), not for the playback listener: that one keeps its own connection.
// addr may leave out the port (5555).
func Run(ctx context.Context, addr, keyPath, cmd string, timeout time.Duration) (string, error) {
	c, err := openOnce(ctx, addr, keyPath, 0)
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.Shell(cmd, timeout)
}

// Push writes r to remotePath on the box, so an APK can be installed.
func Push(ctx context.Context, addr, keyPath string, r io.Reader, remotePath string) error {
	c, err := openOnce(ctx, addr, keyPath, 30*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.push(r, remotePath)
}

func openOnce(ctx context.Context, addr, keyPath string, wait time.Duration) (*adbConn, error) {
	key, err := LoadOrCreateKey(keyPath)
	if err != nil {
		return nil, err
	}
	return dialADB(ctx, adbAddr(addr), key, wait)
}

func adbAddr(addr string) string {
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	return net.JoinHostPort(addr, "5555")
}

// push speaks adb's sync service (SEND/DATA/DONE) to put a file in the box,
// which is what `adb push` does. It avoids needing write access to the box's
// storage beyond /data/local/tmp.
func (a *adbConn) push(r io.Reader, remote string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.c.SetDeadline(time.Now().Add(5 * time.Minute))
	defer a.c.SetDeadline(time.Time{})

	a.localID++
	local := a.localID
	if err := writePacket(a.c, packet{cmdOPEN, local, 0, []byte("sync:\x00")}); err != nil {
		return err
	}
	var remoteID uint32
	for {
		p, err := readPacket(a.c)
		if err != nil {
			return err
		}
		if p.arg1 != local {
			continue
		}
		if p.cmd == cmdOKAY {
			remoteID = p.arg0
			break
		}
		if p.cmd == cmdCLSE {
			return errors.New("adb: sync closed")
		}
	}

	send := func(b []byte) error {
		if err := writePacket(a.c, packet{cmdWRTE, local, remoteID, b}); err != nil {
			return err
		}
		_, msg, err := a.readSync(local)
		if err != nil {
			return err
		}
		if msg != "" {
			return errors.New("adb: push: " + msg)
		}
		return nil
	}

	start := append([]byte("SEND"), le32(len(remote))...)
	if err := send(append(start, remote...)); err != nil {
		return err
	}
	buf := make([]byte, 64*1024)
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			chunk := append(append([]byte("DATA"), le32(n)...), buf[:n]...)
			if err := send(chunk); err != nil {
				return err
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if err := send(append([]byte("DONE"), le32(0)...)); err != nil {
		return err
	}
	writePacket(a.c, packet{cmdCLSE, local, remoteID, nil})
	return nil
}

func (a *adbConn) readSync(local uint32) (bool, string, error) {
	for {
		p, err := readPacket(a.c)
		if err != nil {
			return false, "", err
		}
		if p.arg1 != local {
			continue
		}
		switch p.cmd {
		case cmdWRTE:
			if len(p.data) < 4 {
				continue
			}
			switch string(p.data[:4]) {
			case "OKAY":
				return true, "", nil
			case "FAIL":
				var msg string
				if len(p.data) >= 8 {
					n := binary.LittleEndian.Uint32(p.data[4:])
					if int(n) <= len(p.data)-8 {
						msg = string(p.data[8 : 8+int(n)])
					}
				}
				return false, msg, nil
			}
		case cmdCLSE:
			return false, "closed", nil
		}
	}
}

func le32(v int) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(v))
	return b[:]
}

// InstalledPackages lists the packages whose name contains needle, in the
// "package:..." form pm prints. It is a small helper for one-off checks.
func InstalledPackages(ctx context.Context, addr, keyPath, needle string) ([]string, error) {
	out, err := Run(ctx, addr, keyPath, "pm list packages "+needle, 15*time.Second)
	if err != nil {
		return nil, err
	}
	return parsePackages(out), nil
}

func parsePackages(out string) []string {
	var list []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package:") && len(line) > 8 {
			list = append(list, strings.TrimPrefix(line, "package:"))
		}
	}
	return list
}

// VersionOf asks the box for a package's versionName, "" when unknown.
func VersionOf(ctx context.Context, addr, keyPath, pkg string) (string, error) {
	out, err := Run(ctx, addr, keyPath, "dumpsys package "+pkg+" | grep versionName", 15*time.Second)
	if err != nil {
		return "", err
	}
	return parseVersion(out), nil
}

func parseVersion(out string) string {
	for _, line := range bytes.Split([]byte(out), []byte("\n")) {
		if i := bytes.Index(line, []byte("versionName=")); i >= 0 {
			v := strings.TrimSpace(string(line[i+len("versionName="):]))
			if f := strings.Fields(v); len(f) > 0 {
				return f[0]
			}
		}
	}
	return ""
}

// ABITell is the box's primary ABI, to pick the right SmartTube build.
func ABITell(ctx context.Context, addr, keyPath string) (string, error) {
	out, err := Run(ctx, addr, keyPath, "getprop ro.product.cpu.abi", 10*time.Second)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

var _ = fmt.Sprintf
