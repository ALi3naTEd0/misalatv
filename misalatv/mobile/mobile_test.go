package mobile

import (
	"encoding/json"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"net/http"
	"strings"
	"testing"
	"time"
)

// The TV starts MiSalaTV again on every boot, with the settings it saved.
func TestStartsAgain(t *testing.T) {
	listen = "127.0.0.1:17794"
	t.Setenv("MISALATV_TMDB_KEY", "")
	dir := t.TempDir()
	for i := 0; i < 2; i++ {
		if err := Start(dir, "America/Mexico_City", "test"); err != nil {
			t.Fatalf("start %d: %v", i+1, err)
		}
		Stop()
	}
}

func TestStartReportStop(t *testing.T) {
	listen = "127.0.0.1:17793"
	t.Setenv("MISALATV_TMDB_KEY", "")
	dir := t.TempDir()
	if err := Start(dir, "America/Mexico_City", "test"); err != nil {
		t.Fatal(err)
	}
	defer Stop()
	if time.Local.String() != "America/Mexico_City" {
		t.Fatalf("zone %s", time.Local)
	}
	if c := config.Default().Country(); c != "MX" {
		t.Fatalf("country %q from the TV's zone", c)
	}
	snap := `{"awake":true,"uptime_ms":70000,"sessions":[{"package":"com.tubitv","state":3,"position":5000,"speed":1,"updated":60000,"actions":895,"title":"Madre","subtitle":"Tubi"}]}`
	deadline := time.Now().Add(15 * time.Second)
	for {
		Report(snap) // the source starts a moment after Start
		resp, err := http.Get("http://" + listen + "/api/v1/now")
		if err == nil {
			var now struct {
				Sessions []struct {
					App  struct{ Name string }  `json:"app"`
					Hint struct{ Title string } `json:"hint"`
				} `json:"sessions"`
			}
			json.NewDecoder(resp.Body).Decode(&now)
			resp.Body.Close()
			if len(now.Sessions) > 0 && now.Sessions[0].App.Name == "Tubi" && strings.Contains(now.Sessions[0].Hint.Title, "Madre") {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the dashboard never showed Tubi playing (err %v)", err)
		}
		time.Sleep(300 * time.Millisecond)
	}
}
