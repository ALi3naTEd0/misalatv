// Package tray shows MiSalaTV's icon beside the clock on Windows, where it
// runs without a window: a click opens the dashboard, the other button also
// offers to quit. Elsewhere it does nothing.
package tray

import (
	_ "embed"
	"encoding/binary"
)

// Options says what the icon does. Open and Quit must not block.
type Options struct {
	Open func()
	Quit func()
	Logf func(msg string, args ...any)
}

// icon is packaging/windows/misalatv.ico without the sizes no tray uses.
//
//go:embed misalatv.ico
var icon []byte

// pick returns the image in an .ico file for a side of size pixels: the
// smallest that is at least that big, or the biggest there is.
func pick(ico []byte, size int) []byte {
	if len(ico) < 6 {
		return nil
	}
	var best []byte
	var side int
	for i := range int(binary.LittleEndian.Uint16(ico[4:])) {
		e := 6 + 16*i
		if e+16 > len(ico) {
			break
		}
		w := int(ico[e])
		if w == 0 {
			w = 256
		}
		n, off := int(binary.LittleEndian.Uint32(ico[e+8:])), int(binary.LittleEndian.Uint32(ico[e+12:]))
		if n <= 0 || off < 0 || off+n > len(ico) {
			continue
		}
		if best == nil || (side < size && w > side) || (w >= size && w < side) {
			best, side = ico[off:off+n], w
		}
	}
	return best
}
