package main

import (
	"math"
	"strconv"
	"sync"
)

// Ballonnen en meeuwen: dezelfde rekenregels als src/hazards.mjs. Alles volgt uit de
// spelklok, dus de server en elk scherm zien ze op hetzelfde moment op dezelfde plek.
// sea_hazards_test.go vergelijkt dit met src/hazards-proef.json.

const (
	balloonEvery  = 6.0
	balloonRadius = .42
	birdRadius    = .38
	birdsPerFlock = 7
	hazardMargin  = .7
	droneRadius   = .55
)

var balloonPop = seaCoast.Ceiling + 6

// mix is een gehele hash met dezelfde bits als mix() in hazards.mjs.
func mix(k, salt int) float64 {
	h := uint32(int32(k))*0x9e3779b1 ^ uint32(int32(salt))*0x85ebca77
	h = (h ^ h>>15) * 0x2c1b3c6d
	h = (h ^ h>>12) * 0x297a2d39
	return float64(h^h>>15) / 4294967296
}

type seaHazard struct {
	K     int
	X, Y  float64
	Z     float64
	Kind  string
	Index int
	site  *beachSite // ballon of zwerm van een procedureel strand, nil voor het startstrand
	flock *seaFlock
}

type balloonStart struct {
	x, y, z, at, rise, wx, wz float64
}

func balloonLaunch(k int) balloonStart {
	x := -30 + 60*mix(k, 1)
	z := seaCoast.Shore + 2.5 + 6*mix(k, 2)
	ground := seaCoast.ground(x, z)
	if math.IsInf(ground, -1) {
		ground = .6
	}
	return balloonStart{x: x, y: ground + 2.1, z: z, at: float64(k) * balloonEvery,
		rise: .55 + .45*mix(k, 3), wx: (mix(k, 4) - .5) * .9, wz: -(.55 + .5*mix(k, 5))}
}

// balloonAt geeft de plaats van ballon k op tijd t, en false als hij er (nog) niet is.
func balloonAt(k int, t float64) (x, y, z float64, ok bool) {
	b := balloonLaunch(k)
	age := t - b.at
	if age < 0 {
		return 0, 0, 0, false
	}
	y = b.y + b.rise*(age-.8*(1-math.Exp(-age/.8)))
	if y > balloonPop {
		return 0, 0, 0, false
	}
	sway := math.Sin(.9*age+float64(k)) * .35
	return b.x + b.wx*age + sway, y, b.z + b.wz*age + .5*sway, true
}

func balloonsAt(t float64) []seaHazard {
	var out []seaHazard
	if t < 0 {
		return out
	}
	for k := int(math.Floor(t / balloonEvery)); k >= 0; k-- {
		x, y, z, ok := balloonAt(k, t)
		if !ok {
			if t-float64(k)*balloonEvery > 120 {
				break
			}
			continue
		}
		out = append(out, seaHazard{K: k, X: x, Y: y, Z: z, Kind: "ballon"})
	}
	return out
}

type seaFlock struct{ cx, cz, rx, rz, y, period, phase float64 }

var seaFlocks = [...]seaFlock{
	{cx: -4, cz: 6, rx: 24, rz: 15, y: 8.5, period: 46, phase: 0},
	{cx: 2, cz: 41, rx: 29, rz: 5, y: 10.5, period: 38, phase: 2.1},
	{cx: 8, cz: 60, rx: 19, rz: 9, y: 18.5, period: 52, phase: 4.2},
}

func flockAt(c seaFlock, t float64) (x, y, z, heading float64) {
	a := 2*math.Pi*t/c.period + c.phase
	x = c.cx + c.rx*math.Sin(a)
	z = c.cz + c.rz*math.Sin(2*a)*.5 + c.rz*.5*math.Cos(a)
	y = c.y + 1.4*math.Sin(.31*t+c.phase) + .6*math.Sin(1.7*a)
	w := 2 * math.Pi / c.period
	vx := c.rx * math.Cos(a) * w
	vz := (c.rz*math.Cos(2*a) - c.rz*.5*math.Sin(a)) * w
	return x, y, z, math.Atan2(vx, vz)
}

func birdAt(c seaFlock, j int, t float64) (x, y, z float64) {
	cx, cy, cz, heading := flockAt(c, t)
	sin, cos := math.Sincos(heading)
	rank := float64((j + 1) / 2)
	side := 0.0
	if j > 0 {
		side = rank * 1.05
		if j%2 == 0 {
			side = -side
		}
	}
	back := rank*.95 + .3*math.Sin(.8*t+float64(j))
	flap := math.Sin(7.5*t + float64(j)*1.3)
	return cx + side*cos - back*sin, cy + .12*flap - rank*.15, cz - side*sin - back*cos
}

func birdsAt(t float64) []seaHazard {
	out := make([]seaHazard, 0, len(seaFlocks)*birdsPerFlock)
	for f := range seaFlocks {
		for j := 0; j < birdsPerFlock; j++ {
			x, y, z := birdAt(seaFlocks[f], j, t)
			out = append(out, seaHazard{K: f, Index: j, X: x, Y: y, Z: z, Kind: "meeuwen"})
		}
	}
	return out
}

// avoidHazards duwt de snelheid van de piloot weg van ballonnen en meeuwen die binnen
// 1,2 s te dicht komen, zoals avoidHazards() in hazards.mjs. De hoogtebeveiliging en het
// plafond worden daarna nog toegepast: de stuurhulp kan ze niet omzeilen.
func (p *seaPilot) avoidHazards(t, weight float64, seed ...uint32) string {
	worldSeed := defaultWorldSeed
	if len(seed) > 0 {
		worldSeed = seed[0]
	}
	kind, strongest := "", 0.0
	consider := func(h seaHazard, radius float64) {
		if math.Abs(h.X-p.X) > 14 || math.Abs(h.Z-p.Z) > 14 || math.Abs(h.Y-p.Y) > 8 {
			return
		}
		reach := radius + droneRadius + hazardMargin
		for _, tau := range [...]float64{0, .3, .6, .9, 1.2} {
			hx, hy, hz := h.X, h.Y, h.Z
			if tau > 0 {
				ok := true
				switch {
				case h.Kind == "ballon" && h.site != nil:
					hx, hy, hz, ok = siteBalloonAt(h.site, h.K, t+tau)
				case h.Kind == "ballon":
					hx, hy, hz, ok = balloonAt(h.K, t+tau)
				case h.flock != nil:
					hx, hy, hz = birdAt(*h.flock, h.Index, t+tau)
				default:
					hx, hy, hz = birdAt(seaFlocks[h.K], h.Index, t+tau)
				}
				if !ok {
					continue
				}
			}
			dx, dy, dz := p.X+p.vx*tau-hx, p.Y+p.vy*tau-hy, p.Z+p.vz*tau-hz
			distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if distance >= reach {
				continue
			}
			urgency := (reach - distance) / reach / (tau + .35)
			nx, ny, nz := dodgeDirection(p.vx, p.vz, dx, dy, dz, distance)
			p.vx += nx * 9 * urgency * weight
			p.vz += nz * 9 * urgency * weight
			p.vy += ny * 4 * urgency * weight
			if urgency > strongest {
				strongest, kind = urgency, h.Kind
			}
			return
		}
	}
	for _, b := range balloonsNear(t, p.X, p.Z, worldSeed) {
		consider(b, balloonRadius)
	}
	for _, b := range birdsNear(t, p.X, p.Z, worldSeed) {
		consider(b, birdRadius)
	}
	return kind
}

// dodgeDirection: vooral opzij, wat remmen; kop op kop naar rechts (zoals dodgeDirection() in JS).
func dodgeDirection(vx, vz, dx, dy, dz, distance float64) (float64, float64, float64) {
	var nx, nz float64
	if speed := math.Hypot(vx, vz); speed > .3 {
		ux, uz := vx/speed, vz/speed
		along := dx*ux + dz*uz
		px, pz := dx-along*ux, dz-along*uz
		if side := math.Hypot(px, pz); side < .35 {
			px, pz = uz, -ux
		} else {
			px, pz = px/side, pz/side
		}
		sign := 0.0
		if along > 0 {
			sign = 1
		} else if along < 0 {
			sign = -1
		}
		nx, nz = px+.35*sign*ux, pz+.35*sign*uz
	} else if flat := math.Hypot(dx, dz); flat > .05 {
		nx, nz = dx/flat, dz/flat
	} else {
		nx, nz = 1, 0
	}
	n := math.Hypot(nx, nz)
	if n == 0 {
		n = 1
	}
	ny := 0.0
	if distance > .05 {
		ny = .5 * dy / distance
	}
	return nx / n, ny, nz / n
}

// hazardNearest is de afstand van de rand van de drone tot de dichtste ballon of
// meeuw: zo piept de golfwacht ook voor wat de stuurhulp ontwijkt. Verder dan
// nabijBereik geeft ze nabijBereik. Ook de ballonnen en meeuwen boven de procedurele
// stranden tellen mee (seed: de wereldseed, standaard defaultWorldSeed).
func hazardNearest(x, y, z, t float64, seed ...uint32) float64 {
	worldSeed := defaultWorldSeed
	if len(seed) > 0 {
		worldSeed = seed[0]
	}
	best := nabijBereik
	consider := func(h seaHazard, radius float64) {
		d := math.Sqrt((h.X-x)*(h.X-x)+(h.Y-y)*(h.Y-y)+(h.Z-z)*(h.Z-z)) - radius - droneRadius
		best = math.Min(best, math.Max(0, d))
	}
	for _, h := range balloonsNear(t, x, z, worldSeed) {
		consider(h, balloonRadius)
	}
	for _, h := range birdsNear(t, x, z, worldSeed) {
		consider(h, birdRadius)
	}
	return best
}

// ---- Kustleven op de procedurele stranden (zoals beachSite() en verder in hazards.mjs) ----

const (
	coastRegion       = 96.0
	regionalEvery     = 9.0
	regionalSpread    = 10.0
	starterLifeMinX   = -64.0
	starterLifeMaxX   = 64.0
	starterLifeMinZ   = -60.0
	starterLifeMaxZ   = 124.0
	beachSiteCacheMax = 2048
)

// Acht vaste richtingen zonder sinus, in dezelfde volgorde als DIRECTIONS in hazards.mjs.
var coastDirections = [8][2]float64{
	{0, -1}, {math.Sqrt2 / 2, -math.Sqrt2 / 2}, {1, 0}, {math.Sqrt2 / 2, math.Sqrt2 / 2},
	{0, 1}, {-math.Sqrt2 / 2, math.Sqrt2 / 2}, {-1, 0}, {-math.Sqrt2 / 2, -math.Sqrt2 / 2},
}

type beachSite struct {
	id             int32
	rx, rz         int
	x, z, sx, sz   float64
	ground, offset float64
}

var beachSites = struct {
	sync.Mutex
	m map[string]*beachSite
}{m: map[string]*beachSite{}}

// findBeachSite geeft de strandplek van vak (rx, rz), of nil als het vak geen kust heeft.
func findBeachSite(rx, rz int, seed uint32) *beachSite {
	key := strconv.Itoa(rx) + "," + strconv.Itoa(rz) + "," + strconv.FormatUint(uint64(seed), 10)
	beachSites.Lock()
	defer beachSites.Unlock()
	if site, ok := beachSites.m[key]; ok {
		return site
	}
	var site *beachSite
	id := int32(uint32(int32(rx))*73856093 ^ uint32(int32(rz))*19349663 ^ seed)
	for i := 0; i < 8 && site == nil; i++ {
		x := float64(rx)*coastRegion + 8 + (coastRegion-16)*mix(int(id), 10+i)
		z := float64(rz)*coastRegion + 8 + (coastRegion-16)*mix(int(id), 30+i)
		if x > starterLifeMinX && x < starterLifeMaxX && z > starterLifeMinZ && z < starterLifeMaxZ {
			continue
		}
		if proceduralBiomeAt(x, z, seed) != "strand" {
			continue
		}
		ground := proceduralCellHeight(x, z, seed)
		if math.IsInf(ground, 0) || math.IsNaN(ground) {
			continue
		}
		first := int(math.Floor(mix(int(id), 50) * 8))
		for d := 0; d < 8; d++ {
			dir := coastDirections[(first+d)%8]
			if proceduralBiomeAt(x+dir[0]*24, z+dir[1]*24, seed) != "zee" {
				continue
			}
			site = &beachSite{id: id, rx: rx, rz: rz, x: x, z: z, sx: dir[0], sz: dir[1],
				ground: ground, offset: regionalEvery * mix(int(id), 51)}
			break
		}
	}
	if len(beachSites.m) > beachSiteCacheMax {
		beachSites.m = map[string]*beachSite{}
	}
	beachSites.m[key] = site
	return site
}

// beachSitesNear geeft de strandplekken in de 3×3 vakken rond (x, z).
func beachSitesNear(x, z float64, seed uint32) []*beachSite {
	cx, cz := int(math.Floor(x/coastRegion)), int(math.Floor(z/coastRegion))
	var out []*beachSite
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			if site := findBeachSite(cx+dx, cz+dz, seed); site != nil {
				out = append(out, site)
			}
		}
	}
	return out
}

func siteBalloonLaunch(site *beachSite, k int) balloonStart {
	salt := int(int32(uint32(site.id) ^ uint32(int32(k))*0x27d4eb2d))
	along, inland := (mix(salt, 1)-.5)*regionalSpread, 2+4*mix(salt, 2)
	out, cross := .55+.5*mix(salt, 5), (mix(salt, 4)-.5)*.9
	return balloonStart{x: site.x - site.sz*along - site.sx*inland, y: site.ground + 2.1,
		z: site.z + site.sx*along - site.sz*inland, at: site.offset + float64(k)*regionalEvery,
		rise: .55 + .45*mix(salt, 3), wx: site.sx*out - site.sz*cross, wz: site.sz*out + site.sx*cross}
}

func siteBalloonAt(site *beachSite, k int, t float64) (x, y, z float64, ok bool) {
	b := siteBalloonLaunch(site, k)
	age := t - b.at
	if age < 0 {
		return 0, 0, 0, false
	}
	y = b.y + b.rise*(age-.8*(1-math.Exp(-age/.8)))
	if y > site.ground+balloonPop {
		return 0, 0, 0, false
	}
	sway := math.Sin(.9*age+float64(k)) * .35
	return b.x + b.wx*age + sway, y, b.z + b.wz*age + .5*sway, true
}

func siteFlock(site *beachSite) seaFlock {
	return seaFlock{cx: site.x + site.sx*12, cz: site.z + site.sz*12, rx: 18, rz: 7,
		y: site.ground + 8.5, period: 40 + 12*mix(int(site.id), 61), phase: 6 * mix(int(site.id), 62)}
}

// balloonsNear: de ballonnen van het startstrand en van de procedurele stranden rond (x, z).
func balloonsNear(t, x, z float64, seed uint32) []seaHazard {
	out := balloonsAt(t)
	if t < 0 {
		return out
	}
	for _, site := range beachSitesNear(x, z, seed) {
		for k := int(math.Floor((t - site.offset) / regionalEvery)); k >= 0; k-- {
			bx, by, bz, ok := siteBalloonAt(site, k, t)
			if ok {
				out = append(out, seaHazard{K: k, X: bx, Y: by, Z: bz, Kind: "ballon", site: site})
			} else if t-site.offset-float64(k)*regionalEvery > 120 {
				break
			}
		}
	}
	return out
}

// birdsNear: de meeuwen van het startstrand en van de procedurele stranden rond (x, z).
func birdsNear(t, x, z float64, seed uint32) []seaHazard {
	out := birdsAt(t)
	for _, site := range beachSitesNear(x, z, seed) {
		flock := siteFlock(site)
		for j := 0; j < birdsPerFlock; j++ {
			bx, by, bz := birdAt(flock, j, t)
			out = append(out, seaHazard{K: -1, Index: j, X: bx, Y: by, Z: bz, Kind: "meeuwen", site: site, flock: &flock})
		}
	}
	return out
}
