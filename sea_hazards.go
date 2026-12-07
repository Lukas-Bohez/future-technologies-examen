package main

import "math"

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

func flockAt(f int, t float64) (x, y, z, heading float64) {
	c := seaFlocks[f]
	a := 2*math.Pi*t/c.period + c.phase
	x = c.cx + c.rx*math.Sin(a)
	z = c.cz + c.rz*math.Sin(2*a)*.5 + c.rz*.5*math.Cos(a)
	y = c.y + 1.4*math.Sin(.31*t+c.phase) + .6*math.Sin(1.7*a)
	w := 2 * math.Pi / c.period
	vx := c.rx * math.Cos(a) * w
	vz := (c.rz*math.Cos(2*a) - c.rz*.5*math.Sin(a)) * w
	return x, y, z, math.Atan2(vx, vz)
}

func birdAt(f, j int, t float64) (x, y, z float64) {
	cx, cy, cz, heading := flockAt(f, t)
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
			x, y, z := birdAt(f, j, t)
			out = append(out, seaHazard{K: f, Index: j, X: x, Y: y, Z: z, Kind: "meeuwen"})
		}
	}
	return out
}

// avoidHazards duwt de snelheid van de piloot weg van ballonnen en meeuwen die binnen
// 1,2 s te dicht komen, zoals avoidHazards() in hazards.mjs. De hoogtebeveiliging en het
// plafond worden daarna nog toegepast: de stuurhulp kan ze niet omzeilen.
func (p *seaPilot) avoidHazards(t, weight float64) string {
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
				if h.Kind == "ballon" {
					hx, hy, hz, ok = balloonAt(h.K, t+tau)
				} else {
					hx, hy, hz = birdAt(h.K, h.Index, t+tau)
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
	for _, b := range balloonsAt(t) {
		consider(b, balloonRadius)
	}
	for _, b := range birdsAt(t) {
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
// nabijBereik geeft ze nabijBereik.
func hazardNearest(x, y, z, t float64) float64 {
	best := nabijBereik
	consider := func(h seaHazard, radius float64) {
		d := math.Sqrt((h.X-x)*(h.X-x)+(h.Y-y)*(h.Y-y)+(h.Z-z)*(h.Z-z)) - radius - droneRadius
		best = math.Min(best, math.Max(0, d))
	}
	for _, h := range balloonsAt(t) {
		consider(h, balloonRadius)
	}
	for _, h := range birdsAt(t) {
		consider(h, birdRadius)
	}
	return best
}
