package golfwacht

import (
	"math"
	"testing"
)

func bijna(t *testing.T, naam string, kreeg, wil, tol float64) {
	t.Helper()
	if math.Abs(kreeg-wil) > tol {
		t.Errorf("%s: %.4f, wil %.4f", naam, kreeg, wil)
	}
}

// Nagerekend met het voorbeeld uit de bron: T = 12 s geeft ~225 m en ~18,7 m/s.
func TestDiepWater(t *testing.T) {
	bijna(t, "golflengte 12 s", Golflengte(12), 224.8, 0.1)
	bijna(t, "snelheid 12 s", Golfsnelheid(12), 18.7, 0.05)
}

// Storm aan de Belgische kust: Hs 4,25 m, piekperiode 9,87 s (eens per 10 jaar).
func TestStormOostende(t *testing.T) {
	h := HoogsteGolf(4.25)
	bijna(t, "hoogste golf", h, 7.905, 1e-9)
	bijna(t, "top boven zeeniveau", Kamhoogte(h), 3.9525, 1e-9)
	bijna(t, "water stijgt", StijgsnelheidWater(h, 9.87), 2.516, 0.001)
	bijna(t, "golflengte", Golflengte(9.87), 152.1, 0.1)
}

// Rustige dag (voorbeeld): Hs 1 m, periode 5 s, reactie 0,5 s, marge 0,5 m.
func TestVeiligeHoogteRustigeDag(t *testing.T) {
	// 0,93 + 1,169 × 0,5 + 0,5
	bijna(t, "veilige hoogte", VeiligeHoogte(1, 5, 0.5, 0.5), 0.93+math.Pi*1.86/5*0.5+0.5, 1e-9)
	bijna(t, "afgerond", VeiligeHoogte(1, 5, 0.5, 0.5), 2.01, 0.01)
}

// De sinus zelf: vanaf het gemiddelde zeeniveau duurt het een kwart periode tot de top.
func TestTijdTotKam(t *testing.T) {
	bijna(t, "kwart periode", TijdTotKam(0, 2, 8), 2, 1e-9)
	bijna(t, "al op de top", TijdTotKam(1, 2, 8), 0, 1e-9)
	bijna(t, "halverwege omhoog", TijdTotKam(0.5, 2, 6), 1, 1e-9) // asin(0,5) = 30°: nog 60° = 1/6 periode
}

// Eén sinusgolf met de top 1 m boven gemiddeld en periode 4 s: de top komt
// op t = 1 s. Een drone op 3 m heeft daar nog 2 m vrij.
func TestVoorspelLaagste(t *testing.T) {
	golf := func(t float64) float64 { return math.Sin(2 * math.Pi * t / 4) }
	vrij, over := VoorspelLaagste(3, golf, 0, 3, 0.1)
	bijna(t, "vrij", vrij, 2, 1e-9)
	bijna(t, "over", over, 1, 1e-9)
	// Nu het laagste: over = 0.
	if _, over := VoorspelLaagste(3, golf, 1, 0.5, 0.1); over != 0 {
		t.Fatalf("top nu, toch over %v s", over)
	}
	// Niet verder kijken dan gevraagd: de top over 3 s valt buiten 2 s.
	if vrij, _ := VoorspelLaagste(3, golf, 2, 2, 0.1); vrij < 2.5 {
		t.Fatalf("keek te ver vooruit: %v", vrij)
	}
}
