// Package golfwacht is de logica van de golfwacht-module: een ESP32 met een
// MPU6050, een RGB-led, een passieve buzzer en een knop. Dit pakket gebruikt
// geen hardware, zodat het met gewone `go test` te controleren is. De TinyGo-
// firmware in ../firmware leest de pinnen en roept enkel deze functies aan.
package golfwacht

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// Niveau is hoe dicht het toestel bij de golven hangt.
type Niveau int

const (
	Dek      Niveau = iota // niet in de lucht
	Veilig                 // geen enkele golf kan tot hier komen
	Golfzone               // de hoogst mogelijke golf zou de drone kunnen bereiken
	LetOp                  // er komt binnen 3 s een golftop die te dicht komt
	Gevaar                 // bijna aanraking, nu of binnen 1 s
	Begrensd               // de hoogtebegrenzer houdt het toestel tegen
)

var niveauNamen = [...]string{"dek", "veilig", "golfzone", "letop", "gevaar", "begrensd"}

func (n Niveau) String() string { return niveauNamen[n] }

// Failsafe volgt de volgorde uit AGENTS.md. De module gaat enkel naar een
// strengere toestand; alleen een nieuwe oefening (RESET) heft ze op.
type Failsafe int

const (
	Geen Failsafe = iota
	Stilhangen
	Terugkeren
	Landen
	MotorenUit
)

var failsafeNamen = [...]string{"geen", "stilhangen", "terugkeren", "landen", "motoren_uit"}

func (f Failsafe) String() string { return failsafeNamen[f] }

// Grenzen voor de vrije hoogte, in spelmeter tussen romp en hoogste watertegel.
// Spelparameters uit src/zee-grenzen.json, dezelfde als in de browser en de
// server (grenzen_test.go bewaakt dat): de begrenzer houdt 1,2 vrij en het
// scherm waarschuwt onder 1,85.
// Golfzone vergelijkt met de vrije hoogte boven de hoogst mogelijke golf: onder
// 1,2 kan zo'n golf de begrenzer raken.
type Grenzen struct {
	Golfzone, LetOp, Gevaar, Begrensd, Hysterese float64
}

var ZeeGrenzen = Grenzen{Golfzone: 1.2, LetOp: 1.85, Gevaar: 1.45, Begrensd: 1.25, Hysterese: 0.05}

// Een voorspelde top telt pas als gevaar als hij binnen deze tijd aankomt.
const GevaarBinnen = 1.0 // seconden

const (
	// Verbinding met de brug: na 1 s stilhangen, na 3 s terugkeren (RULES in src/sim/specs.ts).
	LinkStil  = time.Second
	LinkTerug = 3 * time.Second
	// Een voorspelling ouder dan dit telt niet meer (de brug stuurt elke 100 ms).
	KamMaxOud = 500 * time.Millisecond
	// In de lucht en na zoveel tijd sinds het opstarten nog niet gekalibreerd:
	// geen kantel- of schokbeveiliging, dus landen.
	KalibratieMax = 5 * time.Second

	// Spelparameters voor de module zelf, geen fabrieksgegevens.
	KantelMargeGr  = 10.0                   // boven de max. kanteling van het profiel
	KantelDuur     = 500 * time.Millisecond // zo lang te schuin -> landen
	OmgeslagenGr   = 100.0
	OmgeslagenDuur = 300 * time.Millisecond
	BotsingG       = 4.0 // schok groter dan dit -> motoren uit
	LangDrukken    = 2 * time.Second
	ontdender      = 30 * time.Millisecond
	statusElke     = 200 * time.Millisecond
	opstartDuur    = 1200 * time.Millisecond
)

// Uitvoer is wat de firmware na elke stap op de pinnen en de seriële poort zet.
type Uitvoer struct {
	R, G, B uint8
	ToonHz  uint32 // 0 = stil
	Regels  []string
}

// Wacht is de volledige toestand van de module.
type Wacht struct {
	Grenzen Grenzen
	profiel int
	houding Houding

	modus     string // dek, vlucht of leeg zolang er geen brug is
	stil      bool   // GELUID uit: geen parkeersensor; alarmen blijven klinken
	gap       float64
	gapGeldig bool
	// Voorspelling van de server (KAM-regel): vrije hoogte bij de volgende top,
	// seconden tot die top, en vrije hoogte boven de hoogst mogelijke golf.
	voorspeld, totKam, kam  float64
	kamGeldig               bool
	kamTijd                 time.Duration
	vorigeRuw               [14]byte // bevroren sensor herkennen
	zelfdeRuw               int
	niveau                  Niveau
	niveauSinds             time.Duration
	piepStart, volgendePiep time.Duration // ritme van de parkeersensor
	failsafe                Failsafe
	reden                   string
	failsafeOp              time.Duration
	brugGezien              bool
	laatsteBrug             time.Duration
	bron                    Bron
	echo                    echoToestand

	imuFout                bool
	kanteling, versn, temp float64
	tempGeldig             bool
	teSchuinSinds          time.Duration
	omgeslagenSinds        time.Duration

	knopRuw, knopNeer, knopBezig, knopGezienLos bool
	knopWissel, knopSinds                       time.Duration

	bevestigTot   time.Duration
	laatsteStatus time.Duration
	nu            time.Duration
	uit           []string

	klank      Klank // korte melding over het ritme heen, zie klank.go
	klankStart time.Duration
	brugWasOK  bool
}

// Nieuw maakt een module voor de zee-demo met het Mini 4 Pro-profiel.
func Nieuw() *Wacht {
	w := &Wacht{Grenzen: ZeeGrenzen, profiel: ZoekProfiel("mini4pro"), teSchuinSinds: -1, omgeslagenSinds: -1, laatsteStatus: -statusElke}
	w.melding("READY golfwacht 1.0 profiel=" + w.Profiel().Sleutel)
	w.speel(KlankOpstart)
	return w
}

func (w *Wacht) Profiel() Profiel     { return Profielen[w.profiel] }
func (w *Wacht) Failsafe() Failsafe   { return w.failsafe }
func (w *Wacht) Niveau() Niveau       { return w.niveau }
func (w *Wacht) Kalibreert() bool     { return !w.houding.Klaar }
func (w *Wacht) KantelingGr() float64 { return w.kanteling }

func (w *Wacht) vliegt() bool { return w.modus == "vlucht" }

func (w *Wacht) melding(s string) { w.uit = append(w.uit, s) }

// leesbaar houdt enkel gewone ASCII-tekens over, hoogstens 64. Zo kan rommel
// op de lijn geen stuurteken of regeleinde terugsturen, en dus geen valse
// regel (bv. STATUS ... failsafe=geen) in het protocol smokkelen.
func leesbaar(s string) string {
	b := make([]byte, 0, min(len(s), 64))
	for i := 0; i < len(s) && len(b) < 64; i++ {
		if c := s[i]; c >= ' ' && c <= '~' {
			b = append(b, c)
		}
	}
	return string(b)
}

// verhoog is de enige plek waar de failsafe verandert, en enkel naar strenger.
func (w *Wacht) verhoog(f Failsafe, reden string) {
	if f <= w.failsafe {
		return
	}
	w.failsafe, w.reden, w.failsafeOp = f, reden, w.nu
	w.melding("FAILSAFE " + f.String() + " " + reden)
	w.speel(KlankFailsafe)
}

// IMUFout meldt dat de bewegingssensor niet (meer) antwoordt. Zonder houding
// weten we niet of het toestel recht hangt: bij twijfel landen.
func (w *Wacht) IMUFout(nu time.Duration) {
	w.nu = nu
	if !w.imuFout {
		w.imuFout = true
		w.melding("LOG bewegingssensor antwoordt niet")
	}
	w.verhoog(Landen, "imu")
}

// IMU verwerkt één meting. dt is de tijd sinds de vorige, in seconden.
func (w *Wacht) IMU(nu time.Duration, m Meting, dt float64) {
	w.nu = nu
	w.temp, w.tempGeldig = m.TempC, true
	w.versn = lengte(m.A)
	if !w.houding.Klaar {
		if nu >= opstartDuur && w.houding.Kalibreer(m) {
			w.melding("LOG gekalibreerd")
			w.speel(KlankGekalibreerd)
		}
		return
	}
	w.houding.Werk(m, math.Min(dt, 0.05))
	w.kanteling = w.houding.KantelingGr()
	if !w.vliegt() {
		w.teSchuinSinds, w.omgeslagenSinds = -1, -1
		return
	}
	if w.versn > BotsingG {
		w.verhoog(MotorenUit, "botsing")
	}
	if aanhoudend(w.kanteling > OmgeslagenGr, &w.omgeslagenSinds, nu, OmgeslagenDuur) {
		w.verhoog(MotorenUit, "omgeslagen")
	}
	if aanhoudend(w.kanteling > w.Profiel().MaxKantelingGr+KantelMargeGr, &w.teSchuinSinds, nu, KantelDuur) {
		w.verhoog(Landen, "kanteling")
	}
	if !w.tempOK() {
		w.verhoog(Landen, "temperatuur")
	}
}

// aanhoudend geeft true als voorwaarde al minstens duur waar is.
func aanhoudend(voorwaarde bool, sinds *time.Duration, nu, duur time.Duration) bool {
	if !voorwaarde {
		*sinds = -1
		return false
	}
	if *sinds < 0 {
		*sinds = nu
	}
	return nu-*sinds >= duur
}

func (w *Wacht) tempOK() bool {
	p := w.Profiel()
	return !w.tempGeldig || (w.temp >= p.MinTempC && w.temp <= p.MaxTempC)
}

// Knop krijgt de ruwe stand van de knop (true = ingedrukt). In de lucht werkt
// de noodstop bij het indrukken; op het dek wisselt lang drukken het profiel.
func (w *Wacht) Knop(nu time.Duration, ingedrukt bool) {
	w.nu = nu
	if ingedrukt != w.knopRuw {
		w.knopRuw, w.knopWissel = ingedrukt, nu
		return
	}
	if nu-w.knopWissel < ontdender {
		return
	}
	if !ingedrukt {
		w.knopGezienLos = true
	}
	if ingedrukt == w.knopNeer {
		return
	}
	w.knopNeer = ingedrukt
	if ingedrukt && !w.knopGezienLos {
		// Al ingedrukt bij het opstarten: vastgelopen of verkeerd bedraad.
		// Zo'n knop mag niets doen, tot hij eens losgelaten is.
		w.melding("LOG knop al ingedrukt bij opstarten: genegeerd tot hij los is")
		return
	}
	if ingedrukt {
		w.knopSinds, w.knopBezig = nu, true
		if w.vliegt() {
			w.knopBezig = false
			w.noodstop()
		}
		return
	}
	if w.knopBezig {
		w.knopBezig = false
		w.noodstop()
	}
}

func (w *Wacht) noodstop() {
	w.melding("KNOP noodstop")
	w.verhoog(Landen, "noodstop")
	w.speel(KlankNoodstop) // eigen geluid, ook als de failsafe al vergrendeld was
}

// Regel verwerkt één opdracht van de brug. Elke geldige regel telt als teken
// van leven van de verbinding.
func (w *Wacht) Regel(nu time.Duration, regel string) {
	w.nu = nu
	velden := strings.Fields(regel)
	if len(velden) == 0 {
		return
	}
	ok := true
	klankVoor, naamVoor := w.klankStart, w.klank.Naam
	switch strings.ToUpper(velden[0]) {
	case "GAP":
		v, err := 0.0, error(nil)
		if len(velden) == 2 {
			v, err = strconv.ParseFloat(velden[1], 64)
		}
		// ParseFloat aanvaardt ook NaN en Inf: die weigeren we uitdrukkelijk.
		if len(velden) != 2 || err != nil || math.IsNaN(v) || v < -10 || v > 1000 {
			ok = false
			break
		}
		w.gap, w.gapGeldig = v, true
	case "KAM":
		// KAM <vrije hoogte bij volgende top> <seconden tot die top> <vrije hoogte boven hoogste golf>
		var g [3]float64
		ok = len(velden) == 4
		for i := 0; ok && i < 3; i++ {
			v, err := strconv.ParseFloat(velden[i+1], 64)
			ok = err == nil && !math.IsNaN(v) && v >= -10 && v <= 1000
			g[i] = v
		}
		if !ok || g[1] < 0 || g[1] > 10 {
			ok = false
			break
		}
		w.voorspeld, w.totKam, w.kam, w.kamGeldig, w.kamTijd = g[0], g[1], g[2], true, nu
	case "MODUS":
		if len(velden) != 2 {
			ok = false
			break
		}
		switch velden[1] {
		case "dek":
			w.modus, w.gapGeldig, w.kamGeldig = "dek", false, false
		case "vlucht":
			if w.modus != "vlucht" {
				w.speel(KlankOpstijgen)
			}
			w.modus = "vlucht"
		case "stil":
			w.verhoog(Landen, "noodstop-server")
		case "verbinding_weg":
			w.verhoog(Terugkeren, "server-verbinding")
		default:
			ok = false
		}
	case "RESET":
		// Nieuwe oefening: de enige weg terug naar een mildere toestand.
		w.failsafe, w.reden, w.gapGeldig, w.kamGeldig, w.niveau, w.modus = Geen, "", false, false, Dek, "dek"
		w.teSchuinSinds, w.omgeslagenSinds = -1, -1
		w.melding("LOG nieuwe oefening")
		w.klank = Klank{} // de oude noodstop-klank mag nu zwijgen
		w.speel(KlankNieuweOefening)
		if w.imuFout {
			w.verhoog(Landen, "imu")
		}
	case "PROFIEL":
		i := -1
		if len(velden) == 2 {
			i = ZoekProfiel(velden[1])
		}
		if i < 0 || w.vliegt() {
			ok = false
			break
		}
		w.kiesProfiel(i)
	case "KALIBREER":
		if w.vliegt() || w.imuFout {
			ok = false
			break
		}
		w.houding = Houding{}
		w.melding("LOG kalibreren: hou de module stil")
	case "BRON":
		// sim: de zee-demo levert de hoogte. sensor: de eigen ultrasone sensor.
		// Wisselen in de lucht mag niet: dat verandert waar de veiligheid op steunt.
		b := map[string]Bron{"sim": BronSim, "sensor": BronSensor}
		nieuw, bekend := Bron(0), false
		if len(velden) == 2 {
			nieuw, bekend = b[velden[1]]
		}
		if !bekend || (nieuw != w.bron && w.vliegt()) || (nieuw == BronSensor && !w.echo.gezien) {
			ok = false
			break
		}
		w.bron, w.echo.bronVast = nieuw, true
	case "TOON":
		// TOON <hz> <ms>: speel één toon, om de luidste toonhoogte van de buzzer
		// te zoeken (go run ./brug -toontest). Enkel op het dek: in de lucht
		// mag niets een alarm overstemmen.
		hz, ms := 0, 0
		if len(velden) == 3 {
			hz, _ = strconv.Atoi(velden[1])
			ms, _ = strconv.Atoi(velden[2])
		}
		if hz < 200 || hz > 8000 || ms < 10 || ms > 3000 || w.vliegt() {
			ok = false
			break
		}
		w.speel(Klank{Naam: "toon", Stukken: []Stuk{toon(ms, uint32(hz))}})
	case "GELUID":
		// GELUID uit|aan: de piloot zet het piepen van de parkeersensor uit
		// (vinkje "Piepen" in het spel). Alarmen van een failsafe, kanteling
		// of noodstop blijven altijd hoorbaar.
		if len(velden) != 2 || (velden[1] != "uit" && velden[1] != "aan") {
			ok = false
			break
		}
		w.stil = velden[1] == "uit"
	case "PING":
		w.melding("PONG")
	default:
		ok = false
	}
	if !ok {
		w.melding("LOG geweigerd: " + leesbaar(regel))
		return
	}
	w.brugGezien, w.laatsteBrug = true, nu
	if !w.brugWasOK {
		w.brugWasOK = true
		// Speelde de opdracht zelf al iets (opstijgen, nieuwe oefening), dan wint dat.
		if w.klankStart == klankVoor && w.klank.Naam == naamVoor {
			w.speel(KlankVerbonden)
		}
	}
}

func (w *Wacht) kiesProfiel(i int) {
	w.profiel = i
	p := w.Profiel()
	w.bevestigTot = w.nu + 600*time.Millisecond
	w.speel(KlankProfiel(i + 1))
	w.melding("PROFIEL " + p.Sleutel + " kanteling=" + getal(p.MaxKantelingGr, 0) +
		" temp=" + getal(p.MinTempC, 0) + ".." + getal(p.MaxTempC, 0))
}

// Stap rekent alles door voor dit moment en geeft de uitvoer.
func (w *Wacht) Stap(nu time.Duration) Uitvoer {
	w.nu = nu
	if w.knopNeer && w.knopBezig && nu-w.knopSinds >= LangDrukken {
		w.knopBezig = false
		w.kiesProfiel((w.profiel + 1) % len(Profielen))
	}
	if w.vliegt() && w.brugGezien {
		switch stil := nu - w.laatsteBrug; {
		case stil >= LinkTerug:
			w.verhoog(Terugkeren, "verbinding")
		case stil >= LinkStil:
			w.verhoog(Stilhangen, "verbinding")
		}
	}
	if w.vliegt() && !w.houding.Klaar && nu >= KalibratieMax {
		w.verhoog(Landen, "kalibratie")
	}
	if w.kamGeldig && nu-w.kamTijd > KamMaxOud {
		w.kamGeldig = false
	}
	if w.brugWasOK && nu-w.laatsteBrug >= LinkStil {
		w.brugWasOK = false
		w.speel(KlankBrugWeg) // in de lucht klinkt de failsafe er al overheen
	}
	w.volgNiveau()
	u := w.patroon(nu)
	if nu-w.laatsteStatus >= statusElke {
		w.laatsteStatus = nu
		w.melding(w.status())
	}
	u.Regels, w.uit = w.uit, nil
	return u
}

// volgNiveau wordt meteen strenger, maar pas milder met wat marge, zodat het
// alarm niet heen en weer springt op een golftop.
//
// Met de voorspelling van de server waarschuwt de module vóór de golf er is:
// golfzone zodra de hoogst mogelijke golf de drone kan bereiken, let op zodra
// er binnen 3 s een top komt die te dicht komt, en gevaar als die top er
// binnen 1 s is.
func (w *Wacht) volgNiveau() {
	if !w.actief() {
		w.zetNiveau(Dek)
		return
	}
	if w.sensorBlind() {
		// Geen bruikbare meting: nooit milder, en minstens let op (bij twijfel).
		w.zetNiveau(max(w.niveau, LetOp))
		return
	}
	h, ok, g := w.hoogte()
	if !ok {
		return
	}
	vooruit := w.bron == BronSim && w.kamGeldig
	niveauBij := func(m float64) Niveau {
		switch {
		case h < g.Begrensd+m:
			return Begrensd
		case h < g.Gevaar+m, vooruit && w.voorspeld < g.Gevaar+m && w.totKam <= GevaarBinnen:
			return Gevaar
		case h < g.LetOp+m, vooruit && w.voorspeld < g.LetOp+m:
			return LetOp
		case vooruit && w.kam < g.Golfzone+m:
			return Golfzone
		}
		return Veilig
	}
	if doel := niveauBij(0); doel > w.niveau {
		w.zetNiveau(doel)
	} else if terug := niveauBij(g.Hysterese); terug < w.niveau {
		w.zetNiveau(terug)
	}
}

// zetNiveau onthoudt wanneer het niveau begon: het ritme start dan meteen met
// een piep, in plaats van te wachten op de volgende tel.
func (w *Wacht) zetNiveau(n Niveau) {
	if n != w.niveau {
		w.niveau, w.niveauSinds = n, w.nu
		w.volgendePiep = w.nu // nieuw niveau: meteen piepen
	}
}

func (w *Wacht) status() string {
	var b strings.Builder
	b.WriteString("STATUS niveau=" + w.niveau.String() + " failsafe=" + w.failsafe.String())
	reden := w.reden
	if reden == "" {
		reden = "-"
	}
	modus := w.modus
	if modus == "" {
		modus = "-"
	}
	b.WriteString(" reden=" + reden + " modus=" + modus)
	if w.gapGeldig {
		b.WriteString(" gap=" + getal(w.gap, 2))
	}
	if w.kamGeldig {
		b.WriteString(" voorspeld=" + getal(w.voorspeld, 2) + " totkam=" + getal(w.totKam, 1) + " kam=" + getal(w.kam, 2))
	}
	b.WriteString(" bron=" + w.bron.String() + " sensor=" + w.sensorStatus())
	if w.echo.geldig {
		if math.IsInf(w.echo.afstand, 1) {
			b.WriteString(" afstand=ver")
		} else {
			b.WriteString(" afstand=" + getal(w.echo.afstand, 2))
		}
	}
	b.WriteString(" kanteling=" + getal(w.kanteling, 1) + " g=" + getal(w.versn, 2))
	if w.tempGeldig {
		b.WriteString(" temp=" + getal(w.temp, 1))
	}
	brug := "geen"
	if w.brugGezien && w.nu-w.laatsteBrug < LinkStil {
		brug = "ok"
	}
	imu := "ok"
	if w.imuFout {
		imu = "fout"
	} else if !w.houding.Klaar {
		imu = "kalibreert"
	}
	b.WriteString(" profiel=" + w.Profiel().Sleutel + " brug=" + brug + " imu=" + imu)
	return b.String()
}
