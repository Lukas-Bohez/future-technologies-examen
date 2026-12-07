package golfwacht

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

// Storingen die echt kunnen gebeuren, en wat de module dan moet doen.

// ruwBureau is een echte meting zoals de MPU6050 ze in 14 bytes geeft, met
// een beetje ruis zoals een echte sensor altijd heeft.
func ruwBureau(i int) []byte {
	ruw := make([]byte, 14)
	for k, v := range []int16{-2335 + int16(i%7), -1516 - int16(i%5), -3031 + int16(i%3), -4464, -262 + int16(i%4), 131, int16(i % 2)} {
		binary.BigEndian.PutUint16(ruw[2*k:], uint16(v))
	}
	return ruw
}

// Een MPU6050 die even zonder stroom viel, antwoordt soms nog op I²C maar
// meet niet meer: elke lezing is dezelfde (vaak allemaal nul). Een echte
// sensor ruist altijd. Bevroren = kapot = landen.
func TestBevrorenSensorIsEenFout(t *testing.T) {
	for _, c := range []struct {
		naam string
		ruw  func(i int) []byte
	}{
		{"allemaal nul", func(int) []byte { return make([]byte, 14) }},
		{"vastgelopen op een oude waarde", func(int) []byte { return ruwBureau(3) }},
	} {
		w, nu := klaar(t)
		for i := 0; i < 100; i++ { // 1 s
			nu += 10 * ms
			w.Regel(nu, "GAP 3")
			w.IMURuw(nu, ruwBureau(i), 0.01)
			w.Stap(nu)
		}
		if w.Failsafe() != Geen {
			t.Fatalf("%s: een gewone, ruisende sensor gaf %v", c.naam, w.Failsafe())
		}
		for i := 0; i < 100; i++ {
			nu += 10 * ms
			w.Regel(nu, "GAP 3")
			w.IMURuw(nu, c.ruw(i), 0.01)
			w.Stap(nu)
		}
		if w.Failsafe() != Landen || w.reden != "imu" {
			t.Fatalf("%s: failsafe %v (%s), wil landen (imu)", c.naam, w.Failsafe(), w.reden)
		}
	}
}

// De module herstart in de lucht (losse kabel, spanningsdip) en wordt bewogen:
// kalibreren lukt dan niet, en zonder kalibratie is er geen kantel- of
// schokbeveiliging. Bij twijfel landen.
func TestGeenKalibratieInDeLucht(t *testing.T) {
	w := Nieuw()
	nu := time.Duration(0)
	w.Regel(nu, "MODUS vlucht")
	for i := 0; i < 800; i++ { // 8 s, de module schudt
		nu += 10 * ms
		m := bureau
		m.A[0] += float64(i%10) * 0.05
		m.Gyro[2] = float64(i%20) * 5
		w.IMU(nu, m, 0.01)
		w.Regel(nu, "GAP 3")
		w.Stap(nu)
	}
	if !w.Kalibreert() {
		t.Fatal("de proef klopt niet: de module raakte toch gekalibreerd")
	}
	if w.Failsafe() != Landen || w.reden != "kalibratie" {
		t.Fatalf("failsafe %v (%s), wil landen (kalibratie)", w.Failsafe(), w.reden)
	}
}

// Op het dek mag kalibreren zo lang duren als nodig.
func TestKalibrerenOpHetDekMagDuren(t *testing.T) {
	w := Nieuw()
	nu := time.Duration(0)
	for i := 0; i < 1000; i++ {
		nu += 10 * ms
		m := bureau
		m.Gyro[2] = float64(i%20) * 5
		w.IMU(nu, m, 0.01)
		w.Regel(nu, "MODUS dek")
		w.Stap(nu)
	}
	if w.Failsafe() != Geen {
		t.Fatalf("op het dek: %v", w.Failsafe())
	}
}

// Stopt de server met voorspellen (oude versie, of de brug laat KAM weg), dan
// mag een oude voorspelling niet blijven gelden.
func TestOudeVoorspellingVervalt(t *testing.T) {
	w, nu := klaar(t)
	zet(w, nu, "3", "1.4 0.5 0.5")
	if w.Niveau() != Gevaar {
		t.Fatalf("met verse voorspelling: %v", w.Niveau())
	}
	var status string
	for i := 0; i < 100; i++ { // 1 s enkel GAP
		nu += 10 * ms
		zet(w, nu, "3", "")
		for _, r := range w.Stap(nu).Regels {
			if strings.HasPrefix(r, "STATUS") {
				status = r
			}
		}
	}
	if w.Niveau() != Veilig {
		t.Fatalf("1 s zonder KAM: %v, wil veilig op 3 m", w.Niveau())
	}
	if strings.Contains(status, "voorspeld=") {
		t.Fatalf("STATUS toont nog een oude voorspelling: %s", status)
	}
}

// Een I²C-storing van één lezing is geen kapotte sensor; vijf na elkaar wel
// (zie firmware). Komt de sensor terug, dan blijft de failsafe staan.
func TestSensorTerugNaFoutBlijftLanden(t *testing.T) {
	w, nu := klaar(t)
	w.IMUFout(nu)
	for i := 0; i < 50; i++ {
		nu += 10 * ms
		w.Regel(nu, "GAP 3")
		w.IMURuw(nu, ruwBureau(i), 0.01)
		w.Stap(nu)
	}
	if w.Failsafe() != Landen {
		t.Fatalf("sensor terug: %v, de failsafe moet blijven", w.Failsafe())
	}
}

// Een haperende lus (de ESP32 blijft 2 s hangen) mag de verbindingsfailsafe
// niet overslaan: na de sprong telt de echte tijd.
func TestTijdsprongGeeftVerbindingsFailsafe(t *testing.T) {
	w, nu := klaar(t)
	nu += 3500 * ms
	w.Stap(nu)
	if w.Failsafe() != Terugkeren {
		t.Fatalf("3,5 s niets gehoord: %v", w.Failsafe())
	}
	// Daarna weer GAP: de failsafe blijft.
	w.Regel(nu, "GAP 3")
	w.Stap(nu + 10*ms)
	if w.Failsafe() != Terugkeren {
		t.Fatalf("brug terug: %v", w.Failsafe())
	}
}

// Twee failsafes tegelijk: de strengste wint, ook als de mildere later komt.
func TestStrengsteFailsafeWint(t *testing.T) {
	w, nu := klaar(t)
	w.IMU(nu, Meting{A: [3]float64{5, 0, 0}, TempC: 20}, 0.01) // schok: motoren uit
	nu += 1500 * ms
	w.Stap(nu) // brug 1,5 s stil: stilhangen zou milder zijn
	if w.Failsafe() != MotorenUit || w.reden != "botsing" {
		t.Fatalf("%v (%s)", w.Failsafe(), w.reden)
	}
}
