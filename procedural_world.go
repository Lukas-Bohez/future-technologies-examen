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

// solids zijn de botsblokken van een object dat op hoogte ground staat. De
// grond komt van seaCoast.ground, zodat bomen ook op de naad rond het
// startgebied netjes op het terrein staan.
func (feature proceduralFeature) solids(ground float64) []proceduralSolid {
	if math.IsInf(ground, -1) || feature.Kind == "boom" && ground < 1.2 {
		return nil
	}
	top := ground + feature.Height
	if feature.Kind == "boom" {
		return []proceduralSolid{{feature.X, feature.Z, .46, ground, top},
			{feature.X, feature.Z, feature.Radius - .5, top, top + 2.35},
			{feature.X, feature.Z, feature.Radius - 1.3, top + 2.35, top + 3.4}}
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

// proceduralWeights zegt hoe sterk elk biome op (x, z) meetelt: dezelfde
// drempels als proceduralBiomeAt, met een zachte rand. Zelfde rekenwerk als
// proceduralWeights in procedural-world.mjs.
type biomeWeights struct {
	continent                                 float64
	strand, gebergte, woestijn, bos, grasland float64
}

const biomeBlend = .1

func biomeEdge(value, threshold float64) float64 {
	return smoothWorld(math.Max(0, math.Min(1, (value-threshold)/biomeBlend+.5)))
}

func proceduralWeights(x, z float64, seed uint32) biomeWeights {
	continent := worldNoise(x, z, 320, seed)
	moisture := worldNoise(x+900, z-430, 180, seed^0x51ed270b)
	heat := worldNoise(x-730, z+280, 240, seed^0x2c1b3c6d)
	w := biomeWeights{continent: continent}
	rest := biomeEdge(continent, .39)
	w.strand = 1 - rest
	mountain := biomeEdge(continent, .78) * (1 - biomeEdge(heat, .62))
	w.gebergte = rest * mountain
	rest *= 1 - mountain
	dry := biomeEdge(heat, .53) * (1 - biomeEdge(moisture, .46))
	w.woestijn = rest * dry
	rest *= 1 - dry
	wet := biomeEdge(moisture, .54)
	w.bos = rest * wet
	w.grasland = rest * (1 - wet)
	return w
}

func proceduralHeightAt(x, z float64, seed uint32) float64 {
	w := proceduralWeights(x, z, seed)
	c := w.continent
	if c < .28 {
		return math.Inf(-1)
	}
	detail := worldNoise(x, z, 38, seed^0x4f1bbcdc) - .5
	height := w.strand*(.7+(c-.28)*17+detail*.8) +
		w.gebergte*(12+(c-.78)*22+detail*3) +
		w.woestijn*(5+c*3+math.Abs(detail)*5) +
		w.bos*(4+c*3+detail*2) +
		w.grasland*(3+c*2+detail*1.5)
	return math.Floor(math.Max(.5, math.Min(22, height))*2+.5) / 2
}

func proceduralCellHeight(x, z float64, seed uint32) float64 {
	return proceduralHeightAt(math.Floor(x/2+.5)*2, math.Floor(z/2+.5)*2, seed)
}

// proceduralFeatureAt geeft de cactus of rots van vak (cellX, cellZ) van 32 m.
// Bomen staan op hun eigen raster: zie proceduralTreeAt.
func proceduralFeatureAt(cellX, cellZ int, seed uint32) *proceduralFeature {
	roll := float64(worldHash(cellX, cellZ, seed)) / 0x100000000
	if roll > .38 {
		return nil
	}
	x := float64(cellX*32+4) + float64(worldHash(cellX+31, cellZ-7, seed))/0x100000000*24
	z := float64(cellZ*32+4) + float64(worldHash(cellX-11, cellZ+19, seed))/0x100000000*24
	biome := proceduralBiomeAt(x, z, seed)
	switch {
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

// Een boom per vak van 6 m, dichter naarmate het bos dieper is, met open
// plekken en af en toe een losse boom in het grasland. Zelfde rekenwerk als
// proceduralTree in procedural-world.mjs.
const (
	treeCell  = 6
	treeReach = 8
)

// treeSpot is waar de boom van vak (cellX, cellZ) zou staan: goedkoop (twee
// hashes), zodat een zoekvraag eerst op plaats kan filteren voor de ruis.
func treeSpot(cellX, cellZ int, seed uint32) (float64, float64) {
	return float64(cellX*treeCell+1) + float64(worldHash(cellX+71, cellZ-13, seed))/0x100000000*4,
		float64(cellZ*treeCell+1) + float64(worldHash(cellX-29, cellZ+57, seed))/0x100000000*4
}

func proceduralTreeAt(cellX, cellZ int, seed uint32) *proceduralFeature {
	x, z := treeSpot(cellX, cellZ, seed)
	w := proceduralWeights(x, z, seed)
	if w.continent < .28 {
		return nil
	}
	open := smoothWorld(math.Max(0, math.Min(1, (worldNoise(x, z, 46, seed^0x1f83d9ab)-.24)/.18)))
	chance := w.bos*.86*open + w.grasland*.035
	if float64(worldHash(cellX, cellZ, seed^0x5be0cd19))/0x100000000 >= chance {
		return nil
	}
	size := float64(worldHash(cellX+5, cellZ+3, seed)) / 0x100000000
	return &proceduralFeature{Kind: "boom", X: x, Z: z, Radius: 1.8 + size*.8,
		Height: 4 + float64(worldHash(cellX-3, cellZ+9, seed))/0x100000000*3 + size*2}
}

func proceduralTreesIn(minX, maxX, minZ, maxZ float64, seed uint32, out []proceduralFeature) []proceduralFeature {
	for cz := int(math.Floor(minZ / treeCell)); cz <= int(math.Floor(maxZ/treeCell)); cz++ {
		for cx := int(math.Floor(minX / treeCell)); cx <= int(math.Floor(maxX/treeCell)); cx++ {
			if x, z := treeSpot(cx, cz, seed); x < minX || x >= maxX || z < minZ || z >= maxZ {
				continue
			}
			if tree := proceduralTreeAt(cx, cz, seed); tree != nil {
				out = append(out, *tree)
			}
		}
	}
	return out
}

func isStarterFeature(feature proceduralFeature) bool {
	return feature.X >= -39 && feature.X <= 39 && feature.Z >= -37 && feature.Z <= 100
}

// proceduralFeaturesNear geeft alles wat een drone op (x, z) kan raken: de
// cactussen en rotsen uit de 3x3 vakken van 32 m en de bomen tot reach meter
// ver, zonder wat in het startgebied valt. Ligt het hele zoekvak in het
// startgebied, dan is er niets te zoeken.
func proceduralFeaturesNear(x, z, reach float64, seed uint32) []proceduralFeature {
	if x-32 >= -39 && x+32 <= 39 && z-32 >= -37 && z+32 <= 100 {
		return nil
	}
	cx, cz := int(math.Floor(x/32)), int(math.Floor(z/32))
	features := make([]proceduralFeature, 0, 8)
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			feature := proceduralFeatureAt(cx+dx, cz+dz, seed)
			if feature != nil && !isStarterFeature(*feature) {
				features = append(features, *feature)
			}
		}
	}
	if x-reach >= -39 && x+reach <= 39 && z-reach >= -37 && z+reach <= 100 {
		return features
	}
	start := len(features)
	features = proceduralTreesIn(x-reach, x+reach, z-reach, z+reach, seed, features)
	kept := features[:start]
	for _, tree := range features[start:] {
		if !isStarterFeature(tree) {
			kept = append(kept, tree)
		}
	}
	return kept
}

// treeTouch: verder dan dit raakt een boomkruin (halve breedte hooguit 2,1 m)
// een drone met zijn marge van 0,85 m niet.
const treeTouch = 3.1
