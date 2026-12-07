package main

import "testing"

// Ook als de server voor de klas op 0.0.0.0 luistert, opent de browser een adres dat werkt.
func TestLokaalAdresVoorDeBrowser(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1:4175": "http://127.0.0.1:4175/",
		"0.0.0.0:4175":   "http://127.0.0.1:4175/",
		":8080":          "http://127.0.0.1:8080/",
		"[::]:4175":      "http://127.0.0.1:4175/",
		"onzin":          "http://127.0.0.1:4175/",
	} {
		if got := localURL(addr); got != want {
			t.Errorf("%q: %q, verwacht %q", addr, got, want)
		}
	}
}
