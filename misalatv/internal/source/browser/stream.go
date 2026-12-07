package browser

import "strings"

// The stream's types, as the page declares them to the browser when it sets
// up playback (a MIME type with its codecs, RFC 6381):
// 'video/mp4; codecs="hvc1.2.4.L150.B0"', 'audio/mp4; codecs="ec-3"'.

// codec is the first codec a type names, lower case: "hvc1.2.4.l150.b0".
func codec(typ string) string {
	_, params, ok := strings.Cut(typ, ";")
	if !ok {
		return ""
	}
	for _, p := range strings.Split(params, ";") {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		if !strings.EqualFold(k, "codecs") {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		first, _, _ := strings.Cut(v, ",")
		return strings.ToLower(strings.TrimSpace(first))
	}
	return ""
}

// videoCodec reads a video type: the codec's name, and its dynamic range
// when the codec string says it (Dolby Vision; VP9 and AV1 give their
// transfer function; 8-bit is SDR). HEVC 10-bit is HDR10 or HLG or just
// 10-bit SDR, which its string does not tell: hdr is "" then.
func videoCodec(typ string) (name, hdr string) {
	c := codec(typ)
	parts := strings.Split(c, ".")
	part := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}
		return ""
	}
	// transfer: 16 is PQ (HDR10), 18 HLG; depth "08" is SDR
	dynamic := func(depth, transfer string) string {
		switch {
		case transfer == "16":
			return "HDR10"
		case transfer == "18":
			return "HLG"
		case depth == "08":
			return "SDR"
		}
		return ""
	}
	switch parts[0] {
	case "avc1", "avc3":
		return "H.264", "SDR"
	case "hvc1", "hev1":
		if part(1) == "1" { // Main: 8-bit
			return "HEVC", "SDR"
		}
		return "HEVC", ""
	case "dvh1", "dvhe", "dav1", "dva1", "dvav":
		return "Dolby Vision", "DV"
	case "vp09":
		return "VP9", dynamic(part(3), part(6))
	case "vp9", "vp9.0":
		return "VP9", "SDR"
	case "vp8":
		return "VP8", "SDR"
	case "av01":
		return "AV1", dynamic(part(3), part(7))
	}
	return "", ""
}

// audioCodec names an audio type's codec as the TVs' are named.
func audioCodec(typ string) string {
	c := codec(typ)
	switch {
	case c == "ec-3" || c == "mp4a.a6":
		return "Dolby Digital+"
	case c == "ac-3" || c == "mp4a.a5":
		return "Dolby Digital"
	case c == "ac-4":
		return "Dolby AC-4"
	case c == "mp4a.69" || c == "mp4a.6b" || c == "mp3" || c == "mp4a.40.34":
		return "MP3"
	case strings.HasPrefix(c, "mp4a"):
		return "AAC"
	case c == "opus":
		return "Opus"
	case c == "vorbis":
		return "Vorbis"
	case c == "flac":
		return "FLAC"
	case strings.HasPrefix(c, "dts"):
		return "DTS"
	case c == "mhm1" || c == "mha1":
		return "MPEG-H"
	}
	return ""
}
