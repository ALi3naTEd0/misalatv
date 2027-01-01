package prime

import "testing"

// Only Amazon's own shops count as its sites: a session's cookies go there.
func TestAmazonSite(t *testing.T) {
	for host, want := range map[string]string{
		"www.amazon.com.mx": "amazon.com.mx", "amazon.co.uk": "amazon.co.uk", "WWW.Amazon.de": "amazon.de", "www.amazon.com": "amazon.com",
		"amazon.evil.com": "", "amazon.evil": "", "amazon.com.evil.io": "", "amazon.com/x": "", "notamazon.com": "", "": "",
	} {
		if got := AmazonSite(host); got != want {
			t.Errorf("AmazonSite(%q) = %q, want %q", host, got, want)
		}
	}
}
