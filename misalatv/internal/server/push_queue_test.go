package server

import (
	"context"
	"net/http"
	"testing"
)

// A title of the queue that left its place is told once, again only if it
// moves somewhere else, and not because one look failed.
func TestQueueNotices(t *testing.T) {
	answer := ""
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(answer)) })
	var seen pushSeen
	ask := func(a string) (texts []string) {
		answer = a
		next := seen
		for _, n := range queueNotices(context.Background(), h, seen, &next) {
			texts = append(texts, n.Title+" | "+n.Text)
		}
		seen = next
		return texts
	}
	const jp = `"kind":"movie","tmdb":1,"title":"Film","place":{"service":"Netflix","country":"JP"}`
	for i, c := range []struct{ in, want string }{
		{`[{` + jp + `}]`, ""},
		{`[{` + jp + `,"gone":true,"instead":{"service":"Netflix","country":"GB"}}]`, "Your queue: Film | No longer on Netflix (JP). Now on Netflix (GB)"},
		{`[{` + jp + `,"gone":true,"instead":{"service":"Netflix","country":"GB"}}]`, ""},
		{`[{` + jp + `,"unknown":true}]`, ""},
		{`[{` + jp + `,"gone":true,"instead":{"service":"Netflix","country":"GB"}}]`, ""},
		{`[{` + jp + `,"gone":true}]`, "Your queue: Film | No longer on Netflix (JP)"},
		{`[{` + jp + `,"instead":{"service":"Netflix","country":"MX"}}]`, "Your queue: Film | Now on Netflix (MX): no VPN needed"},
	} {
		got := ask(c.in)
		if (c.want == "" && len(got) != 0) || (c.want != "" && (len(got) != 1 || got[0] != c.want)) {
			t.Errorf("%d: %q, want %q", i, got, c.want)
		}
	}
}
