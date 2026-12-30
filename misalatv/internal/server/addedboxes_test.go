package server

import (
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/config"
)

func TestABoxWithKodiKeepsItsName(t *testing.T) {
	have := addedBoxes([]config.Device{
		{Kind: "androidtv", Name: "Android TV", Host: "192.168.1.9:5555"},
		{Kind: "kodi", Name: "Kodi", Host: "192.168.1.9:8080"},
		{Kind: "kodi", Name: "Kodi 2", Host: "192.168.1.8:8080"},
	})
	if have["192.168.1.9"] != "Android TV" || len(have) != 1 {
		t.Fatalf("%v", have)
	}
}
