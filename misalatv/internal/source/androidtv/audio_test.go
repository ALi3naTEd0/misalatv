package androidtv

import "testing"

// What audioCmd prints on a Mi Box S. HBO Max playing: Dolby Digital+ in
// passthrough, with its track active.
const flingerDDP = `Output thread 0xf2cde030, name AudioOut_D, tid 538, type 0 (MIXER):
  Standby: no
  HAL format: 0x1 (AUDIO_FORMAT_PCM_16_BIT)
  5 Tracks of which 0 are active
Output thread 0xef54db70, name AudioOut_485, tid 12306, type 4 (OFFLOAD):
  Standby: no
  HAL format: 0xa000000 (AUDIO_FORMAT_E_AC3)
  1 Tracks of which 1 are active
			0xe853d000 00788   48000    0000003f      5 (AUDIO_FORMAT_PCM_FLOAT)
`

// YouTube playing after HBO: the offload output is still open, with no
// tracks; the sound goes through the mixer as PCM.
const flingerLeftOpen = `Output thread 0xf2cde030, name AudioOut_D, tid 538, type 0 (MIXER):
  Standby: no
  HAL format: 0x1 (AUDIO_FORMAT_PCM_16_BIT)
  5 Tracks of which 1 are active
- Output thread 0xef546dc0, name AudioOut_4D5, tid 8051, type 4 (OFFLOAD):
-   Standby: no
-   HAL format: 0xa000000 (AUDIO_FORMAT_E_AC3)
-   0 Tracks
`

func TestParseAudio(t *testing.T) {
	if got, ch := parseAudio(flingerDDP); got != "Dolby Digital+" || ch != 6 {
		t.Fatalf("got %q %d (Netflix, mask 0x3f = 5.1)", got, ch)
	}
	if got, _ := parseAudio(flingerLeftOpen); got != "" {
		t.Fatalf("an output with no tracks plays nothing: %q", got)
	}
}

func TestAudioOfTheAppInFront(t *testing.T) {
	metrics := ` 1700: {codec, (11-29 17:10:05.166), (com.wbd.stream, 0, 10080), (android.media.mediacodec.codec=c2.android.aac.decoder, android.media.mediacodec.encoder=0, android.media.mediacodec.mime=audio/mp4a-latm, android.media.mediacodec.mode=audio)}
 1766: {codec, (11-29 17:16:53.753), (com.wbd.stream, 0, 10080), (android.media.mediacodec.codec=c2.android.raw.decoder, android.media.mediacodec.encoder=0, android.media.mediacodec.mime=audio/raw, android.media.mediacodec.mode=audio)}
 1900: {codec, (11-30 02:10:00.000), (com.google.android.youtube.tv, 0, 10090), (android.media.mediacodec.codec=c2.android.opus.decoder, android.media.mediacodec.encoder=0, android.media.mediacodec.mime=audio/opus, android.media.mediacodec.mode=audio)}`
	r := &reader{audioByApp: parseAudioDecoders(metrics)}
	r.audio, r.audioCh = parseAudio(flingerLeftOpen)
	if got, _ := r.audioFor("com.google.android.youtube.tv"); got != "Opus" {
		t.Fatalf("YouTube: %q", got)
	}
	r.audio, r.audioCh = parseAudio(flingerDDP)
	if got, ch := r.audioFor("com.wbd.stream"); got != "Dolby Digital+" || ch != 6 {
		t.Fatalf("passthrough wins: %q", got)
	}
	if got, _ := r.audioFor("com.netflix.ninja"); got != "Dolby Digital+" {
		t.Fatalf("passthrough is what plays, whatever the app: %q", got)
	}
}

func TestSplitDescription(t *testing.T) {
	for in, want := range map[string][2]string{
		"A Father's Pain, Evil Lives Here: My Child the Killer, null":                                                                                      {"A Father's Pain", "Evil Lives Here: My Child the Killer"},
		"One Child in Heaven, One in Jail, Evil Lives Here: My Child the Killer, null":                                                                     {"One Child in Heaven, One in Jail", "Evil Lives Here: My Child the Killer"},
		"A Mermaid in Lisbon, Patrick Watson, Teresa Salgueiro, Attacca Quartet, null":                                                                     {"A Mermaid in Lisbon, Patrick Watson, Teresa Salgueiro", "Attacca Quartet"},
		"S03:E05 - Trent, null, Trent, 33 is a four-star chef who's served U.S. presidents and Hollywood stars. But as the child of alcoholics, he fights": {"S03:E05 - Trent", ""},
		"Ozark, Season 1, Wendy, a mother of two, moves":                                                                                                   {"Ozark", "Season 1"},
		"Stranger Things, null, null": {"Stranger Things", ""},
		"null, null, null":            {"", ""},
	} {
		if ti, su := splitDescription(in); ti != want[0] || su != want[1] {
			t.Errorf("%q → %q / %q", in, ti, su)
		}
	}
}

func TestAudioDecoderWithoutMime(t *testing.T) {
	// Prime Video on the Mi Box: the decoder's name, no mime
	got := parseAudioDecoders(` 1963: {codec, (12-05 00:27:14.832), (com.amazon.amazonvideo.livingroom, 0, 10047), (android.media.mediacodec.codec=c2.android.aac.decoder, android.media.mediacodec.lifetimeMs=177, android.media.mediacodec.mode=audio, android.media.mediacodec.secure=0)}
 1734: {codec, (12-05 00:18:37.648), (com.wbd.stream, 0, 10080), (android.media.mediacodec.codec=c2.android.raw.decoder, android.media.mediacodec.crypto=1, android.media.mediacodec.encoder=0, android.media.mediacodec.mode=audio)}`)
	if got["com.amazon.amazonvideo.livingroom"] != "AAC" {
		t.Fatalf("Prime: %v", got)
	}
	if _, ok := got["com.wbd.stream"]; ok {
		t.Fatalf("raw is passthrough, not a format: %v", got)
	}
}
