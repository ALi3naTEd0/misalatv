//go:build !windows

package presence

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// ipcPaths are where Discord (native, Flatpak or Snap) listens.
func ipcPaths() []string {
	var dirs []string
	for _, env := range []string{"XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"} {
		if d := os.Getenv(env); d != "" {
			dirs = append(dirs, d)
		}
	}
	dirs = append(dirs, "/tmp")
	var out []string
	for _, d := range dirs {
		for _, sub := range []string{"", "app/com.discordapp.Discord", "snap.discord", "app/dev.vencord.Vesktop"} {
			for i := 0; i < 10; i++ {
				out = append(out, filepath.Join(d, sub, "discord-ipc-"+string(rune('0'+i))))
			}
		}
	}
	return out
}

// openIPC connects to Discord's socket, only when it is a socket of this
// user's: in /tmp, another account could make one first and get what plays.
func openIPC(path string) (io.ReadWriteCloser, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if fi.Mode()&os.ModeSocket == 0 || !ok || int(st.Uid) != os.Getuid() {
		return nil, fmt.Errorf("%s is not this user's Discord", path)
	}
	c, err := net.DialTimeout("unix", path, 3*time.Second)
	if err != nil {
		return nil, err
	}
	return deadlined{c}, nil
}

// deadlined gives each read and write a deadline: a socket that stops
// answering does not hang presence.
type deadlined struct{ net.Conn }

func (d deadlined) Read(b []byte) (int, error) {
	d.Conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	return d.Conn.Read(b)
}

func (d deadlined) Write(b []byte) (int, error) {
	d.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return d.Conn.Write(b)
}
