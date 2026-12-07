package main

import "math"

const defaultWorldSeed uint32 = 0x6a09e667

type proceduralFeature struct {
	Kind           string
	X, Z           float64
	Radius, Height float64
}

type proceduralSolid struct {
	X, Z, Half, Bottom, Top float64
}

func (feature proceduralFeature) solids(seed uint32) []proceduralSolid {
	ground := proceduralCellHeight(feature.X, feature.Z, seed)
	if math.IsInf(ground, -1) {
		return nil
	}
	top := ground + feature.Height
	if feature.Kind == "boom" {
		return []proceduralSolid{{feature.X, feature.Z, .46, ground, top},
			{feature.X, feature.Z, 2.1, top, top + 2.35}, {feature.X, feature.Z, 1.3, top + 2.35, top + 3.4}}
	}
	half := feature.Radius
	if feature.Kind == "cactus" {
		half = .4
	}
	return []proceduralSolid{{feature.X, feature.Z, half, ground, top}}
}

func worldHash(x, z int, seed uint32) uint32 {
	value := uint32(x)*0x9e3779b1 ^ uint32(z)*0x85ebca77 ^ seed
	value = (value ^ value>>16) * 0x7feb352d
	value = (value ^ value>>15) * 0x846ca68b
	return value ^ value>>16
}

func worldNoise(x, z, scale float64, seed uint32) float64 {
	sx, sz := x/scale, z/scale
	x0, z0 := math.Floor(sx), math.Floor(sz)
	tx, tz := smoothWorld(sx-x0), smoothWorld(sz-z0)
	value := func(ix, iz int) float64 {
		return float64(worldHash(ix, iz, seed)) / 0x100000000
	}
	return lerpWorld(
		lerpWorld(value(int(x0), int(z0)), value(int(x0)+1, int(z0)), tx),
		lerpWorld(value(int(x0), int(z0)+1), value(int(x0)+1, int(z0)+1), tx),
		tz,
	)
}

func smoothWorld(t float64) float64 {
	return t * t * (3 - 2*t)
}

func lerpWorld(a, b, t float64) float64 {
	return a + (b-a)*t
}

func proceduralBiomeAt(x, z float64, seed uint32) string {
	continent := worldNoise(x, z, 320, seed)
	if continent < .28 {
		return "zee"
	}
	if continent < .39 {
		return "strand"
	}
	moisture := worldNoise(x+900, z-430, 180, seed^0x51ed270b)
	heat := worldNoise(x-730, z+280, 240, seed^0x2c1b3c6d)
	if continent > .78 && heat < .62 {
		return "gebergte"
	}
	if heat > .53 && moisture < .46 {
		return "woestijn"
	}
	if moisture > .54 {
		return "bos"
	}
	return "grasland"
}

func proceduralHeightAt(x, z float64, seed uint32) float64 {
	if x >= -42 && x <= 42 && z > 76 && z <= 100 {
		return math.Floor((4+worldNoise(x, z, 38, seed^0x4f1bbcdc)-.5)*2+.5) / 2
	}
	biome := proceduralBiomeAt(x, z, seed)
	if biome == "zee" {
		return math.Inf(-1)
	}
	continent := worldNoise(x, z, 320, seed)
	detail := worldNoise(x, z, 38, seed^0x4f1bbcdc) - .5
	var height float64
	switch biome {
	case "strand":
		height = .7 + (continent-.28)*17 + detail*.8
	case "woestijn":
		height = 5 + continent*3 + math.Abs(detail)*5
	case "gebergte":
		height = 12 + (continent-.78)*22 + detail*3
	case "bos":
		height = 4 + continent*3 + detail*2
	default:
		height = 3 + continent*2 + detail*1.5
	}
	return math.Floor(math.Max(.5, math.Min(22, height))*2+.5) / 2
}

func proceduralCellHeight(x, z float64, seed uint32) float64 {
	return proceduralHeightAt(math.Floor(x/2+.5)*2, math.Floor(z/2+.5)*2, seed)
}

func proceduralFeatureAt(cellX, cellZ int, seed uint32) *proceduralFeature {
	roll := float64(worldHash(cellX, cellZ, seed)) / 0x100000000
	if roll > .38 {
		return nil
	}
	x := float64(cellX*32+4) + float64(worldHash(cellX+31, cellZ-7, seed))/0x100000000*24
	z := float64(cellZ*32+4) + float64(worldHash(cellX-11, cellZ+19, seed))/0x100000000*24
	biome := proceduralBiomeAt(x, z, seed)
	switch {
	case biome == "bos" && roll < .28:
		return &proceduralFeature{Kind: "boom", X: x, Z: z, Radius: 2.6,
			Height: 6 + float64(worldHash(cellX, cellZ+1, seed))/0x100000000*5}
	case biome == "woestijn" && roll < .22:
		return &proceduralFeature{Kind: "cactus", X: x, Z: z, Radius: .65,
			Height: 3 + float64(worldHash(cellX+1, cellZ, seed))/0x100000000*4}
	case biome == "gebergte" && roll < .32:
		return &proceduralFeature{Kind: "rots", X: x, Z: z,
			Radius: 2 + float64(worldHash(cellX, cellZ-1, seed))/0x100000000*2,
			Height: 2 + float64(worldHash(cellX-1, cellZ, seed))/0x100000000*4}
	default:
		return nil
	}
}

func proceduralFeaturesNear(x, z float64, seed uint32) []proceduralFeature {
	cx, cz := int(math.Floor(x/32)), int(math.Floor(z/32))
	features := make([]proceduralFeature, 0, 3)
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			feature := proceduralFeatureAt(cx+dx, cz+dz, seed)
			if feature == nil {
				continue
			}
			if feature.X >= -39 && feature.X <= 39 && feature.Z >= -37 && feature.Z <= 100 {
				continue
			}
			features = append(features, *feature)
		}
	}
	return features
}
