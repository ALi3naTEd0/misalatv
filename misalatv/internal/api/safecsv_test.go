package api

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestSafeCSV(t *testing.T) {
	var b strings.Builder
	w := safeCSV{csv.NewWriter(&b)}
	if err := w.Write([]string{"=A1", "  =A1", "@x", "Dune", " Dune", "", "  "}); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	if got, want := b.String(), "'=A1,'  =A1,'@x,Dune,\" Dune\",,\"  \"\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
