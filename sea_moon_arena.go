package main

import "math"

const arenaX = -31.0
const arenaZ = 0.0
const arenaHeight = 8.4

type arenaObstacle struct{ x, z, radius float64 }

func arenaEase(t float64) float64 {
	t = math.Max(0, math.Min(1, t))
	return t * t * (3 - 2*t)
}

func arenaObstacles(t float64) [6]arenaObstacle {
	round := int(math.Floor(t / 6))
	phase := t - float64(round)*6
	robotAttacks := round%2 == 0
	lane := 1.0
	if round%4 >= 2 {
		lane = -1
	}
	drive := arenaEase((phase-.9)/1.3) * (1 - arenaEase((phase-3.1)/2))
	dodge := arenaEase((phase-1.05)/.75) * (1 - arenaEase((phase-3.4)/1.3))
	robotX, beastX := arenaX-6-dodge*.8, arenaX+6-drive*3.1
	robotZ, beastZ := arenaZ-lane*dodge*3.6, arenaZ+lane*drive
	if robotAttacks {
		robotX, beastX = arenaX-6+drive*3.1, arenaX+6-dodge*.8
		robotZ, beastZ = arenaZ+lane*drive, arenaZ-lane*dodge*3.6
	}
	spacing := 5.8 / math.Hypot(beastX-robotX, beastZ-robotZ)
	sunX, sunZ := beastX+(beastX-robotX)*spacing, beastZ+(beastZ-robotZ)*spacing
	obstacles := [6]arenaObstacle{{robotX, robotZ, 2.9}, {beastX, beastZ, 3.1},
		{arenaX - 12, arenaZ - 12, 2.6}, {arenaX - 12, arenaZ + 12, 2.6}, {sunX, sunZ, 3.25}}
	if phase < 1.6 || phase >= 2.8 {
		return obstacles
	}
	sourceX, sourceZ, direction, arc := beastX, beastZ, -1.0, 1.75
	if robotAttacks {
		sourceX, sourceZ, direction = robotX, robotZ, 1
		if round%4 != 0 {
			arc = .7
		}
	}
	swing := arenaEase((phase - 1.6) / 1.05)
	strikeX, strikeZ := sourceX+direction*(2.1+swing*5.7), sourceZ+lane*math.Sin(math.Pi*swing)*arc
	obstacles[5] = arenaObstacle{strikeX, strikeZ, 2.65}
	return obstacles
}

func arenaCollision(x, y, z, t float64) bool {
	if y >= arenaHeight || math.Abs(x-arenaX) > 17 || math.Abs(z-arenaZ) > 15 {
		return false
	}
	for _, obstacle := range arenaObstacles(t) {
		if math.Hypot(x-obstacle.x, z-obstacle.z) < obstacle.radius {
			return true
		}
	}
	return false
}

// De Golfwacht gebruikt dezelfde bewegende volumes als de uitwijklogica.
func arenaNearest(x, y, z, t float64) float64 {
	if y >= arenaHeight+nabijBereik || math.Abs(x-arenaX) > 17+nabijBereik || math.Abs(z-arenaZ) > 15+nabijBereik {
		return nabijBereik
	}
	best, vertical := nabijBereik, math.Max(0, y-arenaHeight)
	for _, obstacle := range arenaObstacles(t) {
		if obstacle.radius > 0 {
			horizontal := math.Max(0, math.Hypot(x-obstacle.x, z-obstacle.z)-obstacle.radius)
			best = math.Min(best, math.Hypot(horizontal, vertical))
		}
	}
	return best
}

func arenaLanding(x, y, z float64) (float64, float64, bool) {
	if math.Abs(x-arenaX) > 17 || math.Abs(z-arenaZ) > 15 {
		return 0, 0, false
	}
	if y < 9 {
		return 0, 4.7, true
	}
	if z <= arenaZ {
		return -5, 0, true
	}
	return 5, 0, true
}

func arenaForecast(x, y, z, vx, vy, vz, t float64) float64 {
	if math.Abs(x-arenaX) > 31 || math.Abs(z-arenaZ) > 29 {
		return 0
	}
	for step := 1; step <= 8; step++ {
		ahead := float64(step) * .2
		if arenaCollision(x+vx*ahead, y+vy*ahead, z+vz*ahead, t+ahead) {
			return ahead
		}
	}
	return 0
}

func (p *seaPilot) dodgeArena(t float64) {
	p.AlertIn = arenaForecast(p.X, p.Y, p.Z, p.vx, p.vy, p.vz, t)
	p.Ontwijkt = ""
	if p.AlertIn == 0 {
		if t < p.arenaAlertUntil {
			p.Ontwijkt = "arena"
		}
		return
	}
	p.Ontwijkt = "arena"
	p.arenaAlertUntil = t + 1.15
	climb := math.Max(p.vy, 4.7)
	for _, direction := range [2]float64{1, -1} {
		vx, vz := p.vz*direction*.75, -p.vx*direction*.75
		if arenaForecast(p.X, p.Y, p.Z, vx, climb, vz, t) == 0 {
			p.vx, p.vy, p.vz = vx, climb, vz
			return
		}
	}
	p.vx, p.vy, p.vz = 0, climb, 0
}
