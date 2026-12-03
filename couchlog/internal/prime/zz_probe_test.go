package prime

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/ALi3naTEd0/couchlog/internal/chromium"
)

func TestZZBrowser(t *testing.T) {
	if os.Getenv("ZZ") == "" {
		t.Skip()
	}
	bin, _ := chromium.Find()
	ck, err := chromium.ReadCookies(context.Background(), bin, os.ExpandEnv("$HOME/.config/couchlog/prime-browser"), "primevideo.com")
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := LoadSaved(os.ExpandEnv("$HOME/.config/couchlog/prime-session.json"))
	for _, k := range []string{"at-main-av", "sess-at-main-av", "session-token", "x-main-av", "av-profile", "session-id"} {
		fmt.Println(k, "same as saved:", saved.Cookies[k] == ck[k], "len", len(ck[k]))
	}
	c := &Client{Cookies: func() (map[string]string, error) { return ck, nil }}
	ps, err := c.Profiles(context.Background())
	fmt.Println("browser profile session:", ps, err)
}
