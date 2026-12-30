package discover

import (
	"testing"
)

func TestParseDIALAnswer(t *testing.T) {
	b := []byte("HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nLOCATION: http://192.168.1.220:1528/dd.xml\r\n" +
		"ST: urn:dial-multiscreen-org:service:dial:1\r\n\r\n")
	r, ok := parseResponse(b)
	if !ok || r.st != stDIAL || hostOf(r.location, nil) != "192.168.1.220" {
		t.Fatalf("%+v %v", r, ok)
	}
	if _, ok := parseResponse([]byte("NOTIFY * HTTP/1.1\r\n\r\n")); ok {
		t.Error("a NOTIFY is not an answer")
	}
}

func TestOnlyWhatMiSalaTVReadsIsShown(t *testing.T) {
	for _, d := range []struct {
		name, mfr, model, server string
		out                      bool
	}{
		{"[LG] webOS TV UA7510PSC", "LG", "65UA7510PSC.BWMYLKR", "WebOS/1.5 UPnP/1.0 webOSTV/1.0", true},
		{"Sala", "LG", "65UA7510PSC.BWMYLKR", "", true},
		{"TV", "LG Electronics", "OLED65C1PUB", "", true},
		{"TV", "Samsung Electronics", "QN65Q80", "SHP, UPnP/1.0, Samsung UPnP SDK/1.0", true},
		{"Express", "Roku", "3930X", "", true},
		{"Gordo", "Xiaomi", "MiTV-AFKR0", "Linux/5.15.192-android14, UPnP/1.0, Chromecast/1.6.18", false},
		{"Next to the LG", "Sony", "BRAVIA 4K", "", false},
		{"Fire TV", "Amazon", "AFTMM", "", false},
		{"", "", "", "", false}, // it did not say: shown, not hidden
	} {
		if got := notRead(d.name, d.mfr, d.model, d.server); got != d.out {
			t.Errorf("%+v: left out %v", d, got)
		}
	}
}

func TestTunnelsAreNotTheHomeNetwork(t *testing.T) {
	for _, n := range []string{"tun0", "wg0", "proton0", "mullvad-wg", "nordlynx"} {
		if !isTunnel(n) {
			t.Errorf("%s is a VPN", n)
		}
	}
	for _, n := range []string{"eno1", "wlan0", "enp5s0", "wlp3s0"} {
		if isTunnel(n) {
			t.Errorf("%s is the home network", n)
		}
	}
}
