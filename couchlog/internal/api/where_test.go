package api

import (
	"testing"

	"github.com/ALi3naTEd0/couchlog/internal/identify"
)

// Every country at once, by service: yours first, then what streams in
// the most countries; ads count as free and rent as buy, once each.
func TestWhereTo(t *testing.T) {
	got := map[string]identify.Where{
		"US": {Link: "u", Offers: []identify.Offer{{Provider: 15, Name: "Hulu", How: "stream"}, {Provider: 10, Name: "Amazon Video", How: "rent"}, {Provider: 10, Name: "Amazon Video", How: "buy"}}},
		"GB": {Offers: []identify.Offer{{Provider: 337, Name: "Disney Plus", How: "stream"}, {Provider: 300, Name: "Pluto TV", How: "ads"}}},
		"CA": {Offers: []identify.Offer{{Provider: 337, Name: "Disney Plus", How: "stream"}}},
		"JP": {Offers: []identify.Offer{{Provider: 9, Name: "Amazon Prime Video", How: "stream"}}},
		"DE": {Offers: []identify.Offer{{Provider: 119, Name: "Amazon Prime Video", How: "stream"}}},
	}
	w := whereTo(got, "MX", map[int]bool{15: true, 9: true})
	if len(w.Rows) != 5 || w.Rows[0].Name != "Amazon Prime Video" || !w.Rows[0].Yours || len(w.Rows[0].Stream) != 2 || w.Rows[1].Name != "Hulu" || w.Rows[2].Name != "Disney Plus" {
		t.Fatalf("%+v", w.Rows)
	}
	if d := w.Rows[2].Stream; len(d) != 2 || d[0] != "CA" || d[1] != "GB" {
		t.Errorf("disney %v", d)
	}
	for _, r := range w.Rows {
		if r.Name == "Amazon Video" && (len(r.Buy) != 1 || len(r.Stream) != 0) {
			t.Errorf("amazon %+v", r)
		}
		if r.Name == "Pluto TV" && len(r.Free) != 1 {
			t.Errorf("pluto %+v", r)
		}
	}
	if w.Links["US"] != "u" || w.Region != "MX" {
		t.Errorf("%+v", w)
	}
}
