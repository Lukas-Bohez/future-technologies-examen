package golfwacht

import "time"

// Licht- en geluidspatronen. Elk niveau heeft een eigen geluid, zodat je zonder
// kijken weet wat er aan de hand is. Het ritme begint meteen bij een nieuw
// niveau. Failsafes gaan altijd voor; korte meldingen (klank.go) klinken erover.
//
// Een kleine passieve buzzer klinkt het luidst tussen ongeveer 2 en 4 kHz, en
// een toon korter dan ~100 ms klinkt als een zacht klikje. Daarom duren de
// tonen minstens 80 ms en blijven ze in dat gebied.
//
// Boven de golven werkt het als de parkeersensor van een auto: één toon, die
// sneller piept naarmate de golftop dichterbij komt, en aanhoudt vlak bij het
// water. Zie ParkeerInterval.
//
//	dek          cyaan ademend, stil; zonder brug blauw ademend met een
//	             herinnering (twee dalende tonen) elke 5 s
//	veilig       groen, stil (vrij, zoals een auto zonder obstakel)
//	golfzone     groen met gele flits, piep elke seconde
//	letop        geel, piep elke 0,7 tot 0,3 s
//	gevaar       oranjerood flikkerend 10 Hz, piep elke 0,26 tot 0,14 s
//	begrensd     rood/wit stroboscoop 16 Hz, aanhoudende toon
//	te schuin    paars flikkerend, 2,2 kHz
//	stilhangen   blauw knipperend 2 Hz, korte toon 1,9 kHz elke seconde
//	terugkeren   blauw/wit wisselend 3 Hz, dubbele piep 2,3 kHz
//	landen       rood knipperend 1 Hz, lage toon 800 Hz
//	motoren_uit  rood/blauw stroboscoop 20 Hz, 3 s doorlopend, daarna elke 2 s
func (w *Wacht) patroon(nu time.Duration) Uitvoer {
	u := w.ritme(nu)
	if hz, bezig := w.klank.HzOp(nu - w.klankStart); bezig && (w.klank.Belangrijk || !w.alarm()) {
		u.ToonHz = hz
	}
	return u
}

func (w *Wacht) ritme(nu time.Duration) Uitvoer {
	ms := nu.Milliseconds()
	aan := func(periode, duur int64) bool { return ms%periode < duur }
	kleur := func(r, g, b uint8) Uitvoer { return Uitvoer{R: r, G: g, B: b} }
	met := func(u Uitvoer, hz uint32, klinkt bool) Uitvoer {
		if klinkt {
			u.ToonHz = hz
		}
		return u
	}
	uit := Uitvoer{}

	switch {
	case nu < opstartDuur:
		// Zelftest: elke kleur apart. De melodie komt van KlankOpstart.
		return [3]Uitvoer{kleur(255, 0, 0), kleur(0, 255, 0), kleur(0, 0, 255)}[ms/400]
	case nu < w.bevestigTot:
		if aan(200, 100) {
			return kleur(255, 255, 255)
		}
		return uit
	case w.failsafe == MotorenUit:
		u := kleur(0, 0, 255)
		if aan(100, 50) {
			u = kleur(255, 0, 0)
		}
		return met(u, 3500, nu-w.failsafeOp < 3*time.Second || aan(2000, 200))
	case w.failsafe == Landen:
		if !aan(1000, 500) {
			return uit
		}
		return met(kleur(255, 0, 0), 800, aan(1000, 300))
	case w.failsafe == Terugkeren:
		u := kleur(0, 0, 255)
		if aan(333, 166) {
			u = kleur(255, 255, 255)
		}
		return met(u, 2300, ms%1500 < 100 || (ms%1500 >= 200 && ms%1500 < 300))
	case w.failsafe == Stilhangen:
		if !aan(500, 250) {
			return uit
		}
		return met(kleur(0, 0, 255), 1900, aan(1000, 80))
	case !w.houding.Klaar:
		// Kalibreren: zwak wit, hou de module stil.
		return kleur(40, 40, 40)
	case w.vliegt() && w.kanteling > w.Profiel().MaxKantelingGr:
		if !aan(125, 60) {
			return uit
		}
		return met(kleur(255, 0, 255), 2200, true)
	case !w.tempOK():
		if !aan(1000, 500) {
			return uit
		}
		return kleur(120, 0, 255)
	case w.actief():
		return w.nabijheid((nu - w.niveauSinds).Milliseconds())
	}
	// Op het dek: zacht ademen. Blauw zolang de brug zwijgt, met elke 5 s een
	// herinnering: zonder brug waarschuwt de module niet voor golven.
	d := ms % 2000
	if d > 1000 {
		d = 2000 - d
	}
	licht := uint8(10 + d*110/1000)
	if !w.brugGezien || w.nu-w.laatsteBrug >= LinkStil {
		u := kleur(0, 0, licht)
		switch f := ms % 5000; {
		case f < 150:
			u.ToonHz = 2600
		case f >= 200 && f < 350:
			u.ToonHz = 2000
		}
		return u
	}
	return kleur(0, licht, licht)
}

// ParkeerHz is de toon van de parkeersensor. Kies de toonhoogte waarop jouw
// buzzer het luidst klinkt: go run ./brug -toontest.
const ParkeerHz = 2700

// ParkeerInterval is de tijd tussen twee piepen, zoals bij een parkeersensor:
// hoe minder vrije hoogte er komt (h, in meter) en hoe sneller die golftop er
// is (totKam, in seconden), hoe korter. Het snelste van de twee telt. Elk
// strenger niveau piept sneller dan het vorige; 0 betekent een aanhoudende
// toon, -1 stil. Spelparameters, geen fabrieksgegevens.
func ParkeerInterval(n Niveau, h, totKam float64, metTijd bool) time.Duration {
	// lijn gaat lineair van a (bij h = van) naar b (bij h = naar), begrensd.
	lijn := func(van, naar, a, b float64) float64 {
		f := max(0, min(1, (van-h)/(van-naar)))
		return a + f*(b-a)
	}
	var s float64
	switch n {
	case Golfzone:
		return time.Second
	case LetOp:
		s = lijn(1.85, 1.45, 0.70, 0.30)
		if metTijd {
			s = min(s, 0.15+0.2*max(0, totKam))
		}
		s = max(0.30, min(0.70, s))
	case Gevaar:
		s = lijn(1.45, 1.25, 0.26, 0.14)
		if metTijd {
			s = min(s, 0.14+0.12*max(0, totKam))
		}
		s = max(0.14, min(0.26, s))
	case Begrensd:
		return 0
	default:
		return -1
	}
	return time.Duration(s * float64(time.Second))
}

// parkeerInterval past ParkeerInterval toe op wat de module nu weet. Met de
// voorspelling telt de laagste vrije hoogte die eraan komt.
func (w *Wacht) parkeerInterval() time.Duration {
	h, _, _ := w.hoogte()
	vooruit := w.bron == BronSim && w.kamGeldig
	if vooruit {
		h = min(h, w.voorspeld)
	}
	return ParkeerInterval(w.niveau, h, w.totKam, vooruit)
}

// nabijheid speelt licht en parkeersensor van het niveau; t is de tijd sinds
// het niveau begon. Het ritme houdt zijn eigen klok bij: zo versnelt het
// vloeiend in plaats van te haperen als het interval verandert.
func (w *Wacht) nabijheid(t int64) Uitvoer {
	var u Uitvoer
	switch w.niveau {
	case Golfzone:
		u = Uitvoer{G: 200}
		if t%1000 < 120 {
			u = Uitvoer{R: 255, G: 220}
		}
	case LetOp:
		u = Uitvoer{R: 255, G: 160}
	case Gevaar:
		if t%100 < 50 {
			u = Uitvoer{R: 255, G: 40}
		}
	case Begrensd:
		u = Uitvoer{R: 255, G: 255, B: 255}
		if t%62 < 31 {
			u = Uitvoer{R: 255}
		}
	default:
		return Uitvoer{G: 180}
	}
	if w.stil {
		return u // piepen uit: enkel het licht toont hoe dichtbij
	}
	iv := w.parkeerInterval()
	if iv == 0 {
		u.ToonHz = ParkeerHz
		return u
	}
	// Nieuwe piep als het tijd is; wordt het interval korter, dan meteen.
	if w.nu >= w.volgendePiep || w.nu-w.piepStart >= iv {
		w.piepStart, w.volgendePiep = w.nu, w.nu+iv
	}
	// Piep van hoogstens 120 ms, en altijd een hoorbare stilte erna.
	if w.nu-w.piepStart < min(120*time.Millisecond, iv*6/10) {
		u.ToonHz = ParkeerHz
	}
	return u
}
