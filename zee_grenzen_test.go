package main

import (
	"encoding/json"
	"os"
	"testing"
)

// De browser, de server en de golfwacht moeten dezelfde grenzen gebruiken.
// src/zee-grenzen.json is de bron; deze test bewaakt de server.
func TestGrenzenZoalsInZeeGrenzen(t *testing.T) {
	b, err := os.ReadFile("src/zee-grenzen.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct{ Begrenzer, Waarschuwing float64 }
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	if g.Begrenzer != seaBegrenzer || g.Waarschuwing != seaWaarschuwing {
		t.Fatalf("zee-grenzen.json zegt %+v, de server %v en %v", g, seaBegrenzer, seaWaarschuwing)
	}
}
