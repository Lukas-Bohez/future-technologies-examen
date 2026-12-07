package main

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"
)

// testdata/coast-fixture.json komt uit src/coast-fixture.mjs. Als deze test faalt, rekenen
// de browser en de gedeelde zee met een andere kust.
func TestKustIsGelijkInGoEnJavaScript(t *testing.T) {
	raw, err := os.ReadFile("testdata/coast-fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Trees  [][3]float64
		Land   [][4]*float64
		People [][4]*float64
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	if len(fx.Trees) != len(coastTrees) {
		t.Fatalf("%d bomen in Go, %d in JavaScript", len(coastTrees), len(fx.Trees))
	}
	for i, tr := range fx.Trees {
		if g := coastTrees[i]; g.x != tr[0] || g.z != tr[1] || g.trunk != tr[2] {
			t.Fatalf("boom %d: Go %+v, JavaScript %v", i, g, tr)
		}
	}
	same := func(got float64, want *float64) bool {
		if want == nil {
			return math.IsInf(got, -1)
		}
		return math.Abs(got-*want) < 1e-5
	}
	for _, p := range fx.Land {
		x, z := *p[0], *p[1]
		if !same(obstacleTop(x, z), p[2]) || !same(landUnderDrone(x, z), p[3]) {
			t.Fatalf("op (%v, %v): Go %v/%v", x, z, obstacleTop(x, z), landUnderDrone(x, z))
		}
	}
	for _, p := range fx.People {
		if got := personFloor(*p[0], *p[1], *p[2]); !same(got, p[3]) {
			t.Fatalf("persoon bij (%v, %v) op t=%v: Go %v", *p[0], *p[1], *p[2], got)
		}
	}
}

// In de gedeelde zee kan de piloot nu tot in het bos, en blijft hij boven de vuurtoren.
func TestGedeeldeZeeKentDeKust(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	s.state.Mode = "vlucht"
	s.state.Y = 4
	s.heartbeat = now
	s.input = seaCommand{Z: 1, Y: -1}
	for i := 0; i < 300; i++ {
		now = now.Add(50 * time.Millisecond)
		s.heartbeat = now
		s.advance(now)
		f := s.state
		if f.Y-.24-obstacleTop(f.X, f.Z) < 1.2-1e-9 {
			t.Fatalf("te laag boven land op (%.1f, %.1f): %.2f m", f.X, f.Z, f.Y)
		}
	}
	if s.state.Z < 60 {
		t.Fatalf("bleef steken op z=%.1f", s.state.Z)
	}
	if s.state.Near != "land" {
		t.Fatalf("melding %q boven het bos", s.state.Near)
	}
}
