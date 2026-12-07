package main

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

type hazardPoint struct{ K, X, Y, Z float64 }

type hazardProef struct {
	Samples []struct {
		T        float64
		Balloons []hazardPoint
		Birds    []hazardPoint
	}
	Dodge struct {
		T     float64
		Start struct{ X, Y, Z, VX, VY, VZ float64 }
		Kind  string
		After struct{ VX, VY, VZ float64 }
	}
}

func readHazardProef(t *testing.T) hazardProef {
	t.Helper()
	data, err := os.ReadFile("src/hazards-proef.json")
	if err != nil {
		t.Fatal(err)
	}
	var proef hazardProef
	if err := json.Unmarshal(data, &proef); err != nil {
		t.Fatal(err)
	}
	return proef
}

// Browser en server moeten elke ballon en meeuw op dezelfde plek zien, anders wijkt de
// server uit voor iets wat de speler niet ziet (npm run hazards:data maakt de proef).
func TestObstakelsGelijkAanBrowser(t *testing.T) {
	proef := readHazardProef(t)
	near := func(a, b float64) bool { return math.Abs(a-b) < 2e-6 }
	for _, s := range proef.Samples {
		balloons, birds := balloonsAt(s.T), birdsAt(s.T)
		if len(balloons) != len(s.Balloons) || len(birds) != len(s.Birds) {
			t.Fatalf("t=%v: %d ballonnen en %d meeuwen, browser %d en %d", s.T, len(balloons), len(birds), len(s.Balloons), len(s.Birds))
		}
		for i, b := range s.Balloons {
			g := balloons[i]
			if float64(g.K) != b.K || !near(g.X, b.X) || !near(g.Y, b.Y) || !near(g.Z, b.Z) {
				t.Errorf("t=%v ballon %v: server %+v, browser %+v", s.T, b.K, g, b)
			}
		}
		for i, b := range s.Birds {
			g := birds[i]
			if !near(g.X, b.X) || !near(g.Y, b.Y) || !near(g.Z, b.Z) {
				t.Errorf("t=%v meeuw %d: server %+v, browser %+v", s.T, i, g, b)
			}
		}
	}
	d := proef.Dodge
	p := &seaPilot{}
	p.X, p.Y, p.Z = d.Start.X, d.Start.Y, d.Start.Z
	p.vx, p.vy, p.vz = d.Start.VX, d.Start.VY, d.Start.VZ
	if kind := p.avoidHazards(d.T, .2); kind != d.Kind || !near(p.vx, d.After.VX) || !near(p.vy, d.After.VY) || !near(p.vz, d.After.VZ) {
		t.Errorf("uitwijken: server %q %.6f %.6f %.6f, browser %q %+v", kind, p.vx, p.vy, p.vz, d.Kind, d.After)
	}
}

// Een piloot die rechtdoor op een losgelaten ballon af vliegt, raakt hem niet: de
// stuurhulp wijkt uit, en de hoogtebeveiliging blijft gelden.
func TestPilootRaaktGeenBallon(t *testing.T) {
	const k = 3
	start := float64(k)*balloonEvery + 2
	bx, by, bz, _ := balloonAt(k, start+1.5)
	p := &seaPilot{}
	p.Mode, p.Pattern = "vlucht", 1
	p.X, p.Y, p.Z = bx, by, bz-7 // 7 m voor de ballon, in zijn baan
	p.input = seaCommand{Z: 1}   // volle stick vooruit (+z), recht op de ballon
	p.vz = 7
	closest := math.Inf(1)
	dodged := false
	for step := 0; step < 60; step++ {
		now := start + float64(step)*.05
		p.advance(.05, now, nil, seaWeather{})
		if x, y, z, ok := balloonAt(k, now); ok {
			closest = math.Min(closest, math.Sqrt((p.X-x)*(p.X-x)+(p.Y-y)*(p.Y-y)+(p.Z-z)*(p.Z-z)))
		}
		dodged = dodged || p.Ontwijkt == "ballon"
		if p.Gap < seaBegrenzer-1e-9 {
			t.Fatalf("hoogtebeveiliging omzeild: vrije hoogte %.2f", p.Gap)
		}
	}
	t.Logf("kleinste afstand tot de ballon: %.2f m", closest)
	if !dodged {
		t.Error("de stuurhulp meldde geen uitwijkmanoeuvre")
	}
	if contact := balloonRadius + droneRadius; closest < contact {
		t.Errorf("drone raakte de ballon: %.2f m tussen de middelpunten, contact onder %.2f m", closest, contact)
	}
}
