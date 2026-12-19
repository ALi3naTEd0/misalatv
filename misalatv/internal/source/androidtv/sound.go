package androidtv

import (
	"math"
	"math/bits"
	"regexp"
	"strconv"
	"strings"
)

// soundCmd reads the box's audio outputs with their channels and how much
// each has sent. Only over ADB: MiSalaTV's app on the box runs audioCmd,
// which names the format alone.
const soundCmd = `cut -d' ' -f1 /proc/uptime; dumpsys media.audio_flinger | ` +
	`grep -E "Output thread|Standby: |HAL format: |^-? *Channel mask: |Frames written: |Tracks"`

var (
	reSoundID   = regexp.MustCompile(`^(0x[0-9a-f]+), name (\w+)`)
	reSoundMask = regexp.MustCompile(`Channel mask: 0x([0-9a-f]+)`)
	reSoundSent = regexp.MustCompile(`Frames written: (\d+)`)
)

// sound is the compressed audio the box sends the TV, as one read of it.
type sound struct {
	id       string // the output it goes through: a new one for each video
	channels int
	sent     int64   // bytes so far (a compressed output counts a byte a frame)
	uptime   float64 // the box's clock at the read
}

// parseSound finds the passthrough output with an active track in
// soundCmd's answer; ok is false when none plays.
func parseSound(out string) (s sound, ok bool) {
	first, rest, _ := strings.Cut(out, "\n")
	s.uptime, _ = strconv.ParseFloat(strings.TrimSpace(first), 64)
	for _, block := range reAnyThread.Split(rest, -1)[1:] {
		if name, _ := parseAudio("Output thread " + block); name == "" {
			continue
		}
		id := reSoundID.FindStringSubmatch(block)
		if id == nil {
			continue
		}
		s.id = id[1] + id[2]
		if m := reSoundMask.FindStringSubmatch(block); m != nil {
			mask, _ := strconv.ParseUint(m[1], 16, 32)
			s.channels = bits.OnesCount64(mask)
		}
		if m := reSoundSent.FindStringSubmatch(block); m != nil {
			s.sent, _ = strconv.ParseInt(m[1], 10, 64)
		}
		return s, true
	}
	return sound{}, false
}

// soundMeter measures the bitrate nobody says: what the output sent between
// two reads. These formats run at a constant, standard rate, so a measure
// counts only when it falls on one twice in a row: a pause or a buffer
// filling up does not.
type soundMeter struct {
	from     sound
	tried    int     // the rate of the last measure, 0 = none
	at       float64 // when it was last read (Unix seconds, this computer's)
	channels int
	kbps     int
}

// meterWindow is how long a measure runs, in seconds: the output takes its
// data in blocks, which over less time move the result too much.
const meterWindow = 14

func (m *soundMeter) read(out string, now float64) {
	s, ok := parseSound(out)
	if !ok {
		*m = soundMeter{}
		return
	}
	if s.id != m.from.id || s.sent < m.from.sent {
		*m = soundMeter{from: s}
	}
	m.at, m.channels = now, s.channels
	span := s.uptime - m.from.uptime
	if span < meterWindow {
		return
	}
	rate := standardRate(float64(s.sent-m.from.sent) * 8 / 1000 / span)
	if rate != 0 && rate == m.tried {
		m.kbps = rate
	}
	m.from, m.tried = s, rate
}

// standardRate is the Dolby Digital(+) or DTS bitrate kbps is, or 0.
func standardRate(kbps float64) int {
	for _, r := range []int{96, 128, 160, 192, 224, 256, 320, 384, 448, 512, 576, 640, 768, 1024, 1536} {
		if math.Abs(kbps-float64(r)) <= 0.035*float64(r) {
			return r
		}
	}
	return 0
}
