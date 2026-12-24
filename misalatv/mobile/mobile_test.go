package mobile

import (
	"encoding/json"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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
	// another app on the TV reaches 127.0.0.1 too: without the app's key it
	// is not the owner
	key, err := os.ReadFile(filepath.Join(dir, LocalKeyFile))
	if err != nil || len(key) < 32 {
		t.Fatalf("no local key: %v", err)
	}
	if fi, _ := os.Stat(filepath.Join(dir, LocalKeyFile)); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("local key mode %v", fi.Mode().Perm())
	}
	if resp, err := http.Get("http://" + listen + "/api/v1/now"); err == nil {
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("another app on the TV got %d", resp.StatusCode)
		}
	}
	next := false // the next episode, in the same app
	snap := `{"awake":true,"uptime_ms":70000,"sessions":[{"package":"com.tubitv","state":3,"position":5000,"speed":1,"updated":60000,"actions":895,"title":"Madre","subtitle":"Tubi"}]}`
	deadline := time.Now().Add(15 * time.Second)
	for {
		Report(snap) // the source starts a moment after Start
		req, _ := http.NewRequest("GET", "http://"+listen+"/api/v1/now", nil)
		req.Header.Set("X-MiSalaTV-Local", string(key))
		resp, err := http.DefaultClient.Do(req)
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
				next = true // without "local" in the kinds that split by title, it stayed on this one
				snap = strings.Replace(strings.Replace(snap, "Madre", "Padre", 1), `"position":5000`, `"position":0`, 1)
			}
			if next && len(now.Sessions) > 0 && strings.Contains(now.Sessions[0].Hint.Title, "Padre") {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the dashboard never showed Tubi playing (the first one seen: %v; err %v)", next, err)
		}
		time.Sleep(300 * time.Millisecond)
	}
}
