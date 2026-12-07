package main

import "testing"

// De browser gebruikt de loopbackvariant van het adres waarop Getij luistert.
func TestLokaalAdresVoorDeBrowser(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1:4175": "http://127.0.0.1:4175/",
		"0.0.0.0:4175":   "http://127.0.0.1:4175/",
		":8080":          "http://127.0.0.1:8080/",
		"[::]:4175":      "http://[::1]:4175/",
		"[::1]:4197":     "http://[::1]:4197/",
		"onzin":          "http://127.0.0.1:4175/",
	} {
		if got := localURL(addr); got != want {
			t.Errorf("%q: %q, verwacht %q", addr, got, want)
		}
	}
}
