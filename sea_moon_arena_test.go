package main

import (
	"encoding/json"
	"os"
	"testing"
)

// Browser en server moeten de arena gelijk zien, anders botst de server op iets wat
// de speler elders ziet (node src/write-moon-arena.mjs maakt de proef).
func TestArenaGelijkAanBrowser(t *testing.T) {
	data, err := os.ReadFile("src/moon-arena-proef.json")
	if err != nil {
		t.Fatal(err)
	}
	var proef []struct {
		T        float64
		Hits     [][2]float64
		Forecast float64
	}
	if err := json.Unmarshal(data, &proef); err != nil {
		t.Fatal(err)
	}
	for _, s := range proef {
		want := map[[2]float64]bool{}
		for _, h := range s.Hits {
			want[h] = true
		}
		for x := -48.0; x <= -14; x += 2 {
			for z := -14.0; z <= 14; z += 2 {
				if got := arenaCollision(x, 3, z, s.T); got != want[[2]float64{x, z}] {
					t.Errorf("t=%v (%v, %v): server %v, browser %v", s.T, x, z, got, !got)
				}
			}
		}
		if got := arenaForecast(-44, 3, 0, 6, 0, 0, s.T); got != s.Forecast {
			t.Errorf("t=%v: waarschuwing server %v, browser %v", s.T, got, s.Forecast)
		}
	}
}

// Een drone die dwars door de arena vliegt, wijkt uit voor robot, beest en slagen.
func TestDroneOntwijktArena(t *testing.T) {
	stopped, through, runs := 0, 0, 0
	for start := 0.0; start < 24; start += .5 {
		for _, z0 := range [...]float64{-4, 0, 4} {
			for _, y0 := range [...]float64{2, 4} {
				runs++
				p := &seaPilot{}
				p.X, p.Y, p.Z, p.vx = arenaX-24, y0, z0, 6
				hit := false
				for i := 0; i < 200; i++ {
					now := start + float64(i)*.05
					p.vx += (6 - p.vx) * .2
					p.vy += -p.vy * .2
					p.vz += -p.vz * .2
					p.dodgeArena(now)
					x, y, z := p.X+p.vx*.05, min(12, max(1, p.Y+p.vy*.05)), p.Z+p.vz*.05
					if arenaCollision(x, y, z, now+.05) {
						hit = true
						continue
					}
					p.X, p.Y, p.Z = x, y, z
				}
				if hit {
					stopped++
				}
				if p.X > arenaX+17 {
					through++
				}
			}
		}
	}
	if float64(stopped) > float64(runs)*.02 {
		t.Errorf("%d van %d vluchten liepen toch tegen iets aan", stopped, runs)
	}
	if through != runs {
		t.Errorf("slechts %d van %d drones geraakten voorbij de arena", through, runs)
	}
}
