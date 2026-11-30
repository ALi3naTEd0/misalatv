package webos

import (
	"context"
	"testing"

	"github.com/ALi3naTEd0/couchlog/internal/source"
)

func finder(c ...source.Candidate) func(context.Context) []source.Candidate {
	return func(context.Context) []source.Candidate { return c }
}

func TestLookFindsTheTVByItsUUID(t *testing.T) {
	ctx := context.Background()
	s := &Source{Host: "192.168.1.220", ID: "aaaa",
		Find: finder(source.Candidate{Host: "192.168.1.40", ID: "bbbb"}, source.Candidate{Host: "192.168.1.77", ID: "AAAA"})}
	if h := s.look(ctx); h != "192.168.1.77" {
		t.Fatalf("got %q", h)
	}
	// another LG only: not ours
	s.Find = finder(source.Candidate{Host: "192.168.1.40", ID: "bbbb"})
	if h := s.look(ctx); h != "" {
		t.Fatalf("took another TV: %q", h)
	}
	// it answers where it was: just not ready yet
	s.Find = finder(source.Candidate{Host: "192.168.1.220", ID: "aaaa"})
	if h := s.look(ctx); h != "" {
		t.Fatalf("moved for nothing: %q", h)
	}
}

func TestLookWithoutUUIDTakesTheOnlyLG(t *testing.T) {
	ctx := context.Background()
	s := &Source{Host: "192.168.1.220", Find: finder(source.Candidate{Host: "192.168.1.77", ID: "aaaa"})}
	if h := s.look(ctx); h != "192.168.1.77" {
		t.Fatalf("got %q", h)
	}
	s.Find = finder(source.Candidate{Host: "192.168.1.77"}, source.Candidate{Host: "192.168.1.78"})
	if h := s.look(ctx); h != "" {
		t.Fatalf("guessed between two TVs: %q", h)
	}
}

func TestLearnReportsTheUUIDAndNewHost(t *testing.T) {
	var got [][2]string
	s := &Source{Host: "192.168.1.77", Find: finder(source.Candidate{Host: "192.168.1.77", ID: "aaaa"}),
		Moved: func(h, id string) { got = append(got, [2]string{h, id}) }}
	saved := "192.168.1.220"
	s.learn(context.Background(), &saved)
	s.learn(context.Background(), &saved) // nothing new the second time
	if len(got) != 1 || got[0] != [2]string{"192.168.1.77", "aaaa"} || s.ID != "aaaa" || saved != "192.168.1.77" {
		t.Fatalf("%v id=%q saved=%q", got, s.ID, saved)
	}
}
