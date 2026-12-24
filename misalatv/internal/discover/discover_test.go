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
	if !notRead("LG Electronics", "webOS TV") || !notRead("Roku", "Express") || notRead("Xiaomi", "MIBOX4") || notRead("Amazon", "AFTMM") {
		t.Error("TVs MiSalaTV does not read are left out, boxes are not")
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
