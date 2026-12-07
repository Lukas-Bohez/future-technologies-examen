package safety

import (
	"math"
	"testing"
)

// Dezelfde gevallen als src/flight-safety.test.mjs.

var normal = Telemetry{Altitude: 3, BatteryPercent: 80, WindMps: 1, LinkAgeSeconds: 0}

func eval(t *testing.T, g *Gate, id int, tel *Telemetry, dt float64) Decision {
	t.Helper()
	d, err := g.Evaluate(id, tel, dt)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestGecontroleerdeLanding(t *testing.T) {
	faults := map[string]func(*Telemetry){
		"batterij":   func(x *Telemetry) { x.BatteryPercent = 20 },
		"verbinding": func(x *Telemetry) { x.LinkAgeSeconds = 2 },
		"wind":       func(x *Telemetry) { x.WindMps = 10 },
		"regen":      func(x *Telemetry) { x.Raining = true },
	}
	for name, fault := range faults {
		t.Run(name, func(t *testing.T) {
			g := New()
			if d := eval(t, g, 1, &normal, 1); d.Mode != Ready {
				t.Fatalf("eerst klaar, kreeg %s", d.Mode)
			}
			bad := normal
			fault(&bad)
			d := eval(t, g, 1, &bad, 1)
			if d.Mode != Landing || math.Abs(*d.Altitude-2.4) > 1e-9 {
				t.Fatalf("verwacht landing op 2,4 m, kreeg %s %v", d.Mode, *d.Altitude)
			}
			// Ook als alles weer normaal lijkt: blijven landen.
			if d := eval(t, g, 1, &normal, 10); d.Mode != Landed {
				t.Fatalf("verwacht geland, kreeg %s", d.Mode)
			}
			if d := eval(t, g, 2, &normal, 1); d.Mode != Ready {
				t.Fatalf("andere drone blijft klaar, kreeg %s", d.Mode)
			}
		})
	}
}

func TestNoodstopBlokkeertAlle1000Starts(t *testing.T) {
	g := New()
	g.Stop()
	ground := normal
	ground.Altitude = 0
	for id := 0; id < 1000; id++ {
		if d := eval(t, g, id, &ground, 1); d.Mode != Landed {
			t.Fatalf("drone %d: %s", id, d.Mode)
		}
	}
}

func TestVerdwenenDroneBlijftOnbekend(t *testing.T) {
	g := New()
	if d := eval(t, g, 1, nil, 1); d.Mode != Unknown || d.Altitude != nil {
		t.Fatalf("verwacht onbekend zonder hoogte, kreeg %+v", d)
	}
	if d := eval(t, g, 1, &normal, 1); d.Mode != Landing {
		t.Fatalf("na terugkeer: landen, kreeg %s", d.Mode)
	}
}

func TestOngeldigeTelemetrieEnTijdstap(t *testing.T) {
	g := New()
	for _, bad := range []Telemetry{
		{Altitude: -1, BatteryPercent: 50},
		{Altitude: 1, BatteryPercent: 101},
		{Altitude: math.NaN(), BatteryPercent: 50},
		{Altitude: 1, BatteryPercent: 50, WindMps: math.Inf(1)},
	} {
		if d := eval(t, g, 7, &bad, 0.1); d.Mode != Unknown {
			t.Fatalf("%+v: verwacht onbekend, kreeg %s", bad, d.Mode)
		}
	}
	if _, err := g.Evaluate(1, &normal, -1); err != ErrBadStep {
		t.Fatalf("negatieve tijdstap moet falen, kreeg %v", err)
	}
}
