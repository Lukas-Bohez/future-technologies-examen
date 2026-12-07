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

func (p seaTarget) head(t float64) float64 {
	if p.Swimmer {
		return p.Top + seaWave(p.X, p.Z, t)
	}
	return p.Top
}

type seaCoastLayout struct {
	Bounds    struct{ MinX, MaxX, MinZ, MaxZ float64 }
	Ceiling   float64
	Shore     float64
	Tile      float64
	Heights   []float64
	Obstacles []struct{ X, Z, Half, Top float64 }
	People    []seaTarget
	Rings     []seaRing
	Camera    struct{ MinHeight, MaxHeight float64 }
	Safety    struct{ Radius, Margin float64 }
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

func (c seaCoastLayout) ground(x, z float64) float64 {
	ix := int(math.Floor((x-c.Bounds.MinX)/c.Tile + .5))
	iz := int(math.Floor((z-c.Shore)/c.Tile + .5))
	width := int((c.Bounds.MaxX-c.Bounds.MinX)/c.Tile) + 1
	if ix < 0 || ix >= width || iz < 0 || iz >= len(c.Heights)/width {
		return math.Inf(-1)
	}
	return c.Heights[iz*width+ix]
}

func (c seaCoastLayout) obstaclesAt(x, z float64) float64 {
	top := c.ground(x, z)
	for _, o := range c.Obstacles {
		if math.Abs(x-o.X) <= o.Half && math.Abs(z-o.Z) <= o.Half {
			top = math.Max(top, o.Top)
		}
	}
	return top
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

func (c seaCoastLayout) landFloor(x, z, radius float64) float64 {
	top := math.Inf(-1)
	if z+radius >= c.Shore-c.Tile/2 {
		offsets := [3]float64{-radius, 0, radius}
		for _, dx := range offsets {
			for _, dz := range offsets {
				top = math.Max(top, c.obstaclesAt(x+dx, z+dz))
			}
		}
	}
	return top
}

func (c seaCoastLayout) floor(x, z, t, radius float64, people []seaTarget) float64 {
	top := c.landFloor(x, z, radius)
	for _, p := range people {
		if math.Hypot(p.X-x, p.Z-z) < c.Safety.Radius {
			top = math.Max(top, p.head(t)+c.Safety.Margin)
		}
	}
	return top
}
