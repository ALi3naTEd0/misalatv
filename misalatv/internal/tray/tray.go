// Package tray shows MiSalaTV's icon beside the clock on Windows, where it
// runs without a window: a click opens the dashboard, the other button also
// offers to quit. Elsewhere it does nothing.
package tray

import (
	_ "embed"
	"encoding/binary"
	"time"
)

// Options says what the icon does. Open and Quit must not block.
type Options struct {
	Open func()
	Quit func()
	Logf func(msg string, args ...any)
	// State says what the icon shows, asked every few seconds: "on",
	// something plays; "ask", something waits for you; "rest", neither; "",
	// not known (it stays as it is).
	State func() string
}

// The mark in each state (docs/brand/make.py), and what its tip says.
var (
	//go:embed on.ico
	iconOn []byte
	//go:embed ask.ico
	iconAsk []byte
	//go:embed rest.ico
	iconRest []byte

	looks = map[string]look{
		"on":   {iconOn, "misala.tv: something is playing"},
		"ask":  {iconAsk, "misala.tv: something waits for you"},
		"rest": {iconRest, "misala.tv: nothing is playing"},
	}
)

type look struct {
	icon []byte
	tip  string
}

// every is how often the state is asked for.
const every = 10 * time.Second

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
