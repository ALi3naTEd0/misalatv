package config

import "testing"

func TestExampleLoads(t *testing.T) {
	c, err := Load("../../config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Devices) != 1 || c.Plex == nil || c.Simkl == nil || len(c.Sinks) != 2 {
		t.Fatalf("unexpected: %+v", c)
	}
}
