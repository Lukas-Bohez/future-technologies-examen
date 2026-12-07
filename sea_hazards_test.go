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
	Coast []struct {
		X, Z    float64
		Sites   []struct{ RX, RZ, X, Z, SX, SZ float64 }
		Samples []struct {
			T        float64
			Balloons []hazardPoint
			Birds    []hazardPoint
		}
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

// De procedurele stranden: de server vindt dezelfde strandplekken als de browser en ziet
// hun ballonnen en meeuwen op dezelfde plek (anders wijkt hij uit voor iets onzichtbaars).
func TestKustlevenGelijkAanBrowser(t *testing.T) {
	proef := readHazardProef(t)
	if len(proef.Coast) == 0 {
		t.Fatal("geen proefwaarden voor de procedurele stranden: draai npm run hazards:data")
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 2e-6 }
	found := 0
	for _, c := range proef.Coast {
		sites := beachSitesNear(c.X, c.Z, defaultWorldSeed)
		if len(sites) != len(c.Sites) {
			t.Fatalf("rond (%v, %v): %d strandplekken, browser %d", c.X, c.Z, len(sites), len(c.Sites))
		}
		for i, s := range c.Sites {
			g := sites[i]
			if float64(g.rx) != s.RX || float64(g.rz) != s.RZ || !near(g.x, s.X) || !near(g.z, s.Z) || !near(g.sx, s.SX) || !near(g.sz, s.SZ) {
				t.Errorf("strandplek %d rond (%v, %v): server %+v, browser %+v", i, c.X, c.Z, *g, s)
			}
		}
		found += len(sites)
		for _, sample := range c.Samples {
			var balloons, birds []seaHazard
			for _, b := range balloonsNear(sample.T, c.X, c.Z, defaultWorldSeed) {
				if b.site != nil {
					balloons = append(balloons, b)
				}
			}
			for _, b := range birdsNear(sample.T, c.X, c.Z, defaultWorldSeed) {
				if b.site != nil {
					birds = append(birds, b)
				}
			}
			if len(balloons) != len(sample.Balloons) || len(birds) != len(sample.Birds) {
				t.Fatalf("rond (%v, %v) t=%v: %d ballonnen en %d meeuwen, browser %d en %d", c.X, c.Z, sample.T,
					len(balloons), len(birds), len(sample.Balloons), len(sample.Birds))
			}
			for i, b := range sample.Balloons {
				if g := balloons[i]; float64(g.K) != b.K || !near(g.X, b.X) || !near(g.Y, b.Y) || !near(g.Z, b.Z) {
					t.Errorf("t=%v ballon %v: server %+v, browser %+v", sample.T, b.K, g, b)
				}
			}
			for i, b := range sample.Birds {
				if g := birds[i]; !near(g.X, b.X) || !near(g.Y, b.Y) || !near(g.Z, b.Z) {
					t.Errorf("t=%v meeuw %d: server %+v, browser %+v", sample.T, i, g, b)
				}
			}
		}
	}
	if found == 0 {
		t.Fatal("de proef bevat geen enkele strandplek")
	}
}

// Ook boven een procedureel strand wijkt de stuurhulp uit voor een ballon die net loskomt.
func TestPilootOntwijktBallonOpProcedureelStrand(t *testing.T) {
	sites := beachSitesNear(-723, 528, defaultWorldSeed)
	if len(sites) == 0 {
		t.Fatal("geen strandplek bij (-723, 528)")
	}
	site := sites[0]
	const k = 4
	start := site.offset + float64(k)*regionalEvery + 2
	bx, by, bz, _ := siteBalloonAt(site, k, start+1.5)
	p := &seaPilot{}
	p.Mode, p.Pattern = "vlucht", 1
	p.X, p.Y, p.Z = bx, by, bz-7
	p.vz = 7
	closest, dodged := math.Inf(1), false
	for step := 0; step < 60; step++ {
		now := start + float64(step)*.05
		p.vx, p.vy, p.vz = p.vx*.8, p.vy*.8, p.vz*.8+7*.2 // piloot duwt vol vooruit
		if kind := p.avoidHazards(now, .2, defaultWorldSeed); kind == "ballon" {
			dodged = true
		}
		p.X, p.Y, p.Z = p.X+p.vx*.05, p.Y+p.vy*.05, p.Z+p.vz*.05
		if x, y, z, ok := siteBalloonAt(site, k, now); ok {
			closest = math.Min(closest, math.Sqrt((p.X-x)*(p.X-x)+(p.Y-y)*(p.Y-y)+(p.Z-z)*(p.Z-z)))
		}
	}
	t.Logf("kleinste afstand tot de ballon: %.2f m", closest)
	if !dodged {
		t.Error("de stuurhulp meldde geen uitwijkmanoeuvre")
	}
	if contact := balloonRadius + droneRadius; closest < contact {
		t.Errorf("drone raakte de ballon: %.2f m, contact onder %.2f m", closest, contact)
	}
}

// De golfwacht piept ook bij een ballon boven een procedureel strand, niet enkel op het startstrand.
func TestGolfwachtZietBallonOpProcedureelStrand(t *testing.T) {
	sites := beachSitesNear(-723, 528, defaultWorldSeed)
	if len(sites) == 0 {
		t.Fatal("geen strandplek bij (-723, 528)")
	}
	site := sites[0]
	now := site.offset + 4*regionalEvery + 3
	x, y, z, ok := siteBalloonAt(site, 4, now)
	if !ok {
		t.Fatal("ballon 4 hangt niet in de lucht")
	}
	if d := hazardNearest(x+1+balloonRadius+droneRadius, y, z, now, defaultWorldSeed); d > 1+1e-9 {
		t.Errorf("1 m naast de ballon meldt de golfwacht %.2f m", d)
	}
}
