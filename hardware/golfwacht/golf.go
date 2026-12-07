package golfwacht

import "math"

// Golfberekening voor een echte drone boven zee, met lineaire (Airy) golftheorie.
// Uitleg en bronnen: docs/golfberekening.md.
//
// Eén golf is een sinus: η(t) = H/2 · sin(2π·t/T − 2π·x/L).
//   - de top ligt H/2 boven het gemiddelde zeeniveau;
//   - het water stijgt het snelst als de sinus door nul gaat: (H/2)·(2π/T) = π·H/T;
//   - op diep water is de golflengte L = g·T²/2π en de snelheid c = g·T/2π.
//
// Op zee zijn de golven niet even hoog. Met de Rayleigh-verdeling is de hoogste
// golf uit 1000 ongeveer 1,86 keer de significante golfhoogte Hs (het gemiddelde
// van het hoogste derde van de golven).

const (
	Zwaartekracht = 9.81
	// Hmax / Hs voor 1000 golven (Rayleigh, Coastal Engineering Manual).
	HoogsteGolfFactor = 1.86
)

// HoogsteGolf is de hoogste golf (top tot dal) die je mag verwachten bij Hs.
func HoogsteGolf(hs float64) float64 { return HoogsteGolfFactor * hs }

// Kamhoogte: hoe ver de top van een golf met hoogte h boven het gemiddelde zeeniveau ligt.
func Kamhoogte(h float64) float64 { return h / 2 }

// Golflengte op diep water bij periode t (s).
func Golflengte(t float64) float64 { return Zwaartekracht * t * t / (2 * math.Pi) }

// Golfsnelheid op diep water bij periode t (s).
func Golfsnelheid(t float64) float64 { return Zwaartekracht * t / (2 * math.Pi) }

// StijgsnelheidWater is hoe snel het wateroppervlak hoogstens omhoog komt: π·H/T.
func StijgsnelheidWater(h, t float64) float64 { return math.Pi * h / t }

// VeiligeHoogte is de laagste hoogte boven het gemiddelde zeeniveau waarop de
// drone nog veilig hangt: boven de hoogste top, plus wat het water stijgt
// tijdens de reactietijd, plus een vaste marge voor romp en meetfout.
func VeiligeHoogte(hs, periode, reactieS, margeM float64) float64 {
	h := HoogsteGolf(hs)
	return Kamhoogte(h) + StijgsnelheidWater(h, periode)*reactieS + margeM
}

// TijdTotKam: hoe lang het duurt tot het water van hoogte nu (m boven gemiddeld
// zeeniveau, stijgend) de top bereikt, bij een sinus met hoogte h en periode t.
func TijdTotKam(nu, h, t float64) float64 {
	a := h / 2
	if a <= 0 {
		return math.Inf(1)
	}
	fase := math.Asin(math.Max(-1, math.Min(1, nu/a))) // op de stijgende flank
	return (math.Pi/2 - fase) / (2 * math.Pi / t)
}

// VoorspelLaagste kijkt vooruit voor een drone die op hoogte y blijft hangen
// boven water dat volgens water(t) beweegt: de kleinste vrije hoogte in de
// komende vooruit seconden (in stappen van stap), en na hoeveel seconden die
// komt. Nu telt mee; over is dan 0. De server rekent op dezelfde manier
// (voorspelGolf in sea_room.go, een ander Go-module).
func VoorspelLaagste(y float64, water func(t float64) float64, nu, vooruit, stap float64) (vrij, over float64) {
	vrij = y - water(nu)
	for i := 1; float64(i)*stap <= vooruit+1e-9; i++ {
		tau := float64(i) * stap
		if g := y - water(nu+tau); g < vrij-1e-9 {
			vrij, over = g, tau
		}
	}
	return vrij, over
}
