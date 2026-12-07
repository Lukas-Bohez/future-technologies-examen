package main

import "math"

// Go-versie van src/coast.mjs: de kust van dezelfde wereld, zodat de gedeelde zee de drone
// ook boven strand, bos en vuurtoren veilig houdt. testdata/coast-fixture.json bewaakt dat
// JavaScript en Go dezelfde hoogtes geven.

const shoreZ = 38.0

var (
	coastBounds = struct{ minX, maxX, minZ, maxZ float64 }{-38, 38, -36, 76}
	lighthouse  = struct{ x, z, height float64 }{-30, 42, 15}
	clearing    = struct{ x, z, radius float64 }{14, 64, 5}
	rocks       = struct{ minX, maxX, minZ, maxZ float64 }{-38, -22, shoreZ, 48}
	coastTrees  = makeTrees()
	coastPeople = []coastPerson{
		{"zwemmer", 14, -12}, {"zwemmer", -18, 8}, {"zwemmer", 22, 18}, {"zwemmer", -8, -24},
		{"zwemmer", 28, -26}, {"strand", 6, 42}, {"strand", -14, 44}, {"rots", -26, 40},
		{"bos", clearing.x, clearing.z},
	}
)

const worldCeiling = 26.0

type coastTree struct{ x, z, trunk, crown float64 }
type coastPerson struct {
	kind string
	x, z float64
}

// jsRound doet wat Math.round in JavaScript doet (halven naar boven).
func jsRound(v float64) float64 { return math.Floor(v + .5) }

func coastHash(x, z float64) float64 {
	s := math.Sin(x*127.1+z*311.7) * 43758.5453
	return s - math.Floor(s)
}

func inRocks(x, z float64) bool {
	return x >= rocks.minX && x <= rocks.maxX && z >= rocks.minZ && z <= rocks.maxZ
}

func coastHeight(x, z float64) float64 {
	if z < shoreZ-1 || x < -39 || x > 39 || z > 77 {
		return math.Inf(-1)
	}
	u, v := jsRound(x/2)*2, jsRound(z/2)*2
	d := v - shoreZ
	var h float64
	switch {
	case d < 10:
		h = .6 + d*.12
	case d < 16:
		h = 1.8 + (d-10)*.25
	default:
		h = 3.3 + jsRound(coastHash(u, v)*2)*.25
	}
	if inRocks(u, v) {
		h = math.Max(h, 2.6+jsRound(coastHash(v, u)*3)*.4)
	}
	return jsRound(h*10) / 10
}

func makeTrees() []coastTree {
	var trees []coastTree
	for z := shoreZ + 18; z <= 74; z += 6 {
		for x := -36.0; x <= 36; x += 6 {
			jx, jz := (coastHash(x, z)-.5)*3, (coastHash(z, x)-.5)*3
			tx, tz := jsRound(x+jx), jsRound(z+jz)
			if math.Abs(tx) < 4 || math.Hypot(tx-lighthouse.x, tz-lighthouse.z) < 9 ||
				math.Hypot(tx-clearing.x, tz-clearing.z) < clearing.radius || coastHash(tx, tz) < .18 {
				continue
			}
			trees = append(trees, coastTree{tx, tz, 2 + jsRound(coastHash(tz, tx)*2), 3})
		}
	}
	return trees
}

func obstacleTop(x, z float64) float64 {
	top := coastHeight(x, z)
	for _, t := range coastTrees {
		if math.Abs(x-t.x) <= 1.6 && math.Abs(z-t.z) <= 1.6 {
			top = math.Max(top, coastHeight(t.x, t.z)+t.trunk+t.crown)
		}
	}
	if math.Abs(x-lighthouse.x) <= 2.6 && math.Abs(z-lighthouse.z) <= 2.6 {
		top = math.Max(top, coastHeight(lighthouse.x, lighthouse.z)+lighthouse.height+2)
	}
	return top
}

func landUnderDrone(x, z float64) float64 {
	const r = 1.24
	top := math.Inf(-1)
	for _, dx := range []float64{-r, 0, r} {
		for _, dz := range []float64{-r, 0, r} {
			top = math.Max(top, obstacleTop(x+dx, z+dz))
		}
	}
	return top
}

func personTop(p coastPerson, t float64) float64 {
	if p.kind == "zwemmer" {
		return seaWave(p.x, p.z, t) + .5
	}
	return coastHeight(p.x, p.z) + 1.8
}

// Nooit binnen 3 m horizontaal én minder dan 3 m boven een hoofd.
func personFloor(x, z, t float64) float64 {
	floor := math.Inf(-1)
	for _, p := range coastPeople {
		if math.Hypot(x-p.x, z-p.z) < 3 {
			floor = math.Max(floor, personTop(p, t)+3)
		}
	}
	return floor
}

// worldFloor is het hoogste onder de romp (golf, grond, boom, toren of hoofd) plus romp en
// kanteling, en zegt wat het was: "golf", "land" of "persoon".
func worldFloor(x, z, t, pitch, roll float64) (float64, string) {
	water := seaFloor(x, z, t, 0, 0) - .24
	land, person := landUnderDrone(x, z), personFloor(x, z, t)
	top, near := water, "golf"
	if land >= top {
		top, near = land, "land"
	}
	if person >= top {
		top, near = person, "persoon"
	}
	return top + .24 + .86*(math.Abs(math.Sin(pitch))+math.Abs(math.Sin(roll))), near
}
