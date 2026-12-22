//go:build windows

package chromium

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// realDir is the folder's real path on disk. Installed from the Microsoft
// Store, MiSalaTV's AppData is a private copy only it sees by the usual name;
// the browser it starts runs outside the package and needs the real one.
func realDir(dir string) string {
	if os.MkdirAll(dir, 0o700) != nil {
		return dir
	}
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return dir
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return dir
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 32<<10)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil || n == 0 || int(n) >= len(buf) {
		return dir
	}
	real := windows.UTF16ToString(buf[:n])
	if share, ok := strings.CutPrefix(real, `\\?\UNC\`); ok {
		return `\\` + share
	}
	return strings.TrimPrefix(real, `\\?\`)
}
