package golfwacht

import (
	"encoding/json"
	"os"
	"testing"
)

// De golfwacht moet dezelfde grenzen gebruiken als de browser en de server.
// src/zee-grenzen.json is de bron. Hoe de niveaus ervan afhangen:
//   - let op: onder de waarschuwingsgrens van het scherm;
//   - begrensd: op de begrenzer (plus de hysterese, want de vrije hoogte
//     zakt nooit onder de begrenzer);
//   - golfzone: de hoogst mogelijke golf zou de begrenzer laten ingrijpen.
func TestGrenzenZoalsInZeeGrenzen(t *testing.T) {
	b, err := os.ReadFile("../../src/zee-grenzen.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct{ Begrenzer, Waarschuwing float64 }
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	z := ZeeGrenzen
	if z.LetOp != g.Waarschuwing || z.Golfzone != g.Begrenzer || z.Begrensd != g.Begrenzer+z.Hysterese {
		t.Fatalf("zee-grenzen.json zegt %+v, de golfwacht %+v", g, z)
	}
	if !(z.Begrensd < z.Gevaar && z.Gevaar < z.LetOp) {
		t.Fatalf("de niveaus liggen niet in volgorde: %+v", z)
	}
}
