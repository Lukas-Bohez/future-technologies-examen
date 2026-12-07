package golfwacht

import "math"

const (
	kalibratieMetingen = 100  // ~1 s bij 100 Hz
	filterGewicht      = 0.04 // aandeel van de versnellingsmeter per meting
)

// Houding schat de richting van de zwaartekracht in de assen van de sensor.
// De module mag in elke stand gemonteerd zijn: bij het kalibreren onthouden we
// "waterpas" als referentie en meten we de kanteling daartegenover.
type Houding struct {
	ref, g, bias [3]float64
	somA, somG   [3]float64
	n            int
	Klaar        bool
}

// Kalibreer verzamelt stille metingen. Beweegt de module, dan begint het opnieuw.
// Geeft true zodra referentie en gyroscoopafwijking vastliggen.
func (h *Houding) Kalibreer(m Meting) bool {
	if math.Abs(lengte(m.A)-1) > 0.1 || lengte(m.Gyro) > 20 {
		h.somA, h.somG, h.n = [3]float64{}, [3]float64{}, 0
		return false
	}
	for i := range 3 {
		h.somA[i] += m.A[i]
		h.somG[i] += m.Gyro[i]
	}
	h.n++
	if h.n < kalibratieMetingen {
		return false
	}
	for i := range 3 {
		h.ref[i] = h.somA[i] / float64(h.n)
		h.bias[i] = h.somG[i] / float64(h.n)
	}
	h.g = h.ref
	h.somA, h.somG, h.n = [3]float64{}, [3]float64{}, 0
	h.Klaar = true
	return true
}

// Werk past de schatting aan: de gyroscoop draait de zwaartekrachtvector mee,
// de versnellingsmeter trekt hem traag terug zolang er geen schokken zijn.
func (h *Houding) Werk(m Meting, dt float64) {
	if !h.Klaar {
		return
	}
	var w [3]float64
	for i := range 3 {
		w[i] = (m.Gyro[i] - h.bias[i]) * math.Pi / 180
	}
	// Een vaste vector in de wereld draait in de sensorassen tegengesteld: dv/dt = -w × v.
	k := kruis(w, h.g)
	for i := range 3 {
		h.g[i] -= k[i] * dt
	}
	if a := lengte(m.A); a > 0.8 && a < 1.2 {
		for i := range 3 {
			h.g[i] += filterGewicht * (m.A[i] - h.g[i])
		}
	}
}

// KantelingGr is de hoek tussen waterpas en de huidige stand, in graden.
func (h *Houding) KantelingGr() float64 {
	if !h.Klaar {
		return 0
	}
	c := (h.g[0]*h.ref[0] + h.g[1]*h.ref[1] + h.g[2]*h.ref[2]) / (lengte(h.g) * lengte(h.ref))
	return math.Acos(math.Max(-1, math.Min(1, c))) * 180 / math.Pi
}

func lengte(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }

func kruis(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
