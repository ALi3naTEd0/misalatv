package api

import (
	"testing"
	"time"
)

// "Is it worth what you pay?": unused, barely used, or each hour far
// dearer than the cheapest one you pay for. Shared and free services have
// no price and never show; nor does anything before two weeks of history.
func TestReview(t *testing.T) {
	now := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)
	first := now.AddDate(0, -2, 0)
	f := func(v float64) *float64 { return &v }
	month := func(m float64) *Price { return &Price{Amount: m, Currency: "MXN", Period: "month", Monthly: m} }
	in := &Insights{Days: 30, FirstSeen: &first, Services: []ServiceHours{
		{ServiceInfo: ServiceInfo{Key: "hbomax", Name: "HBO Max"}, Hours: 21.3, Price: month(215), PerHour: f(9.96)},
		{ServiceInfo: ServiceInfo{Key: "netflix", Name: "Netflix"}, Hours: 8.6, Price: month(389), PerHour: f(44.64)},
		{ServiceInfo: ServiceInfo{Key: "mubi", Name: "MUBI"}, Hours: 1.5, Price: month(129), PerHour: f(86)},
		{ServiceInfo: ServiceInfo{Key: "paramount", Name: "Paramount+"}, Price: month(99)},
		{ServiceInfo: ServiceInfo{Key: "prime", Name: "Prime Video"}, Hours: 0.5}, // shared: no price
		{ServiceInfo: ServiceInfo{Key: "tubi", Name: "Tubi", Free: "ads"}, Hours: 6.5},
	}}
	last := map[string]time.Time{"paramount": now.AddDate(0, 0, -50)}
	got := review(in, last, now)
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	if got[0].Key != "paramount" || got[0].Verdict != "unused" || got[0].LastUsed == nil {
		t.Errorf("first: %+v", got[0])
	}
	if got[1].Key != "mubi" || got[1].Verdict != "little" {
		t.Errorf("second: %+v", got[1])
	}
	if got[2].Key != "netflix" || got[2].Verdict != "pricey" || got[2].Than.Key != "hbomax" || got[2].Times != 4.5 {
		t.Errorf("third: %+v", got[2])
	}
	// too soon to judge
	recent := now.AddDate(0, 0, -5)
	in.FirstSeen = &recent
	if r := review(in, last, now); r != nil {
		t.Errorf("judged after 5 days: %+v", r)
	}
	// another period is not a month
	in.FirstSeen, in.Days = &first, 7
	if r := review(in, last, now); r != nil {
		t.Errorf("judged a week: %+v", r)
	}
}

func TestNotAService(t *testing.T) {
	for app, want := range map[string]bool{"com.justwatch.justwatch": true, "com.google.android.tvlauncher": true,
		"com.netflix.ninja": false, "com.amazon.amazonvideo.livingroom": false, "youtube.leanback.v4": false} {
		if notAService(app) != want {
			t.Errorf("%s: %v", app, !want)
		}
	}
}
