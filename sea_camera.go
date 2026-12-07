package main

import "math"

const seaPhotoRange = 18.0

func cockpitCanFrame(p seaPose, x, y, z, aspect, t float64, weather seaWeather) bool {
	if aspect == 0 {
		aspect = 16.0 / 9
	}
	if aspect < .25 || aspect > 8 {
		return false
	}
	sin, cos := math.Sincos(p.Yaw)
	tilt, level := math.Sincos(-.19 - p.Pitch)
	eyeX, eyeY, eyeZ := p.X+.19*sin, p.Y+.065, p.Z+.19*cos
	dx, dy, dz := x-eyeX, y-eyeY, z-eyeZ
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if distance > seaPhotoRange {
		return false
	}
	depth := dx*sin*level + dy*tilt + dz*cos*level
	if depth <= .2 || depth > 160 {
		return false
	}
	edge := depth * math.Tan(.94/2)
	if math.Abs(dx*cos-dz*sin) > edge*aspect || math.Abs(-dx*sin*tilt+dy*level-dz*cos*tilt) > edge {
		return false
	}
	for offset := .45; offset < distance-.3; offset += .45 {
		fraction := offset / distance
		x, y, z := eyeX+dx*fraction, eyeY+dy*fraction, eyeZ+dz*fraction
		if p.Realm == moonRealm {
			if moonBlocked(x, y, z) {
				return false
			}
			continue
		}
		ground := seaCoast.ground(x, z)
		if math.IsInf(ground, -1) {
			ground = weather.wave(x, z, t)
		}
		if y <= ground {
			return false
		}
		if z > 35 {
			for _, solid := range seaCoast.Solids {
				if math.Abs(x-solid.X) <= solid.HX && math.Abs(z-solid.Z) <= solid.HZ && y >= solid.Bottom && y <= solid.Top {
					return false
				}
			}
		}
	}
	return true
}
