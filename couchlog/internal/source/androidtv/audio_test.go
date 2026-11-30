package androidtv

import "testing"

// From a Mi Box S playing HBO Max: Dolby Digital+ in passthrough.
const flingerDDP = `Output thread 0xef54db70, name AudioOut_485, tid 12306, type 4 (OFFLOAD):
  I/O handle: 1157
  Standby: no
  Sample rate: 48000 Hz
  HAL frame count: 5120
  HAL format: 0xa000000 (AUDIO_FORMAT_E_AC3)
  HAL buffer size: 5120 bytes
`

func TestParseAudio(t *testing.T) {
	if got := parseAudio(flingerDDP); got != "Dolby Digital+" {
		t.Fatalf("got %q", got)
	}
	standby := `Output thread 0x1, name AudioOut_9, tid 1, type 1 (DIRECT):
  I/O handle: 9
  Standby: yes
  Sample rate: 48000 Hz
  HAL frame count: 5120
  HAL format: 0x9000000 (AUDIO_FORMAT_AC3)
`
	if got := parseAudio(standby + flingerDDP); got != "Dolby Digital+" {
		t.Fatalf("a thread in standby is not what plays: %q", got)
	}
	if got := parseAudio(standby); got != "" {
		t.Fatalf("nothing plays: %q", got)
	}
}

func TestSplitDescription(t *testing.T) {
	for in, want := range map[string][2]string{
		"A Father's Pain, Evil Lives Here: My Child the Killer, null":                  {"A Father's Pain", "Evil Lives Here: My Child the Killer"},
		"One Child in Heaven, One in Jail, Evil Lives Here: My Child the Killer, null": {"One Child in Heaven, One in Jail", "Evil Lives Here: My Child the Killer"},
		"A Mermaid in Lisbon, Patrick Watson, Teresa Salgueiro, Attacca Quartet, null": {"A Mermaid in Lisbon, Patrick Watson, Teresa Salgueiro", "Attacca Quartet"},
		"Stranger Things, null, null":                                                  {"Stranger Things", ""},
		"null, null, null":                                                             {"", ""},
	} {
		if ti, su := splitDescription(in); ti != want[0] || su != want[1] {
			t.Errorf("%q → %q / %q", in, ti, su)
		}
	}
}
