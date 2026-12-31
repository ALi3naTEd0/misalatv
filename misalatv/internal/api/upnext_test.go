package api

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

// airDates is fakeCatalog with the air dates of episodes 4 and 5.
type airDates struct {
	fakeCatalog
	four, five string
}

func (c airDates) Season(ctx context.Context, show, season int) ([]identify.Episode, error) {
	eps, err := c.fakeCatalog.Season(ctx, show, season)
	eps = append([]identify.Episode(nil), eps...)
	for i := range eps {
		switch eps[i].Number {
		case 4:
			eps[i].AirDate = c.four
		case 5:
			eps[i].AirDate = c.five
		}
	}
	return eps, err
}

// An episode TMDB lists before it is out is not next to watch.
func TestUpNextWaitsForTheEpisodeToBeOut(t *testing.T) {
	for _, c := range []struct {
		name       string
		four, five func(a *API) string
		shown      bool
	}{
		{"out", in(-9), in(-2), true},
		{"out today", in(-7), in(0), true},
		{"announced", in(-7), in(7), false},
		{"listed without a date", in(-7), undated, false},
		{"a show with no dates", undated, undated, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, _, _ := rig(t)
			a.Ident.Catalog = airDates{four: c.four(a), five: c.five(a)}
			if rec := do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"tv","tmdb":277831,"season":1,"episodes":[4]}`); rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			var up []UpNext
			json.Unmarshal(do(a, "GET", "/api/v1/upnext", "").Body.Bytes(), &up)
			if (len(up) == 1) != c.shown {
				t.Errorf("up next %+v, shown should be %v", up, c.shown)
			}
		})
	}
}

func in(days int) func(*API) string {
	return func(a *API) string { return a.now().AddDate(0, 0, days).Format("2006-01-02") }
}

func undated(*API) string { return "" }
