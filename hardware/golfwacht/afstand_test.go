package golfwacht

import (
	"math"
	"strings"
	"testing"
	"time"
)

// meet stuurt elke 60 ms een echo voor deze afstand, zoals de firmware.
func meet(w *Wacht, nu, duur time.Duration, afstandM float64) time.Duration {
	for eind := nu + duur; nu < eind; nu += EchoCyclus {
		puls := time.Duration(0)
		if afstandM > 0 {
			puls = EchoPuls(afstandM, w.temp)
		}
		w.Echo(nu, puls)
		w.Stap(nu)
	}
	return nu
}

// opDek geeft een gekalibreerde module zonder brug, zoals in de hand.
func opDek(t *testing.T) (*Wacht, time.Duration) {
	t.Helper()
	w, nu := klaar(t)
	w.Regel(nu, "MODUS dek")
	return w, nu
}

func TestGeenSensorVeranderNiets(t *testing.T) {
	w, nu := opDek(t)
	nu = meet(w, nu, 2*time.Second, 0)
	u := w.Stap(nu)
	if w.bron != BronSim || w.Niveau() != Dek || w.Failsafe() != Geen {
		t.Fatalf("zonder sensor: bron %v, niveau %v, %v", w.bron, w.Niveau(), w.Failsafe())
	}
	if s := w.status(); !strings.Contains(s, "sensor=geen") || strings.Contains(s, "afstand=") {
		t.Fatal(s)
	}
	_ = u
}

func TestSensorWordtVanzelfDeBron(t *testing.T) {
	w, nu := opDek(t)
	for _, c := range []struct {
		m    float64
		want Niveau
	}{
		{1.5, Veilig}, {0.5, LetOp}, {0.3, Gevaar}, {0.1, Begrensd}, {0.01, Begrensd},
		// Omhoog: milder pas 3 cm boven de grens.
		{0.17, Begrensd}, {0.19, Gevaar}, {0.62, LetOp}, {0.64, Veilig},
		{5, Veilig}, // buiten bereik = ver weg
	} {
		nu = meet(w, nu, 400*time.Millisecond, c.m)
		if w.Niveau() != c.want {
			t.Fatalf("%.2f m: %v, wil %v", c.m, w.Niveau(), c.want)
		}
	}
	if w.bron != BronSensor || w.Failsafe() != Geen {
		t.Fatalf("bron %v, %v", w.bron, w.Failsafe())
	}
}

func TestTemperatuurCorrectie(t *testing.T) {
	if c := GeluidssnelheidMps(20); math.Abs(c-343.42) > 0.01 {
		t.Fatalf("20 °C: %v m/s", c)
	}
	w, nu := opDek(t)
	// Dezelfde puls betekent bij 35 °C een grotere afstand dan bij 0 °C.
	puls := EchoPuls(1, 20)
	w.temp = 0
	w.Echo(nu, puls)
	koud := w.echo.afstand
	w.echo.recent = nil
	w.temp = 35
	w.Echo(nu, puls)
	if !(w.echo.afstand > koud) || math.Abs(w.echo.afstand-koud-35*0.606*puls.Seconds()/2) > 1e-9 {
		t.Fatalf("0 °C %v m, 35 °C %v m", koud, w.echo.afstand)
	}
}

func TestEenSpatTeltNiet(t *testing.T) {
	w, nu := opDek(t)
	nu = meet(w, nu, 400*time.Millisecond, 1.5)
	nu = meet(w, nu, EchoCyclus, 0.05) // één echo van een opspattende druppel
	nu = meet(w, nu, 2*EchoCyclus, 1.5)
	if w.Niveau() != Veilig {
		t.Fatalf("één uitschieter: %v", w.Niveau())
	}
	// Twee op vijf ook niet, drie op vijf wel: dan is het water echt zo dichtbij.
	meet(w, nu, 3*EchoCyclus, 0.05)
	if w.Niveau() != Begrensd {
		t.Fatalf("drie metingen dichtbij: %v", w.Niveau())
	}
}

func TestKantelingCorrigeertEnVerwerpt(t *testing.T) {
	w, nu := opDek(t)
	w.kanteling = 10
	w.Echo(nu, EchoPuls(1, w.temp))
	// EchoPuls rondt af op hele nanoseconden: 1 µm tolerantie.
	if want := math.Cos(10 * math.Pi / 180); math.Abs(w.echo.afstand-want) > 1e-6 {
		t.Fatalf("10 graden: %v, wil %v", w.echo.afstand, want)
	}
	// Schuiner dan de bundel van 15 graden: metingen tellen niet, na 0,5 s blind.
	nu = meet(w, nu, 400*time.Millisecond, 1.5)
	w.kanteling = 20
	nu = meet(w, nu, 400*time.Millisecond, 1.5)
	if w.Niveau() != Veilig {
		t.Fatalf("nog niet blind: %v", w.Niveau())
	}
	meet(w, nu, 300*time.Millisecond, 1.5)
	if w.Niveau() != LetOp || !strings.Contains(w.status(), "sensor=blind") {
		t.Fatalf("blind moet minstens let op geven: %v, %s", w.Niveau(), w.status())
	}
}

func TestBlindWordtNooitMilder(t *testing.T) {
	w, nu := opDek(t)
	nu = meet(w, nu, 400*time.Millisecond, 0.1)
	nu = meet(w, nu, 400*time.Millisecond, 0) // echo valt weg vlak boven het water
	if w.Niveau() != Begrensd {
		t.Fatalf("na wegvallen dichtbij: %v", w.Niveau())
	}
	meet(w, nu, 400*time.Millisecond, 0)
	if !strings.Contains(w.status(), "sensor=defect") || w.Niveau() != Begrensd {
		t.Fatalf("defect: %s", w.status())
	}
}

func TestSensorDefectInDeLuchtLandt(t *testing.T) {
	w, nu := opDek(t)
	nu = meet(w, nu, 400*time.Millisecond, 1.5)
	w.Regel(nu, "MODUS vlucht")
	meet(w, nu, 400*time.Millisecond, 0)
	if w.Failsafe() != Landen {
		t.Fatalf("sensor stuk in de lucht: %v", w.Failsafe())
	}
}

func TestBronKiezen(t *testing.T) {
	w, nu := opDek(t)
	w.Regel(nu, "BRON sim")
	nu = meet(w, nu, 400*time.Millisecond, 0.1)
	if w.bron != BronSim || w.Niveau() != Dek {
		t.Fatalf("vastgezet op sim: bron %v, niveau %v", w.bron, w.Niveau())
	}
	w.Regel(nu, "MODUS vlucht")
	w.Regel(nu, "GAP 3")
	w.Stap(nu)
	w.Regel(nu, "BRON sensor")
	if u := w.Stap(nu); w.bron != BronSim || !bevat(u.Regels, "LOG geweigerd: BRON sensor") {
		t.Fatalf("wisselen in de lucht: %v %v", w.bron, u.Regels)
	}
	// Dezelfde bron opnieuw sturen (de brug doet dat elke seconde) is geen fout.
	w.Regel(nu, "BRON sim")
	if u := w.Stap(nu); bevat(u.Regels, "LOG geweigerd: BRON sim") {
		t.Fatal("dezelfde bron opnieuw kiezen mag")
	}
}
