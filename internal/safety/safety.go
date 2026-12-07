// Package safety is de Go-versie van src/flight-safety.mjs: de conservatieve
// veiligheidspoort voor de eerste echte vlucht. Bij twijfel landen.
//
// Dezelfde regels als in de browser, zodat de server een echte drone nooit
// iets laat doen wat de simulatie zou weigeren. Afstanden in meter, tijd in seconden.
// De grenzen zijn aannames voor de proef, geen specificaties van een DJI-toestel.
package safety

import (
	"errors"
	"math"
	"sync"
)

// Limits volgt `limits` uit flight-safety.mjs.
var Limits = struct {
	ReservePercent     float64
	MaxWindMps         float64
	LinkTimeoutSeconds float64
	DescentMps         float64
}{
	ReservePercent:     20,
	MaxWindMps:         6,
	LinkTimeoutSeconds: 2,
	DescentMps:         0.6,
}

// Mode is de toestand die de poort teruggeeft.
type Mode string

const (
	Ready   Mode = "ready"
	Landing Mode = "landing"
	Landed  Mode = "landed"
	Unknown Mode = "unknown"
)

// Telemetry is wat de drone meldt. Een nil-pointer betekent: drone verdwenen.
type Telemetry struct {
	Altitude       float64
	BatteryPercent float64
	WindMps        float64
	LinkAgeSeconds float64
	Raining        bool
}

// Decision is het antwoord van de poort. Altitude is nil als de positie onbekend is.
type Decision struct {
	Mode     Mode
	Altitude *float64
	Reason   string
}

// ErrBadStep komt overeen met de RangeError in JavaScript.
var ErrBadStep = errors.New("ongeldige tijdstap")

// Gate bewaart per drone of hij al moet landen. Veilig voor gelijktijdig gebruik.
type Gate struct {
	mu       sync.Mutex
	stopped  bool
	landings map[int]string
}

func New() *Gate {
	return &Gate{landings: make(map[int]string)}
}

// Stop zet de noodstop. Die blijft vergrendeld voor deze sessie.
func (g *Gate) Stop() {
	g.mu.Lock()
	g.stopped = true
	g.mu.Unlock()
}

func (g *Gate) Stopped() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stopped
}

// Evaluate roep je elke tick aan voor je een beweging van piloot of autopiloot uitvoert.
func (g *Gate) Evaluate(id int, t *Telemetry, dt float64) (Decision, error) {
	if math.IsNaN(dt) || math.IsInf(dt, 0) || dt < 0 {
		return Decision{}, ErrBadStep
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if t == nil {
		g.landings[id] = "telemetrie verloren"
		return Decision{Mode: Unknown, Reason: g.landings[id]}, nil
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if !finite(t.Altitude) || !finite(t.BatteryPercent) || !finite(t.WindMps) || !finite(t.LinkAgeSeconds) ||
		t.Altitude < 0 || t.BatteryPercent < 0 || t.BatteryPercent > 100 || t.WindMps < 0 || t.LinkAgeSeconds < 0 {
		g.landings[id] = "ongeldige telemetrie"
		return Decision{Mode: Unknown, Reason: g.landings[id]}, nil
	}
	reason := g.landings[id]
	switch {
	case g.stopped:
		reason = "noodstop"
	case reason != "":
	case t.LinkAgeSeconds >= Limits.LinkTimeoutSeconds:
		reason = "verbinding weg"
	case t.BatteryPercent <= Limits.ReservePercent:
		reason = "batterijreserve"
	case t.Raining || t.WindMps >= Limits.MaxWindMps:
		reason = "weerlimiet"
	}
	if reason == "" {
		alt := t.Altitude
		return Decision{Mode: Ready, Altitude: &alt}, nil
	}
	g.landings[id] = reason
	height := math.Max(0, t.Altitude-Limits.DescentMps*dt)
	mode := Landing
	if height == 0 {
		mode = Landed
	}
	return Decision{Mode: mode, Altitude: &height, Reason: reason}, nil
}
