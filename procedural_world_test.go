package main

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestProceduralTerrainMatchesBrowserFixtures(t *testing.T) {
	tests := []struct {
		x, z   float64
		biome  string
		height float64
	}{
		{x: -60, z: 120, biome: "woestijn", height: 5.5},
		{x: 320, z: 0, biome: "gebergte", height: 12.5},
		{x: 180, z: 120, biome: "bos", height: 5},
		{x: 0, z: -160, biome: "bos", height: 5.5},
	}
	for _, test := range tests {
		if got := proceduralBiomeAt(test.x, test.z, defaultWorldSeed); got != test.biome {
			t.Errorf("biome op (%v,%v) = %q, wil %q", test.x, test.z, got, test.biome)
		}
		if got := proceduralHeightAt(test.x, test.z, defaultWorldSeed); math.Abs(got-test.height) > 1e-9 {
			t.Errorf("hoogte op (%v,%v) = %v, wil %v", test.x, test.z, got, test.height)
		}
	}
}

// De browser schrijft src/procedural-proef.json (npm run procedural:data):
// terrein met de naad rond het startgebied, bomen en rotsen. De server moet
// overal exact hetzelfde vinden, anders botst een drone tegen iets onzichtbaars.
func TestProceduralWorldGelijkAanBrowser(t *testing.T) {
	data, err := os.ReadFile("src/procedural-proef.json")
	if err != nil {
		t.Fatal(err)
	}
	var proef struct {
		Seed   uint32
		Ground [][3]*float64
		Trees  [][4]float64
		Rocks  [][7]any
	}
	if err := json.Unmarshal(data, &proef); err != nil {
		t.Fatal(err)
	}
	for _, g := range proef.Ground {
		got := seaCoast.ground(*g[0], *g[1], proef.Seed)
		if g[2] == nil {
			if !math.IsInf(got, -1) {
				t.Errorf("(%v,%v): server ziet land %v, browser zee", *g[0], *g[1], got)
			}
		} else if got != *g[2] {
			t.Errorf("(%v,%v): server %v, browser %v", *g[0], *g[1], got, *g[2])
		}
	}
	trees := proceduralTreesIn(-120, 120, -260, -120, proef.Seed, nil)
	if len(trees) != len(proef.Trees) {
		t.Fatalf("server telt %d bomen, browser %d", len(trees), len(proef.Trees))
	}
	for i, tree := range trees {
		want := proef.Trees[i]
		if tree.X != want[0] || tree.Z != want[1] || tree.Radius != want[2] || tree.Height != want[3] {
			t.Errorf("boom %d: server %+v, browser %v", i, tree, want)
		}
	}
	for _, r := range proef.Rocks {
		f := proceduralFeatureAt(int(r[0].(float64)), int(r[1].(float64)), proef.Seed)
		if f == nil || f.Kind != r[2] || f.X != r[3] || f.Z != r[4] || f.Radius != r[5] || f.Height != r[6] {
			t.Errorf("vak %v,%v: server %+v, browser %v", r[0], r[1], f, r)
		}
	}
}

// Geen muren meer tussen biomen en geen trede aan de rand van het startgebied.
func TestProceduralTerreinGlooit(t *testing.T) {
	steep, max := 0, 0.0
	for x := -400.0; x < 400; x += 2 {
		for z := -400.0; z < 400; z += 2 {
			if seaCoast.isStarter(x, z) {
				continue // de rotsen bij de vuurtoren zijn met de hand gemaakt
			}
			h := seaCoast.ground(x, z, defaultWorldSeed)
			for _, next := range [2]float64{seaCoast.ground(x+2, z, defaultWorldSeed), seaCoast.ground(x, z+2, defaultWorldSeed)} {
				if math.IsInf(h, -1) || math.IsInf(next, -1) {
					continue
				}
				if d := math.Abs(h - next); d >= 2 {
					steep++
					max = math.Max(max, d)
				}
			}
		}
	}
	if steep > 0 {
		t.Fatalf("%d tredes van 2 m of meer (hoogste %.1f m)", steep, max)
	}
}

func TestProceduralForestIsDicht(t *testing.T) {
	area, trees := 0, 0
	for x := -400.0; x < 400; x += 6 {
		for z := -400.0; z < 400; z += 6 {
			if proceduralBiomeAt(x+3, z+3, defaultWorldSeed) == "bos" && !isStarterFeature(proceduralFeature{X: x, Z: z}) {
				area++
			}
		}
	}
	for _, tree := range proceduralTreesIn(-400, 400, -400, 400, defaultWorldSeed, nil) {
		if proceduralBiomeAt(tree.X, tree.Z, defaultWorldSeed) == "bos" {
			trees++
		}
	}
	perTree := float64(area*36) / float64(trees)
	if perTree > 70 {
		t.Fatalf("bos te kaal: een boom per %.0f m2", perTree)
	}
}

func TestProceduralTerrainBlocksLowFlightInSharedSea(t *testing.T) {
	x, z, height := .2, -159.8, 5.5
	if got := seaCoast.ground(x, z, defaultWorldSeed); got != height {
		t.Fatalf("hoogte = %v, wil %v", got, height)
	}
	if floor := seaCoast.landFloor(x, height+3, z, seaHullRadius, defaultWorldSeed); floor < height {
		t.Fatalf("vaste grond ontbreekt onder de drone: %v", floor)
	}
	tree := proceduralTreeAt(-5, -32, defaultWorldSeed)
	if tree == nil {
		t.Fatal("verwachte boom ontbreekt")
	}
	boxes := tree.solids(seaCoast.ground(tree.X, tree.Z, defaultWorldSeed))
	// Naast de stam, onder de kruin: vrij. In de kruin: geblokkeerd.
	side := tree.X + .46 + .85 + .3
	if seaCoast.blocked(side, boxes[0].Top-1.2, tree.Z, defaultWorldSeed) {
		t.Fatal("onder de kruin moet de drone langs de stam kunnen")
	}
	if !seaCoast.blocked(side, boxes[1].Top-.1, tree.Z, defaultWorldSeed) {
		t.Fatal("de boomkruin moet blokkeren")
	}
	if !seaCoast.blocked(x, height-.1, z, defaultWorldSeed) {
		t.Fatal("de drone moet stoppen voor de tegel")
	}
}
