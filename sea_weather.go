package main

import "math"

const seaMaxKam = 2.2

type seaWeather struct {
	Kind  string
	Since float64
}

func (w seaWeather) active(t float64) bool {
	return w.Kind == "regen" || (w.Kind == "wind" && t-w.Since < 18)
}

func (w seaWeather) strength(t float64) float64 {
	age := math.Max(0, t-w.Since)
	switch w.Kind {
	case "regen":
		return .65 * math.Min(1, age/2)
	case "wind":
		return math.Max(0, math.Min(1, math.Min(age/2, (18-age)/5)))
	default:
		return 0
	}
}

func (w seaWeather) maxCrest(t float64) float64 {
	if !w.active(t) {
		return seaMaxKam
	}
	strength := 1.0
	if w.Kind == "regen" {
		strength = .65
	}
	return math.Floor((2.25*(1+.55*strength)+.35*strength)*5+.5) / 5
}

func (w seaWeather) wave(x, z, t float64) float64 {
	u := 2 * math.Floor(x/2+.5)
	v := 2 * math.Floor(z/2+.5)
	strength := w.strength(t)
	height := (1+.55*strength)*(1.6*math.Sin(.11*u+.16*v-t*1.1)+.65*math.Sin(.24*u-.08*v-t*.7)) +
		.35*strength*math.Sin(.34*u+.12*v-t*2.7)
	return math.Floor(height*5+.5) / 5
}
