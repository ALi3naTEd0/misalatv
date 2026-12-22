package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Plezy plays your Plex library: its hours are Plex's, and nothing asks for
// its price.
func TestPlezyIsPlex(t *testing.T) {
	if got := ServiceOf("com.edde746.plezy", "Plezy"); got.Key != "plex" || got.Free != "library" {
		t.Errorf("%+v", got)
	}
}

// A plan on top of something free is never asked about nor held against the
// others: Plex Pass over your own files makes an hour of anything look dear.
func TestPaidPlanOnFree(t *testing.T) {
	for key, plan := range map[string]string{"plex": "Plex Pass", "emby": "Emby Premiere", "youtube": "YouTube Premium", "vix": "ViX Premium", "tubi": "", "jellyfin": "", "kodi": ""} {
		if got, ok := knownInfo(key); !ok || got.Free == "" || got.Plan != plan {
			t.Errorf("%s: %+v", key, got)
		}
	}
	now := time.Now()
	first := now.AddDate(0, -2, 0)
	f := func(v float64) *float64 { return &v }
	plex, _ := knownInfo("plex")
	in := &Insights{Days: 30, FirstSeen: &first, Services: []ServiceHours{
		{ServiceInfo: plex, Hours: 72, Price: &Price{Monthly: 130}, PerHour: f(1.8)},
		{ServiceInfo: ServiceInfo{Key: "hbomax"}, Hours: 49, Price: &Price{Monthly: 215}, PerHour: f(4.6)},
	}}
	if got := review(in, nil, now); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	in.Services[0].Hours, in.Services[0].PerHour = 0, nil
	if got := review(in, nil, now); len(got) != 1 || got[0].Verdict != "unused" {
		t.Errorf("an unused plan is not told: %+v", got)
	}
}

// Plex Pass bought for life is kept as that, with no price, until you say
// you pay for it.
func TestLifetimePlan(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a := &API{Store: st, Now: time.Now}
	plex := func(body string) (row ServiceRow) {
		t.Helper()
		do(a, "PUT", "/api/v1/services/plex", `{"price":130,"currency":"MXN"}`)
		if rec := do(a, "PUT", "/api/v1/services/plex", body); rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var out Services
		json.Unmarshal(do(a, "GET", "/api/v1/services", "").Body.Bytes(), &out)
		for _, s := range out.Services {
			if s.Key == "plex" {
				return s
			}
		}
		return row
	}
	if s := plex(`{"price":0,"lifetime":true}`); !s.Lifetime || s.Price != nil || s.Plan != "Plex Pass" {
		t.Errorf("for life: %+v", s)
	}
	if s := plex(`{"price":70,"currency":"USD","period":"year"}`); s.Lifetime || s.Price == nil {
		t.Errorf("paid by the year: %+v", s)
	}
}
