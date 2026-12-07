package golfwacht

import (
	"strings"
	"testing"
	"time"
)

// FuzzWacht stuurt willekeurige, ook kapotte invoer naar de module: rommel
// op de seriële lijn, onzin uit de bewegingssensor, I²C-fouten, knopgedender,
// tijdsprongen. Na elke stap moeten de veiligheidsregels nog gelden.
//
//	go test -run=^$ -fuzz=FuzzWacht -fuzztime=60s ./golfwacht
func FuzzWacht(f *testing.F) {
	f.Add([]byte{1, 0, 1, 1, 0, 50, 3, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 0, 200})
	f.Add([]byte{1, 2, 7, 0, 255, 0, 255, 1, 4, 5, 1, 5, 0})
	f.Add([]byte("\x02GAP NaN\x00\x02KAM 1 2 3\x00\x01\x0a\x00\x63"))
	f.Fuzz(func(t *testing.T, data []byte) {
		w := Nieuw()
		nu := time.Duration(0)
		// Eerst kalibreren met een gewone meting, anders gebeurt er weinig.
		for ; w.Kalibreert() && nu < 5*time.Second; nu += 10 * time.Millisecond {
			w.IMU(nu, bureau, 0.01)
			w.Knop(nu, false)
		}
		lees := func() byte {
			if len(data) == 0 {
				return 0
			}
			b := data[0]
			data = data[1:]
			return b
		}
		woorden := []string{"GAP", "KAM", "MODUS", "RESET", "PROFIEL", "BRON", "KALIBREER", "PING", "TOON", "GELUID", "gap", "Modus"}
		args := []string{"vlucht", "dek", "stil", "verbinding_weg", "sim", "sensor", "mini2", "telloedu", "1.2", "3", "-1", "NaN", "Inf", "1e309", "0", "2700", "500", "uit", "aan", "", "x"}
		for len(data) > 0 {
			voor := w.failsafe
			reset := false
			switch lees() % 8 {
			case 0: // tijd verstrijkt, soms lang (een haperende lus)
				nu += time.Duration(lees()) * 10 * time.Millisecond
			case 1: // een regel volgens de grammatica, met willekeurige argumenten
				r := woorden[int(lees())%len(woorden)]
				for n := int(lees()) % 5; n > 0; n-- {
					r += " " + args[int(lees())%len(args)]
				}
				reset = strings.EqualFold(strings.Fields(r)[0], "RESET")
				w.Regel(nu, r)
			case 2: // rommel op de lijn
				n := int(lees()) % 24
				b := make([]byte, 0, n)
				for ; n > 0; n-- {
					b = append(b, lees())
				}
				r := string(b)
				reset = len(strings.Fields(r)) > 0 && strings.EqualFold(strings.Fields(r)[0], "RESET")
				brug := w.laatsteBrug
				uit := len(w.uit)
				w.Regel(nu, r)
				for _, m := range w.uit[uit:] {
					if strings.HasPrefix(m, "LOG geweigerd") && w.laatsteBrug != brug {
						t.Fatalf("geweigerde regel %q telde als teken van leven", r)
					}
				}
			case 3: // ruwe bytes uit de MPU6050, ook onzin
				var ruw [14]byte
				for i := range ruw {
					ruw[i] = lees()
				}
				if lees()%4 == 0 { // soms dezelfde bytes als vorige keer: bevroren sensor
					ruw = w.vorigeRuw
				}
				w.IMURuw(nu, ruw[:], 0.01)
			case 4:
				w.IMUFout(nu)
			case 5:
				w.Knop(nu, lees()%2 == 0)
			case 6:
				w.Echo(nu, time.Duration(lees())*200*time.Microsecond)
			case 7:
				nu += 10 * time.Millisecond
			}
			u := w.Stap(nu)

			// 1. Een failsafe wordt nooit milder, behalve door RESET.
			if w.failsafe < voor && !reset {
				t.Fatalf("failsafe %v -> %v zonder RESET", voor, w.failsafe)
			}
			// 2. Een kapotte bewegingssensor blijft "landen", ook na RESET.
			if w.imuFout && w.failsafe < Landen {
				t.Fatalf("IMU-fout maar failsafe %v", w.failsafe)
			}
			// 3. Zwijgt de brug in de lucht 3 s, dan keert de drone terug.
			if w.vliegt() && w.brugGezien && nu-w.laatsteBrug >= LinkTerug && w.failsafe < Terugkeren {
				t.Fatalf("brug %v stil, failsafe %v", nu-w.laatsteBrug, w.failsafe)
			}
			// 4. Te laag boven het water is altijd het strengste niveau.
			if w.actief() && w.bron == BronSim && w.gapGeldig && w.gap < w.Grenzen.Begrensd && w.niveau != Begrensd {
				t.Fatalf("gap %v maar niveau %v", w.gap, w.niveau)
			}
			// 5. Een voorspelling van meer dan 0,5 s oud telt niet.
			if w.kamGeldig && nu-w.kamTijd > KamMaxOud {
				t.Fatalf("oude voorspelling (%v) telt nog", nu-w.kamTijd)
			}
			// 6. Een bevroren sensor is altijd een IMU-fout.
			if w.zelfdeRuw >= BevrorenNa && !w.imuFout {
				t.Fatal("bevroren sensor niet gezien")
			}
			// 7. De buzzer krijgt enkel tonen die hij kan spelen.
			if u.ToonHz != 0 && (u.ToonHz < 200 || u.ToonHz > 8000) {
				t.Fatalf("toon %d Hz", u.ToonHz)
			}
			// 8. Elke regel naar de brug is één korte regel.
			for _, r := range u.Regels {
				if strings.ContainsAny(r, "\r\n") || len(r) > 300 {
					t.Fatalf("regel naar de brug: %q", r)
				}
			}
		}
	})
}
