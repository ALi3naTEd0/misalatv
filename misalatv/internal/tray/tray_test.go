package tray

import (
	"encoding/binary"
	"testing"
)

func TestPickTheSizeForTheScreen(t *testing.T) {
	for name, l := range looks {
		if len(l.icon) == 0 || l.tip == "" {
			t.Errorf("%s: no icon or tip", name)
		}
	}
	icon := iconRest
	for size, want := range map[int]int{16: 16, 20: 24, 24: 24, 28: 32, 32: 32, 40: 48, 64: 64, 200: 64} {
		img := pick(icon, size)
		if len(img) < 8 {
			t.Fatalf("size %d: no image", size)
		}
		// a bitmap header: its size, then its width
		if got := int(binary.LittleEndian.Uint32(img[4:])); got != want {
			t.Errorf("size %d: got the %d px image, want %d", size, got, want)
		}
	}
	if pick(nil, 16) != nil || pick(icon[:40], 16) != nil {
		t.Error("a cut file gave an image")
	}
}
