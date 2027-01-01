package api

import (
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

// Every country at once, by service: yours first, then what streams in
// the most countries; ads count as free and rent as buy, once each.
func TestWhereTo(t *testing.T) {
	got := map[string]identify.Where{
		"US": {Link: "u", Offers: []identify.Offer{{Provider: 15, Name: "Hulu", How: "stream"}, {Provider: 10, Name: "Amazon Video", How: "rent"}, {Provider: 10, Name: "Amazon Video", How: "buy"}}},
		"GB": {Offers: []identify.Offer{{Provider: 337, Name: "Disney Plus", How: "stream"}, {Provider: 300, Name: "Pluto TV", How: "ads"}}},
		"CA": {Offers: []identify.Offer{{Provider: 337, Name: "Disney Plus", How: "stream"}}},
		"JP": {Offers: []identify.Offer{{Provider: 9, Name: "Amazon Prime Video", How: "stream"}}},
		"DE": {Offers: []identify.Offer{{Provider: 119, Name: "Amazon Prime Video", How: "stream"}, {Provider: 2100, Name: "Amazon Prime Video with Ads", How: "stream"}, {Provider: 1825, Name: "HBO Max Amazon Channel", How: "stream"}}},
	}
	w := whereTo(got, "MX", map[int]bool{15: true, 9: true})
	if len(w.Rows) != 7 || w.Rows[0].Name != "Amazon Prime Video" || !w.Rows[0].Yours || len(w.Rows[0].Stream) != 2 || w.Rows[2].Name != "Hulu" || w.Rows[3].Name != "Disney Plus" {
		t.Fatalf("%+v", w.Rows)
	}
	if d := w.Rows[3].Stream; len(d) != 2 || d[0] != "CA" || d[1] != "GB" {
		t.Errorf("disney %v", d)
	}
	for _, r := range w.Rows {
		if r.Name == "Amazon Video" && (len(r.Buy) != 1 || len(r.Stream) != 0) {
			t.Errorf("amazon %+v", r)
		}
		if r.Name == "Amazon Prime Video with Ads" && !r.Yours {
			t.Errorf("a Prime plan is not yours: %+v", r)
		}
		if r.Name == "HBO Max Amazon Channel" && r.Yours {
			t.Errorf("a channel inside Prime counts as yours: %+v", r)
		}
		if r.Name == "Pluto TV" && len(r.Free) != 1 {
			t.Errorf("pluto %+v", r)
		}
	}
	if w.Links["US"] != "u" || w.Region != "MX" {
		t.Errorf("%+v", w)
	}
}

// A country VPNs have no servers in (Guernsey) is listed, but is never
// where you would watch: not in the queue, nor in the list "with a VPN".
func TestNoVPNCountries(t *testing.T) {
	prime := func(cs ...string) map[string]identify.Where {
		got := map[string]identify.Where{}
		for _, c := range cs {
			got[c] = identify.Where{Offers: []identify.Offer{{Provider: 9, Name: "Amazon Prime Video", How: "stream"}}}
		}
		return got
	}
	mine := map[int]bool{9: true}
	w := whereTo(prime("GG"), "MX", mine)
	if len(w.NoVPN) != 1 || w.NoVPN[0] != "GG" || len(w.Rows) != 1 || w.Rows[0].Stream[0] != "GG" {
		t.Errorf("%+v", w)
	}
	if p := bestPlace(w, false, true); p != nil {
		t.Errorf("queued for Guernsey: %+v", p)
	}
	if p := bestPlace(whereTo(prime("GG", "JP"), "MX", mine), false, true); p == nil || p.Country != "JP" {
		t.Errorf("not the one a VPN reaches: %+v", p)
	}
	home := whereTo(prime("GG"), "GG", mine)
	if p := bestPlace(home, false, true); p == nil || p.VPN || len(home.NoVPN) != 0 {
		t.Errorf("at home in Guernsey: %+v %v", p, home.NoVPN)
	}
	if cs := elsewhere(map[string][]int{"GG": {9}, "JP": {9}}, "MX", []int{9}); len(cs) != 1 || cs[0] != "JP" {
		t.Errorf("list %v", cs)
	}
}
