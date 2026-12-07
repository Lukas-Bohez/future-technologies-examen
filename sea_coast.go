package main

import (
	"encoding/json"
	"log"
	"math"
)

type seaTarget struct {
	ID          int
	Serial      uint32
	X, Z        float64
	Top         float64
	Swimmer     bool
	Kind        string
	AvailableAt float64
}

func (p seaTarget) head(t float64, weather seaWeather) float64 {
	if p.Swimmer {
		return p.Top + weather.wave(p.X, p.Z, t)
	}
	return p.Top
}

type seaCoastLayout struct {
	Bounds      struct{ MinX, MaxX, MinZ, MaxZ float64 }
	Ceiling     float64
	Shore       float64
	Tile        float64
	Heights     []float64
	Solids      []struct{ X, Z, HX, HZ, Bottom, Top float64 }
	People      []seaTarget
	Rings       []seaRing
	SearchSites []seaSearchSite
	Radio       struct{ X, Z, Range float64 }
	Safety      struct{ Radius, Margin float64 }
}

type seaRing struct{ X, Y, Z, Radius float64 }

func (r seaRing) crossed(previous, current seaPose) bool {
	return (seaObjectiveRing{X: r.X, Y: r.Y, Z: r.Z, Radius: r.Radius}).crossed(previous, current)
}

var seaCoast = func() seaCoastLayout {
	data, err := assets.ReadFile("src/coast-layout.json")
	if err != nil {
		log.Panic(err)
	}
	var layout seaCoastLayout
	if err := json.Unmarshal(data, &layout); err != nil {
		log.Panic(err)
	}
	return layout
}()

func (c seaCoastLayout) limitFlight(x, z float64) (float64, float64, bool) {
	return c.limitFlightFrom(x, z, c.Radio.X, c.Radio.Z)
}

func (c seaCoastLayout) limitFlightFrom(x, z, radioX, radioZ float64) (float64, float64, bool) {
	dx, dz := x-radioX, z-radioZ
	scale := math.Min(1, c.Radio.Range/math.Max(math.Hypot(dx, dz), .001))
	return radioX + dx*scale, radioZ + dz*scale, scale < 1
}

type seaRadioPoint struct{ X, Z float64 }

type seaRadios struct {
	water, land seaRadioPoint
}

func defaultSeaRadios(slot int) seaRadios {
	x := seaCoast.Radio.X + 3*float64(max(0, slot))
	return seaRadios{
		water: seaRadioPoint{x, seaCoast.Radio.Z},
		land:  seaRadioPoint{x, seaCoast.Shore + 4},
	}
}

func (r seaRadios) limitFlight(x, z float64) (float64, float64, bool) {
	// De drone gebruikt de sterkste van zijn eigen twee verbindingen.
	radio := r.water
	if math.Hypot(x-r.land.X, z-r.land.Z) < math.Hypot(x-r.water.X, z-r.water.Z) {
		radio = r.land
	}
	return seaCoast.limitFlightFrom(x, z, radio.X, radio.Z)
}

func worldSeedOrDefault(seed []uint32) uint32 {
	if len(seed) > 0 {
		return seed[0]
	}
	return defaultWorldSeed
}

func (c seaCoastLayout) ground(x, z float64, seed ...uint32) float64 {
	if x < c.Bounds.MinX-1 || x >= c.Bounds.MaxX+1 || z < c.Bounds.MinZ-1 || z >= c.Bounds.MaxZ+1 {
		return proceduralCellHeight(x, z, worldSeedOrDefault(seed))
	}
	if z < c.Shore-c.Tile/2 {
		return math.Inf(-1)
	}
	ix := int(math.Floor((x-c.Bounds.MinX)/c.Tile + .5))
	iz := int(math.Floor((z-c.Shore)/c.Tile + .5))
	width := int((c.Bounds.MaxX-c.Bounds.MinX)/c.Tile) + 1
	if ix < 0 || ix >= width || iz < 0 || iz >= len(c.Heights)/width {
		return proceduralCellHeight(x, z, worldSeedOrDefault(seed))
	}
	return c.Heights[iz*width+ix]
}

func (c seaCoastLayout) blocked(x, y, z float64, seed ...uint32) bool {
	if c.terrainGround(x, z, .85, seed...) > y-.48 {
		return true
	}
	if z >= c.Shore-3 {
		for _, solid := range c.Solids {
			if math.Abs(x-solid.X) < solid.HX+.85 && math.Abs(z-solid.Z) < solid.HZ+.85 && y > solid.Bottom-.48 && y < solid.Top+.55 {
				return true
			}
		}
	}
	worldSeed := worldSeedOrDefault(seed)
	for _, feature := range proceduralFeaturesNear(x, z, worldSeed) {
		for _, solid := range feature.solids(worldSeed) {
			if math.Abs(x-solid.X) < solid.Half+.85 && math.Abs(z-solid.Z) < solid.Half+.85 && y > solid.Bottom-.48 && y < solid.Top+.55 {
				return true
			}
		}
	}
	return false
}

// Hoe ver de drone reikt: opzij dezelfde marge als blocked, onder dezelfde
// als seaFloor. nabijBereik: verder kijkt de golfwacht niet (ruim boven de
// waarschuwing van 1,85 m).
const (
	droneOpzij  = .85
	droneHoogte = .24
	nabijBereik = 4.0
)

// nearest is de kleinste afstand van de drone tot de grond, een boom of een
// rotswand, in elke richting: wat een parkeersensor meet. Boven open zee en
// verder dan nabijBereik geeft ze nabijBereik. De golven zitten al in Gap.
func (c seaCoastLayout) nearest(x, y, z float64, seed ...uint32) float64 {
	best := nabijBereik
	box := func(minX, maxX, minZ, maxZ, bottom, top float64) {
		dx := math.Max(0, math.Max(minX-droneOpzij-x, x-maxX-droneOpzij))
		dz := math.Max(0, math.Max(minZ-droneOpzij-z, z-maxZ-droneOpzij))
		dy := math.Max(0, math.Max(bottom-droneHoogte-y, y-top-droneHoogte))
		best = math.Min(best, math.Sqrt(dx*dx+dy*dy+dz*dz))
	}
	r := nabijBereik + droneOpzij + c.Tile/2
	for u := x - r; u <= x+r; u += c.Tile {
		for v := z - r; v <= z+r; v += c.Tile {
			h := c.ground(u, v, seed...)
			if math.IsInf(h, -1) {
				continue
			}
			// Middelpunt van de tegel waar (u, v) in valt, zoals ground rekent.
			cx := c.Bounds.MinX + math.Floor((u-c.Bounds.MinX)/c.Tile+.5)*c.Tile
			cz := c.Shore + math.Floor((v-c.Shore)/c.Tile+.5)*c.Tile
			box(cx-c.Tile/2, cx+c.Tile/2, cz-c.Tile/2, cz+c.Tile/2, math.Inf(-1), h)
		}
	}
	for _, s := range c.Solids {
		box(s.X-s.HX, s.X+s.HX, s.Z-s.HZ, s.Z+s.HZ, s.Bottom, s.Top)
	}
	worldSeed := worldSeedOrDefault(seed)
	for _, feature := range proceduralFeaturesNear(x, z, worldSeed) {
		for _, solid := range feature.solids(worldSeed) {
			box(solid.X-solid.Half, solid.X+solid.Half, solid.Z-solid.Half, solid.Z+solid.Half, solid.Bottom, solid.Top)
		}
	}
	return best
}

func (c seaCoastLayout) peopleForRound(round int, seed ...uint32) []seaTarget {
	if round == 1 {
		return c.People
	}
	people := make([]seaTarget, len(c.People))
	for i, p := range c.People {
		x := p.X + float64((round+3*p.ID)%5-2)
		z := p.Z + float64((round/5+2*p.ID)%7-3)*.65
		if !p.Swimmer {
			p.Top += c.ground(x, z, seed...) - c.ground(p.X, p.Z, seed...)
		}
		p.X, p.Z = x, z
		people[i] = p
	}
	return people
}

func (c seaCoastLayout) terrainGround(x, z, radius float64, seed ...uint32) float64 {
	top := math.Inf(-1)
	offsets := [3]float64{-radius, 0, radius}
	for _, dx := range offsets {
		for _, dz := range offsets {
			top = math.Max(top, c.ground(x+dx, z+dz, seed...))
		}
	}
	return top
}

func (c seaCoastLayout) landFloor(x, y, z, radius float64, seed ...uint32) float64 {
	top := c.terrainGround(x, z, radius, seed...)
	if z+radius >= c.Shore-c.Tile/2 {
		for _, solid := range c.Solids {
			if solid.Top <= y+.15 && math.Abs(x-solid.X) <= solid.HX+radius && math.Abs(z-solid.Z) <= solid.HZ+radius {
				top = math.Max(top, solid.Top)
			}
		}
	}
	worldSeed := worldSeedOrDefault(seed)
	for _, feature := range proceduralFeaturesNear(x, z, worldSeed) {
		for _, solid := range feature.solids(worldSeed) {
			if solid.Top <= y+.15 && math.Abs(x-solid.X) <= solid.Half+radius && math.Abs(z-solid.Z) <= solid.Half+radius {
				top = math.Max(top, solid.Top)
			}
		}
	}
	return top
}

func (c seaCoastLayout) personFloor(x, z, t float64, people []seaTarget, weather seaWeather) float64 {
	top := math.Inf(-1)
	for _, p := range people {
		if math.Hypot(p.X-x, p.Z-z) < c.Safety.Radius {
			top = math.Max(top, p.head(t, weather)+c.Safety.Margin)
		}
	}
	return top
}

func (c seaCoastLayout) ringForCourse(index, round int) seaRing {
	ring := c.Rings[index]
	if round <= 1 {
		return ring
	}
	spread := .75
	if index == 2 || index == 3 {
		spread = .26
	}
	ring.X += float64((round+2*index)%5-2) * spread
	ring.Z += float64((round/5+2*index)%3-1) * .65
	return ring
}
