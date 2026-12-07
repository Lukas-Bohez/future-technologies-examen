package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// De parkeersensor van de golfwacht ziet ook wat naast de drone staat: een
// boomstam of rotswand opzij telt, niet enkel wat eronder ligt.
func TestNabijZietObstakelOpzij(t *testing.T) {
	if len(seaCoast.Solids) == 0 {
		t.Fatal("geen bomen of rotsen in de kaart")
	}
	for i, s := range seaCoast.Solids {
		midden := (s.Bottom + s.Top) / 2
		for _, opzij := range []float64{3, 1.5, .8, .3} {
			// Rechts van het obstakel, op halve hoogte. De afstand is die tot de
			// rand van de drone (droneOpzij), en iets anders kan nog dichter zijn.
			d := seaCoast.nearest(s.X+s.HX+droneOpzij+opzij, midden, s.Z)
			if d > opzij+1e-9 {
				t.Fatalf("obstakel %d, %.1f m opzij: nearest %.2f", i, opzij, d)
			}
		}
	}
}

// Boven vlakke grond meet nearest hetzelfde als de vrije hoogte eronder, zodat
// land en zee even vroeg waarschuwen.
func TestNabijBovenDeGrond(t *testing.T) {
	gevonden := false
	for x := seaCoast.Bounds.MinX + 10; x < seaCoast.Bounds.MaxX-10 && !gevonden; x += seaCoast.Tile {
		for z := seaCoast.Shore + 10; z < seaCoast.Bounds.MaxZ-10 && !gevonden; z += seaCoast.Tile {
			g := seaCoast.ground(x, z)
			y := g + 1.5
			if math.IsInf(g, -1) || seaCoast.blocked(x, y, z) {
				continue
			}
			gevonden = true
			if d := seaCoast.nearest(x, y, z); d > 1.5-droneHoogte+1e-9 {
				t.Fatalf("1,5 m boven de grond: nearest %.2f", d)
			}
		}
	}
	if !gevonden {
		t.Fatal("geen grond gevonden om boven te hangen")
	}
}

// Boven open zee is er niets in de buurt: dan bepalen de golven alleen (Gap).
func TestNabijBovenOpenZee(t *testing.T) {
	z := seaCoast.Shore - 3*nabijBereik
	for _, s := range seaCoast.Solids {
		if math.Abs(s.Z-z) < 2*nabijBereik {
			t.Skip("er staat iets in zee; kies een andere plek")
		}
	}
	if d := seaCoast.nearest(0, 3, z); d != nabijBereik {
		t.Fatalf("open zee: %.2f, wil %v", d, nabijBereik)
	}
}

// Enkel wie vliegt krijgt Nabij, en het past altijd in JSON (geen Inf of NaN).
func TestNabijInHetFrame(t *testing.T) {
	p := &seaPilot{seaPlayer: seaPlayer{seaPose: seaPose{Mode: "vlucht", X: 0, Y: 3, Z: seaCoast.Shore + 4}}}
	pose := p.snapshot(0)
	if pose.Nabij <= 0 || pose.Nabij > nabijBereik {
		t.Fatalf("Nabij %.2f", pose.Nabij)
	}
	if b, err := json.Marshal(pose); err != nil || !strings.Contains(string(b), `"Nabij":`) {
		t.Fatalf("json: %s %v", b, err)
	}
	p.Mode = "dek"
	if n := p.snapshot(0).Nabij; n != 0 {
		t.Fatalf("op het dek: Nabij %.2f", n)
	}
}

// Ballonnen en meeuwen tellen mee: de drone die ze ontwijkt, piept ook.
func TestNabijZietBallonEnMeeuwen(t *testing.T) {
	gezien := map[string]bool{}
	for tijd := 0.0; tijd < 60 && len(gezien) < 2; tijd += .5 {
		for _, h := range append(balloonsAt(tijd), birdsAt(tijd)...) {
			straal := birdRadius
			if h.Kind == "ballon" {
				straal = balloonRadius
			}
			// 1 m naast de rand van de drone, opzij van de ballon of meeuw.
			x := h.X + straal + droneRadius + 1
			if d := hazardNearest(x, h.Y, h.Z, tijd); d > 1+1e-9 {
				t.Fatalf("%s op 1 m: nearest %.2f", h.Kind, d)
			}
			if d := hazardNearest(h.X, h.Y, h.Z, tijd); d != 0 {
				t.Fatalf("midden in een %s: %.2f", h.Kind, d)
			}
			gezien[h.Kind] = true
		}
	}
	if !gezien["ballon"] || !gezien["meeuwen"] {
		t.Fatalf("niet elk soort gevonden: %v", gezien)
	}
	// Ver van alles: hazardNearest geeft het bereik, nooit Inf (dat past niet in JSON).
	if d := hazardNearest(0, 500, 0, 3); d != nabijBereik {
		t.Fatalf("ver weg: %.2f", d)
	}
}
