package golfwacht

import "time"

// Stuk is één deel van een klank: een vaste toon (Van == Naar), een glijtoon
// (Van != Naar) of een rust (beide 0).
type Stuk struct {
	Duur      time.Duration
	Van, Naar uint32
}

// Klank is een korte melding die één keer speelt, over het ritme van het
// niveau heen. Een gewone klank zwijgt als er een alarm loopt; een belangrijke
// (noodstop, failsafe) klinkt altijd.
type Klank struct {
	Naam       string
	Stukken    []Stuk
	Belangrijk bool
}

func toon(ms int, hz uint32) Stuk { return Stuk{time.Duration(ms) * time.Millisecond, hz, hz} }
func glij(ms int, van, naar uint32) Stuk {
	return Stuk{time.Duration(ms) * time.Millisecond, van, naar}
}
func rust(ms int) Stuk { return Stuk{Duur: time.Duration(ms) * time.Millisecond} }

// De tonen blijven tussen 700 en 3500 Hz: daar klinkt een kleine passieve
// buzzer het luidst. Drie stijgende noten zijn C7, E7 en G7.
var (
	KlankOpstart        = Klank{"opstart", []Stuk{toon(120, 2093), rust(40), toon(120, 2637), rust(40), toon(220, 3136)}, false}
	KlankGekalibreerd   = Klank{"gekalibreerd", []Stuk{glij(150, 1500, 3000)}, false}
	KlankVerbonden      = Klank{"verbonden", []Stuk{toon(80, 1760), rust(40), toon(140, 2637)}, false}
	KlankBrugWeg        = Klank{"brug weg", []Stuk{toon(80, 2637), rust(40), toon(180, 1760)}, false}
	KlankOpstijgen      = Klank{"opstijgen", []Stuk{glij(350, 1200, 2800)}, false}
	KlankNieuweOefening = Klank{"nieuwe oefening", []Stuk{toon(80, 2093), toon(80, 2637), toon(80, 3136), toon(160, 2093)}, false}
	KlankNoodstop       = Klank{"noodstop", []Stuk{glij(450, 2600, 700), rust(80), toon(250, 700)}, true}
	KlankFailsafe       = Klank{"failsafe", []Stuk{toon(130, 2000), rust(30), toon(130, 1500), rust(30), toon(250, 1000)}, true}
)

// KlankProfiel piept zo vaak als het nummer van het profiel: 1 = Mini 2, ...
func KlankProfiel(nummer int) Klank {
	k := Klank{Naam: "profiel"}
	for i := 0; i < nummer; i++ {
		k.Stukken = append(k.Stukken, toon(80, 2000), rust(140))
	}
	return k
}

// Duur is hoe lang de klank speelt.
func (k Klank) Duur() time.Duration {
	var d time.Duration
	for _, s := range k.Stukken {
		d += s.Duur
	}
	return d
}

// HzOp geeft de toonhoogte op tijd t na het begin, en of de klank nog speelt.
func (k Klank) HzOp(t time.Duration) (uint32, bool) {
	if t < 0 {
		return 0, false
	}
	for _, s := range k.Stukken {
		if t < s.Duur {
			if s.Van == s.Naar {
				return s.Van, true
			}
			f := float64(t) / float64(s.Duur)
			return uint32(float64(s.Van) + f*(float64(s.Naar)-float64(s.Van))), true
		}
		t -= s.Duur
	}
	return 0, false
}

// speel start een klank. Een gewone klank onderbreekt geen belangrijke.
func (w *Wacht) speel(k Klank) {
	if _, bezig := w.klank.HzOp(w.nu - w.klankStart); bezig && w.klank.Belangrijk && !k.Belangrijk {
		return
	}
	w.klank, w.klankStart = k, w.nu
}

// alarm is waar als het ritme van het niveau of een failsafe nu belangrijk is.
func (w *Wacht) alarm() bool {
	return w.failsafe > Geen || (w.actief() && w.niveau >= LetOp)
}
