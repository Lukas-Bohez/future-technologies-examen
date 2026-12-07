package main

import "math"

const (
	moonRealm = "maan"
	moonRange = 68
)

var earthGate = seaPose{X: 0, Y: 5, Z: 32, Yaw: math.Pi}
var moonGate = seaPose{Realm: moonRealm, X: 0, Y: 3.6, Z: -25}

func moonGateNear(p seaPose, gate seaPose) bool {
	return math.Hypot(p.X-gate.X, p.Z-gate.Z) < 4.5 && math.Abs(p.Y-gate.Y) < 2.5
}

func moonInBranch(x, z float64) bool {
	return x >= 0 && x < 24-.85 && z >= 26+.85 && z < 34-.85
}

func moonInTube(x, z float64) bool {
	return (math.Abs(x) < 7-.85 && z >= 6 && z < 50) || moonInBranch(x, z)
}

func moonHasRoof(x, z float64) bool {
	return z >= 20 && z < 40 && (!moonInBranch(x, z) || x < 19+.85)
}

func moonFloor(x, y, z float64) float64 {
	if !moonInTube(x, z) || (moonHasRoof(x, z) && y >= .55) {
		return 0
	}
	step := math.Floor((z-6)/2)*2 + 6
	return -math.Min(6, math.Min(math.Max(0, step-6), math.Max(0, 48-step)))
}

func moonBlocked(x, y, z float64) bool {
	return y < moonFloor(x, y, z)+.45 || (moonInTube(x, z) && moonHasRoof(x, z) && y < .55 && y > -1.3)
}

func (s *seaRoom) crossMoonGate(p *seaPilot) bool {
	from, to := earthGate, moonGate
	if p.Realm == moonRealm {
		from, to = moonGate, earthGate
	}
	_, _, earthOutOfRange := p.limitFlight(earthGate.X, earthGate.Z)
	if !moonGateNear(p.seaPose, from) || earthOutOfRange || (to.Realm == "" && s.weather.active(s.t)) {
		return false
	}
	for _, other := range s.pilots {
		if other != p && other.Realm == to.Realm && other.Mode != "onbekend" &&
			math.Abs(other.Y-to.Y) < 1.2 && math.Hypot(other.X-to.X, other.Z-to.Z) < 2 {
			return false
		}
	}
	to.Mode, to.Gap = "vlucht", to.Y
	p.seaPose = to
	p.nabijKlaar = false
	p.input = seaCommand{}
	p.vx, p.vy, p.vz, p.turnRemaining = 0, 0, 0, 0
	p.arenaAlertUntil = 0
	p.trainingForRealm()
	return true
}

func (p *seaPilot) advanceMoon(dt, t float64) {
	landing := p.Mode == "terugkeer"
	turn := p.input.Yaw * 1.6 * dt
	if p.input.Yaw != 0 {
		p.turnRemaining = 0
	}
	norm := math.Max(1, math.Hypot(p.input.X, p.input.Z))
	side, forward := p.input.X/norm, p.input.Z/norm
	if !landing && p.turnRemaining > 0 {
		turn = math.Min(p.turnRemaining, 1.6*dt)
		p.turnRemaining -= turn
		side, forward = 0, 0
	}
	p.Yaw = math.Mod(p.Yaw+turn, 2*math.Pi)
	sin, cos := math.Sincos(p.Yaw)
	weight := 1 - math.Exp(-2.2*dt)
	speed := 7.0
	if p.input.Boost {
		speed = 16
	}
	p.vx += (speed*(side*cos+forward*sin) - p.vx) * weight
	targetZ := speed * (forward*cos - side*sin)
	minimum, climb, clearArena := 1.0, p.input.Y*3.6, false
	if landing {
		minimum, climb = .55, -1
		if z, y, inArena := arenaLanding(p.X, p.Y, p.Z); inArena {
			targetZ, climb, clearArena = z, y, true
		}
	}
	p.vz += (targetZ - p.vz) * weight
	p.vy += (climb - p.vy) * weight
	p.Pitch += (forward*.15 - p.Pitch) * weight
	p.Roll += (-side*.15 - p.Roll) * weight
	if landing {
		p.AlertIn, p.Ontwijkt = 0, ""
		p.arenaAlertUntil = 0
	} else {
		p.dodgeArena(t)
	}
	x, z := p.X+p.vx*dt, p.Z+p.vz*dt
	p.RadioLimit = math.Hypot(x, z) > moonRange
	if p.RadioLimit || moonBlocked(x, p.Y, z) || arenaCollision(x, p.Y+p.vy*dt, z, t+dt) {
		x, z = p.X, p.Z
		p.vx, p.vz = 0, 0
	}
	floor := moonFloor(x, p.Y, z)
	requested := p.Y + p.vy*dt
	y := math.Max(floor+minimum, math.Min(32, requested))
	p.Intervening = y > requested
	if moonBlocked(x, y, z) || (y < p.Y && arenaCollision(x, y, z, t+dt)) {
		y, p.vy, p.Intervening = p.Y, 0, true
	}
	if p.Intervening && p.vy < 0 {
		p.vy = 0
	}
	p.X, p.Y, p.Z, p.Gap = x, y, z, y-floor
	p.Warning = p.Gap < 1.6
	if landing && !clearArena && y == floor+minimum {
		p.Mode = "geland"
	}
}
