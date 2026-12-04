package identify

import "testing"

func TestServiceOfProvider(t *testing.T) {
	for name, want := range map[string]string{
		"Amazon Prime Video": "prime", "Amazon Prime Video with Ads": "prime", "Netflix Standard with Ads": "netflix",
		"Netflix Kids": "netflix", "HBO Max": "hbo", "Max": "hbo", "Paramount Plus Premium": "paramount",
		"Paramount Plus Basic with Ads": "paramount", "VIX ": "vix", "Disney Plus": "disney", "Apple TV": "appletv",
		"HBO Max Amazon Channel": "", "Apple TV Store": "", "Amazon Video": "", "HBO Max on U-Next": "",
		"Disney+ Hotstar": "", "Premiere Max": "", "Amazon Prime Video Free with Ads": "", "Paramount+ Amazon Channel": "",
	} {
		if got := ServiceOfProvider(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}
