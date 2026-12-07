package main

import (
	"math"
	"testing"
)

func TestProceduralTerrainMatchesBrowserFixtures(t *testing.T) {
	tests := []struct {
		x, z   float64
		biome  string
		height float64
	}{
		{x: -60, z: 120, biome: "woestijn", height: 6.5},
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

func TestProceduralObstacleMatchesBrowserFixture(t *testing.T) {
	feature := proceduralFeatureAt(-9, -10, defaultWorldSeed)
	if feature == nil {
		t.Fatal("verwachte boom ontbreekt")
	}
	if feature.Kind != "boom" || math.Abs(feature.X-(-270.8300320561975)) > 1e-12 ||
		math.Abs(feature.Z-(-294.7694515734911)) > 1e-12 {
		t.Fatalf("browser en server verschillen: %+v", feature)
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
	if !seaCoast.blocked(x, height-.1, z, defaultWorldSeed) || seaCoast.blocked(x, height+3, z, defaultWorldSeed) {
		t.Fatal("de drone moet stoppen voor de tegel en er boven kunnen vliegen")
	}
	tree := proceduralFeatureAt(-9, -10, defaultWorldSeed)
	if tree == nil {
		t.Fatal("verwachte boom ontbreekt")
	}
	boxes := tree.solids(defaultWorldSeed)
	if seaCoast.blocked(tree.X+1.6, boxes[0].Top-1, tree.Z, defaultWorldSeed) ||
		!seaCoast.blocked(tree.X+1.6, boxes[1].Top-.1, tree.Z, defaultWorldSeed) {
		t.Fatal("de boomkruin moet blokkeren met een vrije doorgang eronder")
	}
}
