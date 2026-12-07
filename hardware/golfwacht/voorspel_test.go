package golfwacht

import (
	"testing"
	"time"
)

// zet geeft de module een meting van de brug zoals in de vlucht.
func zet(w *Wacht, nu time.Duration, gap, kam string) {
	w.Regel(nu, "GAP "+gap)
	if kam != "" {
		w.Regel(nu, "KAM "+kam)
	}
	w.Stap(nu)
}

// Het punt van de voorspelling: nu nog ruim boven het water, maar binnen 3 s
// komt een top die te dicht komt. Vroeger bleef het groen tot het te laat was.
func TestWaarschuwtVoorDeGolfEr_is(t *testing.T) {
	w, nu := klaar(t)
	zet(w, nu, "3", "")
	if w.Niveau() != Veilig {
		t.Fatalf("zonder voorspelling: %v", w.Niveau())
	}
	nu += 10 * ms
	zet(w, nu, "3", "1.7 2.5 0.9") // top over 2,5 s laat nog 1,7 vrij
	if w.Niveau() != LetOp {
		t.Fatalf("top op komst: %v, wil letop", w.Niveau())
	}
	nu += 10 * ms
	zet(w, nu, "3", "1.4 0.8 0.5") // over 0,8 s nog maar 1,4
	if w.Niveau() != Gevaar {
		t.Fatalf("top binnen 1 s: %v, wil gevaar", w.Niveau())
	}
}

func TestGevaarPasAlsDeTopDichtbijIs(t *testing.T) {
	w, nu := klaar(t)
	zet(w, nu, "3", "1.4 2.0 0.5") // te laag, maar pas over 2 s: eerst let op
	if w.Niveau() != LetOp {
		t.Fatalf("%v, wil letop", w.Niveau())
	}
}

func TestGolfzone(t *testing.T) {
	w, nu := klaar(t)
	zet(w, nu, "3", "2.5 1.0 1.0") // de volgende top is ok, de hoogst mogelijke niet
	if w.Niveau() != Golfzone {
		t.Fatalf("%v, wil golfzone", w.Niveau())
	}
	nu += 10 * ms
	zet(w, nu, "4", "3.5 1.0 1.3") // hoog genoeg voor elke golf (marge 0,05)
	if w.Niveau() != Veilig {
		t.Fatalf("%v, wil veilig", w.Niveau())
	}
}

func TestSensorNegeertVoorspelling(t *testing.T) {
	w, nu := opDek(t)
	nu = meet(w, nu, 400*time.Millisecond, 1.5)
	w.Regel(nu, "KAM 0.1 0.2 0.1")
	w.Stap(nu)
	if w.Niveau() != Veilig {
		t.Fatalf("de echte sensor kijkt niet vooruit: %v", w.Niveau())
	}
}

func TestOngeldigeKam(t *testing.T) {
	w, nu := klaar(t)
	for _, r := range []string{"KAM", "KAM 1 2", "KAM 1 2 3 4", "KAM a 1 1", "KAM NaN 1 1", "KAM 1 -1 1", "KAM 1 11 1", "KAM 1 1 Inf"} {
		w.Stap(nu)
		w.Regel(nu, r)
		if u := w.Stap(nu); !bevat(u.Regels, "LOG geweigerd: "+r) {
			t.Fatalf("%q niet geweigerd", r)
		}
	}
}

// Parkeersensor: hoe dichter de top, hoe sneller.
func TestParkeerInterval(t *testing.T) {
	for _, c := range []struct {
		n      Niveau
		h, tot float64
		tijd   bool
		want   time.Duration
	}{
		{Veilig, 3, 0, true, -1},
		{Golfzone, 2.5, 1, true, time.Second},
		{LetOp, 1.85, 3, true, 700 * ms},
		{LetOp, 1.65, 3, true, 500 * ms},
		{LetOp, 1.80, 0.5, true, 300 * ms}, // top over 0,5 s: tijd wint
		{LetOp, 1.80, 0.5, false, 650 * ms},
		{Gevaar, 1.45, 1, true, 260 * ms},
		{Gevaar, 1.25, 1, true, 140 * ms},
		{Begrensd, 1.2, 0, true, 0},
	} {
		if got := ParkeerInterval(c.n, c.h, c.tot, c.tijd); (got - c.want).Abs() > time.Millisecond {
			t.Errorf("%v h=%v over %v s: %v, wil %v", c.n, c.h, c.tot, got, c.want)
		}
	}
	// Elk strenger niveau piept sneller dan het traagste van het volgende.
	vorige := 2 * time.Second
	for _, n := range []Niveau{Golfzone, LetOp, Gevaar} {
		traagst := time.Duration(0)
		for h := 1.0; h <= 3; h += 0.01 {
			for tot := 0.0; tot <= 3; tot += 0.1 {
				traagst = max(traagst, ParkeerInterval(n, h, tot, true))
			}
		}
		if traagst >= vorige {
			t.Errorf("%v piept trager (%v) dan het mildere niveau (%v)", n, traagst, vorige)
		}
		vorige = traagst
	}
}

func TestLetOpSnellerAlsDeTopNadert(t *testing.T) {
	piepen := func(kam string) int {
		w, nu := klaar(t)
		zet(w, nu, "3", kam)
		n, vorige := 0, false
		for i := 0; i < 300; i++ { // 3 s
			nu += 10 * ms
			zet(w, nu, "3", kam)
			klinkt := w.Stap(nu).ToonHz != 0
			if klinkt && !vorige {
				n++
			}
			vorige = klinkt
		}
		return n
	}
	ver, dicht := piepen("1.7 2.8 0.9"), piepen("1.7 0.3 0.9")
	if 2*dicht < 3*ver || ver < 3 {
		t.Fatalf("top ver weg %d piepen, dichtbij %d", ver, dicht)
	}
}

func TestRitmeBegintMeteen(t *testing.T) {
	w, nu := klaar(t)
	zet(w, nu, "3", "")
	for _, c := range []struct{ gap, kam string }{{"3", "1.7 2.9 0.9"}, {"1.4", ""}, {"1.2", ""}} {
		nu += 1777 * ms // willekeurig moment in de klok
		w.Regel(nu, "GAP "+c.gap)
		if c.kam != "" {
			w.Regel(nu, "KAM "+c.kam)
		}
		if u := w.Stap(nu); u.ToonHz == 0 {
			t.Fatalf("gap %s: de eerste piep moet meteen komen (%v)", c.gap, w.Niveau())
		}
	}
}

// Zoals een parkeersensor: één toon, steeds sneller, op het einde aanhoudend.
func TestParkeersensorPerNiveau(t *testing.T) {
	// ritme geeft het aantal piepen en de totale toonduur in 3 s.
	ritme := func(gap, kam string) (int, time.Duration) {
		w, nu := klaar(t)
		for i := 0; i < 100; i++ { // 1 s op veilige hoogte: opstijgklank voorbij
			nu += 10 * ms
			zet(w, nu, "4", "3.5 1 1.5")
		}
		n, aan, vorige := 0, time.Duration(0), false
		for i := 0; i < 300; i++ {
			nu += 10 * ms
			w.Regel(nu, "GAP "+gap)
			if kam != "" {
				w.Regel(nu, "KAM "+kam)
			}
			hz := w.Stap(nu).ToonHz
			if hz != 0 && hz != ParkeerHz {
				t.Fatalf("gap %s: %d Hz, wil enkel %d", gap, hz, ParkeerHz)
			}
			if hz != 0 && !vorige {
				n++
			}
			if hz != 0 {
				aan += 10 * ms
			}
			vorige = hz != 0
		}
		if w.Failsafe() != Geen {
			t.Fatalf("onverwachte failsafe %v", w.Failsafe())
		}
		return n, aan
	}
	veilig, _ := ritme("4", "3.5 1 1.5")
	golfzone, _ := ritme("3", "2.5 1 1")
	letop, _ := ritme("1.8", "")
	gevaar, _ := ritme("1.35", "")
	_, begrensd := ritme("1.2", "")
	if veilig != 0 {
		t.Errorf("veilig is stil, zoals een auto zonder obstakel: %d piepen", veilig)
	}
	if !(golfzone >= 2 && letop > golfzone && gevaar > letop) {
		t.Errorf("piepen in 3 s: golfzone %d, let op %d, gevaar %d: moet telkens sneller", golfzone, letop, gevaar)
	}
	if begrensd < 2900*ms {
		t.Errorf("begrensd: aanhoudende toon, maar maar %v van 3 s", begrensd)
	}
}

func TestMeldingOverstemtGeenAlarm(t *testing.T) {
	w, nu := klaar(t)
	nu += time.Second
	zet(w, nu, "1.2", "")
	w.speel(KlankVerbonden)
	for i := 0; i < 30; i++ {
		nu += 10 * ms
		if hz := w.Stap(nu).ToonHz; hz != ParkeerHz {
			t.Fatalf("de aanhoudende toon moet blijven: %d Hz", hz)
		}
	}
	// De noodstop klinkt wel altijd, met een eigen dalende toon.
	w.Knop(nu, true)
	w.Knop(nu+40*ms, true)
	if hz := w.Stap(nu + 50*ms).ToonHz; hz < 2400 || hz > 2600 {
		t.Fatalf("noodstop begint hoog en daalt: %d Hz", hz)
	}
	if hz := w.Stap(nu + 400*ms).ToonHz; hz >= 1200 {
		t.Fatalf("noodstop moet gedaald zijn: %d Hz", hz)
	}
}

func TestKlanken(t *testing.T) {
	k := Klank{Stukken: []Stuk{glij(100, 1000, 2000), rust(50), toon(50, 3000)}}
	for _, c := range []struct {
		t     time.Duration
		hz    uint32
		bezig bool
	}{{0, 1000, true}, {50 * ms, 1500, true}, {120 * ms, 0, true}, {170 * ms, 3000, true}, {200 * ms, 0, false}} {
		if hz, b := k.HzOp(c.t); hz != c.hz || b != c.bezig {
			t.Errorf("op %v: %d %v", c.t, hz, b)
		}
	}
	if k.Duur() != 200*ms {
		t.Error(k.Duur())
	}
	// Het profiel tel je aan het aantal piepen.
	for n := 1; n <= len(Profielen); n++ {
		piep, vorige := 0, false
		p := KlankProfiel(n)
		for t := time.Duration(0); t < p.Duur(); t += 5 * ms {
			hz, _ := p.HzOp(t)
			if hz != 0 && !vorige {
				piep++
			}
			vorige = hz != 0
		}
		if piep != n {
			t.Errorf("profiel %d: %d piepen", n, piep)
		}
	}
}

func TestMeldingenBijGebeurtenissen(t *testing.T) {
	w := Nieuw()
	if w.klank.Naam != "opstart" {
		t.Fatal("opstartmelodie")
	}
	w.Regel(100*ms, "MODUS dek")
	if w.klank.Naam != "verbonden" {
		t.Fatalf("brug verbonden: %q", w.klank.Naam)
	}
	w.Regel(200*ms, "MODUS vlucht")
	if w.klank.Naam != "opstijgen" {
		t.Fatalf("opstijgen: %q", w.klank.Naam)
	}
	w.Stap(1500 * ms)
	if w.klank.Naam != "failsafe" {
		t.Fatalf("brug 1,3 s stil in de lucht: %q", w.klank.Naam)
	}
	w.Regel(1600*ms, "RESET")
	if w.klank.Naam != "nieuwe oefening" {
		t.Fatalf("nieuwe oefening: %q", w.klank.Naam)
	}
}

// Een passieve buzzer klinkt pas luid genoeg bij tonen van minstens 80 ms
// tussen 2 en 3,5 kHz; kortere klinken als een klikje.
func TestTonenLangGenoegEnHoorbaar(t *testing.T) {
	for _, c := range []struct{ gap, kam string }{{"3", "2.5 1 1"}, {"1.8", ""}, {"1.4", ""}, {"1.2", ""}} {
		w, nu := klaar(t)
		kortste, lengte, stilGezien := time.Hour, time.Duration(0), false
		for i := 0; i < 600; i++ { // 6 s
			nu += 10 * ms
			zet(w, nu, c.gap, c.kam)
			hz := w.Stap(nu).ToonHz
			// Opstijgklank en niveauwissel voorbij, en pas meten vanaf een stilte:
			// anders telt een half afgeknipte eerste piep mee.
			if stilGezien = stilGezien || (i >= 100 && hz == 0); !stilGezien {
				continue
			}
			if hz != 0 && (hz < 2000 || hz > 3500) {
				t.Errorf("gap %s: %d Hz is te zacht op een passieve buzzer", c.gap, hz)
			}
			if hz != 0 {
				lengte += 10 * ms
			} else if lengte > 0 {
				kortste, lengte = min(kortste, lengte), 0
			}
		}
		if kortste != time.Hour && kortste < 80*ms {
			t.Errorf("gap %s: toon van %v, wil minstens 80 ms", c.gap, kortste)
		}
	}
}

// Zonder brug waarschuwt de module niet voor golven: dat moet je horen.
func TestHerinneringZonderBrug(t *testing.T) {
	w := Nieuw()
	nu := opstartDuur
	for ; w.Kalibreert(); nu += 10 * ms {
		w.IMU(nu, bureau, 0.01)
		w.Knop(nu, false)
	}
	tonen := 0
	for eind := nu + 5*time.Second; nu < eind; nu += 10 * ms {
		w.IMU(nu, bureau, 0.01)
		if w.Stap(nu).ToonHz != 0 {
			tonen++
		}
	}
	if tonen == 0 {
		t.Fatal("geen herinnering zonder brug")
	}
	if w.Failsafe() != Geen {
		t.Fatalf("op het dek zonder brug geen failsafe: %v", w.Failsafe())
	}
	// Met de brug op het dek: stil.
	w.Regel(nu, "MODUS dek")
	for eind := nu + 5*time.Second; nu < eind; nu += 10 * ms {
		w.Regel(nu, "MODUS dek")
		w.IMU(nu, bureau, 0.01)
		if hz := w.Stap(nu).ToonHz; hz != 0 && nu > eind-4*time.Second {
			t.Fatalf("op het dek met brug hoort het stil te zijn: %d Hz", hz)
		}
	}
}

func TestToonTest(t *testing.T) {
	w := Nieuw()
	nu := 2 * time.Second
	w.Regel(nu, "MODUS dek")
	w.Regel(nu, "TOON 2700 500")
	if hz := w.Stap(nu + 100*ms).ToonHz; hz != 2700 {
		t.Fatalf("op het dek: %d Hz", hz)
	}
	if hz := w.Stap(nu + 600*ms).ToonHz; hz != 0 {
		t.Fatalf("na 500 ms stil: %d Hz", hz)
	}
	w2, nu2 := klaar(t)
	for _, r := range []string{"TOON 2700 500", "TOON", "TOON 50 100", "TOON 2700 99999", "TOON a b"} {
		w2.Regel(nu2, r)
		if u := w2.Stap(nu2); !bevat(u.Regels, "LOG geweigerd: "+r) {
			t.Fatalf("%q niet geweigerd (in de lucht of ongeldig)", r)
		}
	}
}
