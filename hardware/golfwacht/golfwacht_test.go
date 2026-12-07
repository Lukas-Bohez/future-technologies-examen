package golfwacht

import (
	"math"
	"strings"
	"testing"
	"time"
)

const ms = time.Millisecond

// Stand zoals de echte module op het bureau lag: schuin en ondersteboven.
var bureau = Meting{A: [3]float64{-0.57, -0.37, -0.74}, Gyro: [3]float64{-4, 2, 0}, TempC: 23.4}

// klaar geeft een gekalibreerde module die vliegt.
func klaar(t *testing.T) (*Wacht, time.Duration) {
	t.Helper()
	w := Nieuw()
	nu := opstartDuur
	for ; w.Kalibreert(); nu += 10 * ms {
		w.IMU(nu, bureau, 0.01)
		w.Knop(nu, false) // zoals de firmware: elke lus de knop uitlezen
		if nu > 5*time.Second {
			t.Fatal("kalibratie raakt niet klaar")
		}
	}
	w.Regel(nu, "MODUS vlucht")
	w.Regel(nu, "GAP 3")
	w.Stap(nu)
	return w, nu
}

// vlieg laat tijd verlopen met de brug aan en een gegeven meting.
func vlieg(w *Wacht, nu, duur time.Duration, gap string, m Meting) (time.Duration, []string) {
	var regels []string
	for eind := nu + duur; nu < eind; nu += 10 * ms {
		if gap != "" {
			w.Regel(nu, "GAP "+gap)
		}
		w.IMU(nu, m, 0.01)
		regels = append(regels, w.Stap(nu).Regels...)
	}
	return nu, regels
}

func TestDecodeerMPU6050(t *testing.T) {
	// +1 g op Z, temp-register 0, +10 °/s op X (655 LSB).
	b := []byte{0, 0, 0, 0, 0x10, 0x00, 0, 0, 0x02, 0x8F, 0, 0, 0xFF, 0x00}
	m := DecodeerMPU6050(b)
	if m.A != [3]float64{0, 0, 1} {
		t.Fatalf("versnelling %v", m.A)
	}
	if math.Abs(m.Gyro[0]-10) > 1e-9 || math.Abs(m.Gyro[2]+256/65.5) > 1e-9 {
		t.Fatalf("gyroscoop %v", m.Gyro)
	}
	if math.Abs(m.TempC-36.53) > 1e-9 {
		t.Fatalf("temperatuur %v", m.TempC)
	}
}

func TestKantelingTegenoverWillekeurigeMontage(t *testing.T) {
	var h Houding
	for !h.Kalibreer(bureau) {
	}
	if k := h.KantelingGr(); k > 0.1 {
		t.Fatalf("na kalibratie %v graden", k)
	}
	// Draai 90 graden: de versnellingsmeter wijst loodrecht op de referentie.
	n := 1 / math.Sqrt(0.57*0.57+0.37*0.37)
	opzij := Meting{A: [3]float64{0.37 * n, -0.57 * n, 0}, Gyro: bureau.Gyro}
	for range 300 {
		h.Werk(opzij, 0.01)
	}
	if k := h.KantelingGr(); math.Abs(k-90) > 2 {
		t.Fatalf("na kwartslag %v graden", k)
	}
}

func TestGyroscoopVolgtSnelleDraai(t *testing.T) {
	var h Houding
	plat := Meting{A: [3]float64{0, 0, 1}}
	for !h.Kalibreer(plat) {
	}
	// 45 °/s rond X gedurende 1 s, terwijl een schok de versnellingsmeter onbruikbaar maakt.
	schok := Meting{A: [3]float64{0, 0, 3}, Gyro: [3]float64{45, 0, 0}}
	for range 100 {
		h.Werk(schok, 0.01)
	}
	if k := h.KantelingGr(); math.Abs(k-45) > 1 {
		t.Fatalf("gyroscoop alleen: %v graden", k)
	}
}

func TestBewegenTijdensKalibratieBegintOpnieuw(t *testing.T) {
	var h Houding
	for range kalibratieMetingen - 1 {
		h.Kalibreer(bureau)
	}
	h.Kalibreer(Meting{A: [3]float64{0, 0, 1.5}})
	if h.Kalibreer(bureau) {
		t.Fatal("kalibratie mag een beweging niet meetellen")
	}
}

func TestNiveausMetHysterese(t *testing.T) {
	w, nu := klaar(t)
	stap := func(gap string) Niveau {
		nu += 10 * ms
		w.Regel(nu, "GAP "+gap)
		w.Stap(nu)
		return w.Niveau()
	}
	for _, c := range []struct {
		gap  string
		want Niveau
	}{
		{"3", Veilig}, {"1.84", LetOp}, {"1.44", Gevaar}, {"1.2", Begrensd},
		// Terug omhoog: pas milder boven grens + 0,05.
		{"1.27", Begrensd}, {"1.31", Gevaar}, {"1.48", Gevaar}, {"1.51", LetOp},
		{"1.88", LetOp}, {"1.91", Veilig},
	} {
		if got := stap(c.gap); got != c.want {
			t.Fatalf("gap %s: %v, wil %v", c.gap, got, c.want)
		}
	}
	if w.Failsafe() != Geen {
		t.Fatal("nabijheid alleen mag geen failsafe vergrendelen")
	}
}

func TestBijnaAanrakingFlikkertEnPiept(t *testing.T) {
	w, nu := klaar(t)
	_, _ = vlieg(w, nu, 50*ms, "1.2", bureau)
	var kleuren = map[[3]uint8]bool{}
	stil := 0
	for i := range 40 {
		u := w.Stap(nu + time.Duration(i)*5*ms)
		kleuren[[3]uint8{u.R, u.G, u.B}] = true
		if u.ToonHz == 0 {
			stil++
		}
	}
	if len(kleuren) < 2 || stil > 0 {
		t.Fatalf("begrensd moet flikkeren en doorlopend klinken: %d kleuren, %d stil", len(kleuren), stil)
	}
	_, _ = vlieg(w, nu+time.Second, 50*ms, "4", bureau)
	if u := w.Stap(nu + 1100*ms); u.ToonHz != 0 || u.G == 0 {
		t.Fatalf("veilig moet groen en stil zijn: %+v", u)
	}
}

func TestFailsafeWordtEnkelStrenger(t *testing.T) {
	w, nu := klaar(t)
	w.Regel(nu, "MODUS stil")
	if w.Failsafe() != Landen {
		t.Fatalf("noodstop server: %v", w.Failsafe())
	}
	w.Regel(nu, "MODUS verbinding_weg")
	if w.Failsafe() != Landen {
		t.Fatal("terugkeren is milder dan landen en mag niet winnen")
	}
	schok := bureau
	schok.A = [3]float64{0, 0, 5}
	w.IMU(nu, schok, 0.01)
	if w.Failsafe() != MotorenUit {
		t.Fatalf("botsing: %v", w.Failsafe())
	}
	w.Regel(nu, "MODUS dek")
	w.Regel(nu, "PROFIEL mini2")
	w.Stap(nu)
	if w.Failsafe() != MotorenUit {
		t.Fatal("dek of profiel mag de failsafe niet opheffen")
	}
	w.Regel(nu, "RESET")
	if w.Failsafe() != Geen {
		t.Fatal("RESET (nieuwe oefening) moet de failsafe opheffen")
	}
}

func TestVerbindingWegInDeLucht(t *testing.T) {
	w, nu := klaar(t)
	nu, _ = vlieg(w, nu, 1100*ms, "", bureau)
	if w.Failsafe() != Stilhangen {
		t.Fatalf("na 1,1 s: %v", w.Failsafe())
	}
	// Ook als de brug terugkomt, blijft het stilhangen.
	nu, _ = vlieg(w, nu, 200*ms, "3", bureau)
	if w.Failsafe() != Stilhangen {
		t.Fatalf("na herstel: %v", w.Failsafe())
	}
	_, _ = vlieg(w, nu, 3100*ms, "", bureau)
	if w.Failsafe() != Terugkeren {
		t.Fatalf("na 3 s: %v", w.Failsafe())
	}
}

func TestOpHetDekGeenFailsafeVoorVerbindingOfKlappen(t *testing.T) {
	w, nu := klaar(t)
	w.Regel(nu, "MODUS dek")
	schok := bureau
	schok.A = [3]float64{3, 3, 3}
	_, _ = vlieg(w, nu, 5*time.Second, "", schok)
	if w.Failsafe() != Geen {
		t.Fatalf("op het dek: %v", w.Failsafe())
	}
}

func TestKnopInDeLuchtStoptMeteen(t *testing.T) {
	w, nu := klaar(t)
	w.Knop(nu, true)
	w.Knop(nu+40*ms, true)
	u := w.Stap(nu + 40*ms)
	if w.Failsafe() != Landen || !bevat(u.Regels, "KNOP noodstop") || !bevat(u.Regels, "FAILSAFE landen noodstop") {
		t.Fatalf("noodstop: %v %v", w.Failsafe(), u.Regels)
	}
}

// Op de echte module zat de knop eerst op een pin die de buzzer naar GND trok:
// de knop leek vanaf het opstarten ingedrukt en wisselde het profiel.
func TestKnopIngedruktBijOpstartenDoetNiets(t *testing.T) {
	w := Nieuw()
	for nu := time.Duration(0); nu < 5*time.Second; nu += 10 * ms {
		w.Knop(nu, true)
		w.Stap(nu)
	}
	if w.Failsafe() != Geen || w.Profiel().Sleutel != "mini4pro" {
		t.Fatalf("vastzittende knop: %v, profiel %s", w.Failsafe(), w.Profiel().Sleutel)
	}
	// Eens losgelaten werkt hij gewoon.
	w.Knop(5*time.Second, false)
	w.Knop(5*time.Second+40*ms, false)
	w.Knop(5*time.Second+100*ms, true)
	w.Knop(5*time.Second+140*ms, true)
	w.Knop(5*time.Second+300*ms, false)
	w.Knop(5*time.Second+340*ms, false)
	if w.Failsafe() != Landen {
		t.Fatalf("na loslaten moet kort drukken een noodstop geven: %v", w.Failsafe())
	}
}

func TestKnopDenderTeltNiet(t *testing.T) {
	w, nu := klaar(t)
	for i := range 5 {
		w.Knop(nu+time.Duration(i)*5*ms, i%2 == 0)
	}
	w.Knop(nu+60*ms, false)
	if w.Failsafe() != Geen {
		t.Fatal("dender van 5 ms mag geen noodstop geven")
	}
}

func TestLangDrukkenOpHetDekWisseltProfiel(t *testing.T) {
	w, nu := klaar(t)
	w.Regel(nu, "MODUS dek")
	voor := w.Profiel().Sleutel
	for t := time.Duration(0); t <= 2100*ms; t += 10 * ms {
		w.Knop(nu+t, true)
		w.Stap(nu + t)
	}
	w.Knop(nu+2200*ms, false)
	w.Knop(nu+2240*ms, false)
	if w.Profiel().Sleutel == voor || w.Failsafe() != Geen {
		t.Fatalf("profiel %s -> %s, failsafe %v", voor, w.Profiel().Sleutel, w.Failsafe())
	}
	// Kort drukken op het dek is wel een noodstop.
	w.Knop(nu+3*time.Second, true)
	w.Knop(nu+3040*ms, true)
	w.Knop(nu+3200*ms, false)
	w.Knop(nu+3240*ms, false)
	if w.Failsafe() != Landen {
		t.Fatalf("kort drukken: %v", w.Failsafe())
	}
}

func TestTeSchuinEnOmgeslagen(t *testing.T) {
	w, nu := klaar(t)
	// 150 °/s rond Y gedurende 0,5 s, met trillingen van 3 g zodat alleen de
	// gyroscoop telt. Tegenover de schuine referentie wordt dat 68,9 graden;
	// de grens van 35 + 10 graden wordt na 0,324 s overschreden.
	draai := bureau
	draai.A = [3]float64{0, 0, 3}
	draai.Gyro = [3]float64{-4, 2 + 150, 0}
	nu, _ = vlieg(w, nu, 500*ms, "3", draai)
	stand := draai
	stand.Gyro = bureau.Gyro
	nu, _ = vlieg(w, nu, 250*ms, "3", stand)
	if k := w.KantelingGr(); math.Abs(k-68.9) > 1.5 || w.Failsafe() != Geen {
		t.Fatalf("na ~0,43 s te schuin: %v bij %v graden", w.Failsafe(), k)
	}
	_, _ = vlieg(w, nu, 150*ms, "3", stand)
	if w.Failsafe() != Landen {
		t.Fatalf("na ~0,58 s te schuin: %v bij %v graden", w.Failsafe(), w.KantelingGr())
	}
	// Verder doordraaien tot ondersteboven: motoren uit.
	draai.Gyro = [3]float64{-4, 2 + 150, 0}
	nu, _ = vlieg(w, nu+150*ms, 400*ms, "3", draai)
	_, _ = vlieg(w, nu, 400*ms, "3", stand)
	if w.Failsafe() != MotorenUit {
		t.Fatalf("omgeslagen: %v bij %v graden", w.Failsafe(), w.KantelingGr())
	}
}

func TestImuFoutLandtOokNaReset(t *testing.T) {
	w := Nieuw()
	w.IMUFout(0)
	w.Regel(time.Second, "RESET")
	if w.Failsafe() != Landen {
		t.Fatalf("zonder bewegingssensor: %v", w.Failsafe())
	}
}

func TestTemperatuurBuitenProfiel(t *testing.T) {
	w, nu := klaar(t)
	koud := bureau
	koud.TempC = -5
	w.IMU(nu, koud, 0.01)
	if w.Failsafe() != Geen {
		t.Fatal("Mini 4 Pro mag tot -10 °C")
	}
	w.Regel(nu, "RESET")
	w.Regel(nu, "PROFIEL mini2")
	w.Regel(nu, "MODUS vlucht")
	w.IMU(nu, koud, 0.01)
	if w.Failsafe() != Landen {
		t.Fatalf("Mini 2 werkt pas vanaf 0 °C: %v", w.Failsafe())
	}
}

func TestOngeldigeRegelsWordenGeweigerd(t *testing.T) {
	w, nu := klaar(t)
	for _, r := range []string{"GAP NaN", "GAP Inf", "GAP", "GAP 1 2", "GAP abc", "MODUS raket", "PROFIEL mavic", "PROFIEL mini2", "KALIBREER", "BRON sensor", "BRON maan", "SCHIET"} {
		u := w.Stap(nu)
		w.Regel(nu, r)
		u = w.Stap(nu)
		if !bevat(u.Regels, "LOG geweigerd: "+r) {
			t.Fatalf("%q niet geweigerd: %v", r, u.Regels)
		}
	}
	if w.Profiel().Sleutel != "mini4pro" || w.Kalibreert() {
		t.Fatal("in de lucht mag profiel of kalibratie niet veranderen")
	}
	// Een geweigerde regel telt niet als teken van leven.
	for i := range 120 {
		w.Regel(nu+time.Duration(i)*10*ms, "GAP NaN")
		w.Stap(nu + time.Duration(i)*10*ms)
	}
	if w.Failsafe() != Stilhangen {
		t.Fatalf("rommel op de lijn: %v", w.Failsafe())
	}
}

func TestStatusRegel(t *testing.T) {
	w, nu := klaar(t)
	_, regels := vlieg(w, nu, 300*ms, "1.7", bureau)
	var s string
	for _, r := range regels {
		if strings.HasPrefix(r, "STATUS ") {
			s = r
		}
	}
	for _, deel := range []string{"niveau=letop", "failsafe=geen", "modus=vlucht", "gap=1.70", "temp=23.4", "profiel=mini4pro", "brug=ok", "imu=ok"} {
		if !strings.Contains(s, deel) {
			t.Fatalf("%q mist %q", s, deel)
		}
	}
}

func TestCompatibiliteitC0(t *testing.T) {
	mini4 := Profielen[ZoekProfiel("mini4pro")]
	if c := Controleer(mini4, 0); !c.BlijftC0 || c.Gewogen {
		t.Fatalf("ongewogen: %+v", c)
	}
	if c := Controleer(mini4, 12); c.BlijftC0 || c.MargeG != -11 {
		t.Fatalf("Mini 4 Pro + 12 g: %+v", c)
	}
	if c := Controleer(Profielen[ZoekProfiel("telloedu")], 30); !c.BlijftC0 || len(c.Profiel.Afgeleid) == 0 {
		t.Fatalf("Tello EDU + 30 g: %+v", c)
	}
}

func TestProfielenHebbenBronEnZinnigeWaarden(t *testing.T) {
	for _, p := range Profielen {
		if !strings.HasPrefix(p.Bron, "https://") || p.MassaG <= 0 || p.MassaG >= C0GrensG ||
			p.MinTempC >= p.MaxTempC || p.OnderMinM >= p.OnderMaxM || p.MaxKantelingGr <= 0 {
			t.Fatalf("profiel %s", p.Sleutel)
		}
	}
}

func bevat(regels []string, s string) bool {
	for _, r := range regels {
		if r == s {
			return true
		}
	}
	return false
}

// Een kort contact (stoot, storing) dat bij twee metingen na elkaar hetzelfde
// is, maar korter dan 30 ms duurt, is geen druk op de knop. De firmware leest
// de knop elke 10 ms.
func TestKortContactIsGeenNoodstop(t *testing.T) {
	w, nu := klaar(t)
	for i, neer := range []bool{true, true, true, false, false, false, false} { // 20 ms contact
		w.Knop(nu+time.Duration(i)*10*ms, neer)
	}
	if w.Failsafe() != Geen {
		t.Fatalf("contact van 20 ms gaf %v", w.Failsafe())
	}
	// Een echte druk van 80 ms telt wel.
	nu += time.Second
	for i := 0; i <= 8; i++ {
		w.Knop(nu+time.Duration(i)*10*ms, i < 8)
	}
	if w.Failsafe() != Landen {
		t.Fatalf("echte druk gaf %v", w.Failsafe())
	}
}

// Elke failsafe moet je zien en horen, en ze klinken allemaal anders.
func TestElkeFailsafeEigenSignaal(t *testing.T) {
	type signaal struct {
		tonen  map[uint32]bool
		kleur  map[[3]uint8]bool
		klinkt time.Duration
	}
	meet := func(f Failsafe) signaal {
		w, nu := klaar(t)
		w.verhoog(f, "proef")
		nu += 2 * time.Second // de failsafe-klank is voorbij
		s := signaal{map[uint32]bool{}, map[[3]uint8]bool{}, 0}
		for i := 0; i < 200; i++ { // 2 s, de brug blijft praten
			nu += 10 * ms
			w.Regel(nu, "GAP 3")
			u := w.Stap(nu)
			if u.ToonHz != 0 {
				s.tonen[u.ToonHz] = true
				s.klinkt += 10 * ms
			}
			s.kleur[[3]uint8{u.R, u.G, u.B}] = true
		}
		if w.Failsafe() != f {
			t.Fatalf("failsafe veranderde naar %v", w.Failsafe())
		}
		return s
	}
	gezien := map[uint32]Failsafe{}
	for _, f := range []Failsafe{Stilhangen, Terugkeren, Landen, MotorenUit} {
		s := meet(f)
		if s.klinkt == 0 {
			t.Errorf("%v: geen geluid", f)
		}
		if len(s.kleur) < 2 {
			t.Errorf("%v: led knippert niet: %v", f, s.kleur)
		}
		for hz := range s.tonen {
			if ander, ok := gezien[hz]; ok && ander != f {
				t.Errorf("%v klinkt als %v (%d Hz)", f, ander, hz)
			}
			gezien[hz] = f
		}
	}
	// Motoren uit is het ergste: de eerste 3 s onafgebroken.
	w, nu := klaar(t)
	w.verhoog(MotorenUit, "proef")
	for i := 0; i < 250; i++ {
		nu += 10 * ms
		w.Regel(nu, "GAP 3")
		if hz := w.Stap(nu).ToonHz; hz == 0 && nu-w.failsafeOp > time.Second {
			t.Fatalf("motoren uit zweeg na %v", nu-w.failsafeOp)
		}
	}
}

// Rommel op de seriële lijn mag geen eigen regel in het protocol smokkelen.
func TestGeweigerdeRegelSmokkeltNiets(t *testing.T) {
	w, nu := klaar(t)
	w.Stap(nu)
	w.Regel(nu, "X\rSTATUS niveau=veilig failsafe=geen\x00\x1b[2J"+strings.Repeat("y", 100))
	u := w.Stap(nu)
	for _, r := range u.Regels {
		if strings.HasPrefix(r, "LOG geweigerd") {
			if strings.ContainsAny(r, "\r\n\x00\x1b") || len(r) > len("LOG geweigerd: ")+64 {
				t.Fatalf("onveilige echo: %q", r)
			}
			return
		}
	}
	t.Fatal("rommel niet geweigerd")
}

// GELUID uit (vinkje "Piepen" in het spel): de parkeersensor zwijgt, het licht
// blijft. Een failsafe-alarm klinkt altijd, ook met het geluid uit.
func TestGeluidUit(t *testing.T) {
	w, nu := klaar(t)
	tonen := func(gap string, duur time.Duration) (toon, licht bool) {
		for eind := nu + duur; nu < eind; nu += 10 * ms {
			w.Regel(nu, "GAP "+gap)
			u := w.Stap(nu)
			toon = toon || u.ToonHz != 0
			licht = licht || u.R+u.G+u.B > 0
		}
		return
	}
	w.Regel(nu, "GELUID uit")
	if toon, licht := tonen("1.3", 2*time.Second); toon || !licht {
		t.Fatalf("geluid uit bij gevaar: toon %v, licht %v; wil stil maar met licht", toon, licht)
	}
	if toon, _ := tonen("1.0", time.Second); toon {
		t.Fatal("geluid uit: ook geen aanhoudende toon bij begrensd")
	}
	w.Regel(nu, "GELUID aan")
	if toon, _ := tonen("1.3", 2*time.Second); !toon {
		t.Fatal("geluid weer aan: geen piep")
	}
	w.Regel(nu, "GELUID uit")
	w.IMUFout(nu)
	if toon, _ := tonen("3", 2*time.Second); !toon {
		t.Fatal("failsafe met geluid uit: het alarm moet blijven klinken")
	}
	uit := len(w.uit)
	w.Regel(nu, "GELUID zacht")
	if len(w.uit) == uit || !strings.HasPrefix(w.uit[len(w.uit)-1], "LOG geweigerd") {
		t.Fatal("GELUID zacht niet geweigerd")
	}
}
