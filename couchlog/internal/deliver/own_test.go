package deliver

import (
	"testing"

	"github.com/ALi3naTEd0/couchlog/internal/auth"
	"github.com/ALi3naTEd0/couchlog/internal/config"
	"github.com/ALi3naTEd0/couchlog/internal/sink/simkl"
)

func TestOwnSignInWins(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{Dir: dir, Sinks: []string{"simkl", "trakt"},
		Simkl: &config.Service{ClientID: "OLD", TokenFile: "/nowhere/token.json"}}
	if err := auth.Save(dir, &auth.Token{Service: "simkl", ClientID: "NEW", AccessToken: "x"}); err != nil {
		t.Fatal(err)
	}
	out, errs := Sinks(cfg)
	if len(out) != 1 || out[0].(*simkl.Simkl).ClientID != "NEW" {
		t.Fatalf("simkl from Couchlog's own sign-in: %+v %v", out, errs)
	}
	if len(errs) != 1 { // trakt: neither signed in here nor borrowed
		t.Fatalf("errs %v", errs)
	}
}
