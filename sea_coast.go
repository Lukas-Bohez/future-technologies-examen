package main

import (
	"encoding/json"
	"log"
	"math"
)

type seaTarget struct {
	ID      int
	X, Z    float64
	Top     float64
	Swimmer bool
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
	Camera      struct{ MinHeight, MaxHeight float64 }
	Safety      struct{ Radius, Margin float64 }
}

type seaRing struct{ X, Y, Z, Radius float64 }

func (r seaRing) crossed(previous, current seaPose) bool {
	if previous.Z >= r.Z || current.Z < r.Z {
		return false
	}
	fraction := (r.Z - previous.Z) / (current.Z - previous.Z)
	x := previous.X + (current.X-previous.X)*fraction
	y := previous.Y + (current.Y-previous.Y)*fraction
	return math.Hypot(x-r.X, y-r.Y) <= r.Radius-.55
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
	bx := math.Max(c.Bounds.MinX, math.Min(c.Bounds.MaxX, x))
	bz := math.Max(c.Bounds.MinZ, math.Min(c.Bounds.MaxZ, z))
	dx, dz := bx-c.Radio.X, bz-c.Radio.Z
	scale := math.Min(1, c.Radio.Range/math.Max(math.Hypot(dx, dz), .001))
	return c.Radio.X + dx*scale, c.Radio.Z + dz*scale, bx != x || bz != z || scale < 1
}

func (c seaCoastLayout) ground(x, z float64) float64 {
	ix := int(math.Floor((x-c.Bounds.MinX)/c.Tile + .5))
	iz := int(math.Floor((z-c.Shore)/c.Tile + .5))
	width := int((c.Bounds.MaxX-c.Bounds.MinX)/c.Tile) + 1
	if ix < 0 || ix >= width || iz < 0 || iz >= len(c.Heights)/width {
		return math.Inf(-1)
	}
	return c.Heights[iz*width+ix]
}

func (c seaCoastLayout) blocked(x, y, z float64) bool {
	if z < c.Shore-3 {
		return false
	}
	for _, solid := range c.Solids {
		if math.Abs(x-solid.X) < solid.HX+.85 && math.Abs(z-solid.Z) < solid.HZ+.85 && y > solid.Bottom-.48 && y < solid.Top+.55 {
			return true
		}
	}
	return false
}

func (c seaCoastLayout) peopleForRound(round int) []seaTarget {
	if round == 1 {
		return c.People
	}
	people := make([]seaTarget, len(c.People))
	for i, p := range c.People {
		x := p.X + float64((round+3*p.ID)%5-2)
		z := p.Z + float64((round/5+2*p.ID)%7-3)*.65
		if !p.Swimmer {
			p.Top += c.ground(x, z) - c.ground(p.X, p.Z)
		}
		p.X, p.Z = x, z
		people[i] = p
	}
	return people
}

func (c seaCoastLayout) landFloor(x, y, z, radius float64) float64 {
	top := math.Inf(-1)
	if z+radius >= c.Shore-c.Tile/2 {
		offsets := [3]float64{-radius, 0, radius}
		for _, dx := range offsets {
			for _, dz := range offsets {
				top = math.Max(top, c.ground(x+dx, z+dz))
			}
		}
		for _, solid := range c.Solids {
			if solid.Top <= y+.15 && math.Abs(x-solid.X) <= solid.HX+radius && math.Abs(z-solid.Z) <= solid.HZ+radius {
				top = math.Max(top, solid.Top)
			}
		}
	}
	return top
}

func (c seaCoastLayout) floor(x, y, z, t, radius float64, people []seaTarget, weather seaWeather) float64 {
	top := c.landFloor(x, y, z, radius)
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
