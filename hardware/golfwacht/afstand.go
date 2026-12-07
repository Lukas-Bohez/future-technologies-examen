package golfwacht

import (
	"math"
	"sort"
	"time"
)

// Ultrasone afstandssensor met het HC-SR04-protocol: een triggerpuls van 10 µs,
// daarna is ECHO even lang hoog als het geluid onderweg was. Ultrasoon werkt
// boven water: water weerkaatst geluid goed. Infrarood-ToF en camera's zijn
// daar net onbetrouwbaar.
//
// Cijfers uit de ElecFreaks-datasheet van de HC-SR04
// (https://cdn.sparkfun.com/datasheets/Sensors/Proximity/HCSR04.pdf):
// bereik 2 cm tot 4 m, meethoek 15 graden, meetcyclus minstens 60 ms.
const (
	EchoMinM     = 0.02
	EchoMaxM     = 4.0
	EchoBundelGr = 15.0
	EchoCyclus   = 60 * time.Millisecond
	// Langer dan 4 m heen en terug (~23 ms bij 20 °C): stoppen met wachten.
	EchoTimeout = 30 * time.Millisecond

	echoBlind      = 500 * time.Millisecond // zo lang geen bruikbare meting = blind
	echoDefectNa   = 5                      // zoveel keer na elkaar geen echo = defect
	echoMediaanVan = 5
)

// SensorGrenzen zijn echte meters tussen sensor en water. Spelparameters voor
// de demo boven een bak water, geen fabrieksgegevens.
// De sensor ziet geen golven die nog moeten komen: geen golfzone of voorspelling.
var SensorGrenzen = Grenzen{LetOp: 0.60, Gevaar: 0.35, Begrensd: 0.15, Hysterese: 0.03}

// Bron zegt waar de vrije hoogte vandaan komt.
type Bron int

const (
	BronSim    Bron = iota // GAP-regels van de brug (zee-demo)
	BronSensor             // eigen ultrasone sensor
)

func (b Bron) String() string { return [...]string{"sim", "sensor"}[b] }

type echoToestand struct {
	gezien, defect, bronVast bool
	fouten                   int
	recent                   []float64
	afstand                  float64 // gefilterde verticale afstand; +Inf = buiten bereik
	geldig                   bool
	laatsteGeldig            time.Duration
}

// GeluidssnelheidMps in droge lucht: standaardbenadering 331,3 + 0,606·T m/s.
// De datasheet rekent met vast 340 m/s; tussen 0 en 40 °C scheelt dat tot 4 %.
func GeluidssnelheidMps(tempC float64) float64 { return 331.3 + 0.606*tempC }

// EchoPuls is de pulsduur die de sensor geeft voor een afstand. Voor tests en
// om de firmware na te rekenen.
func EchoPuls(afstandM, tempC float64) time.Duration {
	return time.Duration(2 * afstandM / GeluidssnelheidMps(tempC) * float64(time.Second))
}

// Echo verwerkt één meting. puls is hoe lang ECHO hoog was; 0 betekent dat
// ECHO nooit hoog werd: er hangt geen sensor aan, of hij is stuk.
func (w *Wacht) Echo(nu, puls time.Duration) {
	w.nu = nu
	e := &w.echo
	if puls <= 0 {
		if !e.gezien {
			return // nooit een sensor gezien: niets aan de hand
		}
		if e.fouten++; e.fouten == echoDefectNa {
			e.defect = true
			w.melding("LOG afstandssensor antwoordt niet")
			if w.bron == BronSensor && w.vliegt() {
				w.verhoog(Landen, "afstandssensor")
			}
		}
		return
	}
	if !e.gezien {
		e.gezien = true
		w.melding("LOG afstandssensor gevonden")
		if !e.bronVast && !w.vliegt() {
			w.bron = BronSensor
		}
	}
	if e.defect {
		w.melding("LOG afstandssensor antwoordt weer")
	}
	e.fouten, e.defect = 0, false

	// Schuiner dan de bundel: de sensor kijkt langs het water heen en een echo
	// komt van iets anders. Verwerpen; te lang zo betekent blind.
	if w.kanteling > EchoBundelGr {
		return
	}
	temp := 20.0
	if w.tempGeldig {
		temp = w.temp
	}
	d := puls.Seconds() * GeluidssnelheidMps(temp) / 2
	switch {
	case d > EchoMaxM:
		d = math.Inf(1)
	case d < EchoMinM:
		d = EchoMinM // dichter dan de sensor kan meten: neem het dichtste
	}
	// Bij een schuine sensor is de verticale afstand kleiner dan de gemeten
	// afstand. d·cos(kanteling) is de kleinste, dus de voorzichtigste schatting.
	d *= math.Cos(w.kanteling * math.Pi / 180)

	// Mediaan van de laatste metingen: één spatwater- of golftopecho verandert
	// het alarm niet.
	e.recent = append(e.recent, d)
	if len(e.recent) > echoMediaanVan {
		e.recent = e.recent[1:]
	}
	s := append([]float64(nil), e.recent...)
	sort.Float64s(s)
	e.afstand, e.geldig, e.laatsteGeldig = s[len(s)/2], true, nu
}

// actief is waar nabijheid telt: in de vlucht van de zee-demo, of altijd als
// de eigen sensor de bron is (de module in de hand boven een bak water).
func (w *Wacht) actief() bool { return w.vliegt() || w.bron == BronSensor }

// hoogte geeft de vrije hoogte uit de gekozen bron, met de grenzen die erbij horen.
func (w *Wacht) hoogte() (float64, bool, Grenzen) {
	if w.bron == BronSensor {
		return w.echo.afstand, w.echo.geldig, SensorGrenzen
	}
	return w.gap, w.gapGeldig, w.Grenzen
}

// sensorBlind is waar als de eigen sensor de bron is maar al even niets bruikbaars meet.
func (w *Wacht) sensorBlind() bool {
	e := &w.echo
	return w.bron == BronSensor && (e.defect || !e.geldig || w.nu-e.laatsteGeldig > echoBlind)
}

func (w *Wacht) sensorStatus() string {
	switch e := &w.echo; {
	case !e.gezien:
		return "geen"
	case e.defect:
		return "defect"
	case w.sensorBlind():
		return "blind"
	}
	return "ok"
}
