package main

import "math"

// De parkeersensor van de golfwacht (Nabij) volgt automatisch elk obstakel dat
// de vluchtfysica kent: hij tast met dezelfde botsingscontrole als de fysica
// (blocked op aarde, moonBlocked op de maan). Een nieuw soort obstakel dat de
// drone tegenhoudt, piept dus vanzelf, zonder dat iemand het hier moet toevoegen.

// nabijStap: zo grof tast de sensor eerst; daarna verfijnt hij tot ~2 cm.
const nabijStap = .25

// nabijRichtingen: de 26 richtingen naar de buren van een kubus (opzij, boven,
// onder en schuin), elk met lengte 1.
var nabijRichtingen = func() [][3]float64 {
	var out [][3]float64
	for x := -1.0; x <= 1; x++ {
		for y := -1.0; y <= 1; y++ {
			for z := -1.0; z <= 1; z++ {
				if l := math.Sqrt(x*x + y*y + z*z); l > 0 {
					out = append(out, [3]float64{x / l, y / l, z / l})
				}
			}
		}
	}
	return out
}()

// collides zegt of de drone met zijn middelpunt op (x, y, z) ergens tegen botst,
// zoals de vluchtfysica het ziet.
func collides(realm string, x, y, z float64, seed ...uint32) bool {
	if realm == moonRealm {
		return moonBlocked(x, y, z)
	}
	return seaCoast.blocked(x, y, z, seed...)
}

// probeNearest is hoe ver de drone in de kortste van 26 richtingen kan vliegen
// voor hij botst, tot nabijBereik.
func probeNearest(realm string, x, y, z float64, seed ...uint32) float64 {
	if collides(realm, x, y, z, seed...) {
		return 0
	}
	best := nabijBereik
	for _, d := range nabijRichtingen {
		vrij, raak := 0.0, -1.0
		for r := nabijStap; r <= best; r += nabijStap {
			if collides(realm, x+d[0]*r, y+d[1]*r, z+d[2]*r, seed...) {
				raak = r
				break
			}
			vrij = r
		}
		if raak < 0 {
			continue
		}
		for range 4 { // halveren: tot op 0,25 m / 16
			m := (vrij + raak) / 2
			if collides(realm, x+d[0]*m, y+d[1]*m, z+d[2]*m, seed...) {
				raak = m
			} else {
				vrij = m
			}
		}
		best = math.Min(best, vrij)
	}
	return best
}

// nabij is de afstand voor de parkeersensor: de taster, plus op aarde de exacte
// afstand tot grond en blokken (vult de gaten tussen de richtingen) en tot
// ballonnen en meeuwen (die bewegen en houden de drone niet tegen).
func (p *seaPilot) nabij(t float64, seed ...uint32) float64 {
	d := probeNearest(p.Realm, p.X, p.Y, p.Z, seed...)
	if p.Realm != moonRealm {
		d = math.Min(d, math.Min(seaCoast.nearest(p.X, p.Y, p.Z, seed...), hazardNearest(p.X, p.Y, p.Z, t, seed...)))
	} else {
		d = math.Min(d, arenaNearest(p.X, p.Y, p.Z, t))
	}
	return d
}
