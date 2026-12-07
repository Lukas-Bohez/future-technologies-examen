// Brug tussen de Boswacht-server (/api/sea) en de golfwacht-module op USB.
//
//	go run ./brug                       # server op 127.0.0.1:4175, poort automatisch
//	go run ./brug -poort COM3 -server http://192.168.1.10:4175
//	go run ./brug -proef                # zonder server: drone en golven op en neer
//	go run ./brug -profielen -massa 14  # compatibiliteit met DJI-toestellen
//
// De brug stuurt elke 100 ms de vrije hoogte naar de module. Meldt de module
// een failsafe van landen of strenger, dan zet de brug de gedeelde zee stil.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"boswacht/hardware/golfwacht"

	"go.bug.st/serial"
)

// zee is wat de module moet weten over de drone die ze bewaakt. Kam,
// Voorspeld en TotKam zijn de golfvoorspelling; zie docs/golfberekening.md.
type zee struct {
	Mode                   string
	T, Gap                 float64
	Kam, Voorspeld, TotKam float64
	Revision               uint64
}

// piloot en zeeAntwoord zijn het deel van /api/sea dat de brug gebruikt (zie
// sea_room.go). Zonder X-Getij-Client-kop staan alle piloten in Peers.
type piloot struct {
	Mode                        string
	Slot                        int
	Gap, Kam, Voorspeld, TotKam float64
}

type zeeAntwoord struct {
	Mode     string
	T        float64
	Revision uint64
	Peers    []piloot
}

// volg kiest de piloot die de module bewaakt: het gevraagde dek (slot), of
// anders de piloot die vliegt met het laagste dek. De modi van de server
// worden die van de module: terugkeren of telemetrie weg geeft een failsafe.
func volg(a zeeAntwoord, slot int) zee {
	z := zee{Mode: "dek", T: a.T, Revision: a.Revision}
	if a.Mode == "stil" {
		z.Mode = "stil"
		return z
	}
	// beter: wie vliegt gaat voor, daarna het laagste dek.
	beter := func(q, p *piloot) bool {
		if p == nil {
			return true
		}
		if (q.Mode == "vlucht") != (p.Mode == "vlucht") {
			return q.Mode == "vlucht"
		}
		return q.Slot < p.Slot
	}
	var p *piloot
	for i := range a.Peers {
		q := &a.Peers[i]
		if (slot >= 0 && q.Slot == slot) || (slot < 0 && beter(q, p)) {
			p = q
		}
	}
	if p == nil {
		return z
	}
	switch p.Mode {
	case "vlucht":
		z.Mode, z.Gap, z.Kam, z.Voorspeld, z.TotKam = "vlucht", p.Gap, p.Kam, p.Voorspeld, p.TotKam
	case "terugkeer", "onbekend":
		z.Mode = "verbinding weg"
	case "stil":
		z.Mode = "stil"
	}
	return z
}

const klant = "golfwacht-module"

func main() {
	poort := flag.String("poort", "", "seriële poort, bv. COM3 of /dev/ttyUSB0 (leeg = de enige die er is)")
	server := flag.String("server", "http://127.0.0.1:4175", "adres van go run . in de projectmap")
	proef := flag.Bool("proef", false, "zonder server: vaste vlucht van 30 s boven twee sinusgolven, langs elk niveau")
	profielen := flag.Bool("profielen", false, "toon de compatibiliteit met DJI-toestellen en stop")
	massa := flag.Float64("massa", 0, "gewogen massa van module, batterij en bevestiging in gram")
	slot := flag.Int("slot", -1, "dek van de piloot die de module bewaakt (-1 = wie er vliegt)")
	bron := flag.String("bron", "", "sim of sensor; leeg = de module kiest zelf (sensor als er een hangt)")
	toontest := flag.Bool("toontest", false, "speel tonen van 1,5 tot 5 kHz: welke klinkt het luidst?")
	flag.Parse()
	if *bron != "" && *bron != "sim" && *bron != "sensor" {
		log.Fatalf("-bron moet sim of sensor zijn, niet %q", *bron)
	}

	if *profielen {
		toonProfielen(os.Stdout, *massa)
		return
	}

	naam, err := kiesPoort(*poort)
	if err != nil {
		log.Fatal(err)
	}
	// DTR en RTS laag: anders houdt de auto-reset van het DevKit de ESP32 in reset.
	p, err := serial.Open(naam, &serial.Mode{BaudRate: 115200, InitialStatusBits: &serial.ModemOutputBits{}})
	if err != nil {
		log.Fatalf("poort %s: %v", naam, err)
	}
	defer p.Close()
	log.Printf("golfwacht op %s", naam)
	if *toontest {
		toonTest(p)
		return
	}

	m := nieuweModule(time.Now())
	go m.lees(p, time.Now)
	schrijf := func(r string) { m.schrijf(p, r) }
	web := &http.Client{Timeout: 400 * time.Millisecond}
	start := time.Now()
	var vorige *zee
	var gekend *zee         // laatst geziene server, ook na een onderbreking
	var negeerTot time.Time // na RESET kunnen er nog oude STATUS-regels onderweg zijn
	tik := 0
	for range time.Tick(100 * time.Millisecond) {
		// Elke seconde: zo blijft de keuze staan als de module herstart.
		if tik++; *bron != "" && tik%10 == 1 {
			schrijf("BRON " + *bron)
		}
		var z zee
		if *proef {
			z = proefZee(time.Since(start).Seconds())
		} else if err := haal(web, *server, *slot, &z); err != nil {
			// Niets sturen: de module merkt zelf dat de verbinding weg is.
			if vorige != nil {
				log.Printf("server: %v", err)
			}
			vorige = nil
			continue
		}
		f, waarom, sindsStatus, weg := m.toestand(time.Now())
		if weg && (*proef || z.Mode != "vlucht") {
			// Niets meer te bewaken, of de zee staat al stil: stoppen.
			log.Fatal("module losgekoppeld: de brug stopt. Steek de module in en start de brug opnieuw.")
		}
		if vorige != nil && z.Revision != vorige.Revision {
			schrijf("RESET")
			negeerTot = time.Now().Add(500 * time.Millisecond)
		} else if !*proef && herstart(gekend, &z) && echo(waarom) {
			// Een stop van de vorige server geldt niet voor de nieuwe. Echte
			// failsafes van de module zelf blijven wel staan.
			log.Printf("server herstart: oude noodstop van de server gewist")
			schrijf("RESET")
			negeerTot = time.Now().Add(500 * time.Millisecond)
		}
		if !*proef {
			gekend = &z
		}
		switch z.Mode {
		case "vlucht":
			schrijf("MODUS vlucht")
			schrijf("GAP " + strconv.FormatFloat(z.Gap, 'f', 3, 64))
			if r, ok := kamRegel(z); ok {
				schrijf(r)
			}
		case "dek":
			schrijf("MODUS dek")
		case "stil":
			schrijf("MODUS stil")
		case "verbinding weg":
			schrijf("MODUS verbinding_weg")
		default:
			schrijf("PING")
		}
		if uitleg, kwijt := moduleKwijt(weg, sindsStatus, z.Mode); !*proef && kwijt {
			// De piloot vliegt, maar niemand bewaakt de golven meer.
			if err := stop(web, *server, z.Revision, uitleg); err != nil {
				log.Printf("noodstop naar server: %v", err)
			} else {
				log.Printf("noodstop gedeeld: %s", uitleg)
			}
		} else if !*proef && time.Now().After(negeerTot) && moetStoppen(f, waarom, z.Mode) {
			uitleg := waaromTekst(f, waarom)
			if err := stop(web, *server, z.Revision, uitleg); err != nil {
				log.Printf("noodstop naar server: %v", err)
			} else {
				log.Printf("noodstop gedeeld: %s", uitleg)
			}
		}
		vorige = &z
	}
}

// toonTest speelt een reeks tonen zodat je hoort bij welke toonhoogte de
// buzzer resoneert. Daar is hij een stuk luider dan ernaast.
func toonTest(p io.ReadWriter) {
	go io.Copy(io.Discard, p) // de module blijft STATUS sturen
	time.Sleep(time.Second)
	fmt.Println("Luister: welk nummer klinkt het luidst? (de module moet op het dek staan)")
	for ronde := 1; ronde <= 2; ronde++ {
		for i, hz := 1, 1500; hz <= 5000; i, hz = i+1, hz+250 {
			fmt.Printf("  %2d: %d Hz\n", i, hz)
			if _, err := fmt.Fprintf(p, "MODUS dek\nTOON %d 500\n", hz); err != nil {
				log.Fatalf("schrijven naar module: %v", err)
			}
			time.Sleep(900 * time.Millisecond)
		}
		if ronde == 1 {
			fmt.Println("Nog een keer:")
			time.Sleep(time.Second)
		}
	}
}

// kamRegel maakt de KAM-regel voor de module: voorspelde vrije hoogte, seconden
// tot dat moment en vrije hoogte boven de hoogst mogelijke golf. Een oude
// server zonder voorspelling stuurt nullen; dan sturen we niets.
func kamRegel(z zee) (string, bool) {
	if z.Voorspeld == 0 && z.TotKam == 0 && z.Kam == 0 {
		return "", false
	}
	f := func(x float64) string { return strconv.FormatFloat(x, 'f', 3, 64) }
	return "KAM " + f(z.Voorspeld) + " " + f(z.TotKam) + " " + f(z.Kam), true
}

// Proefscenario zonder server, met twee sinussen zoals de zee in sea_room.go:
// een korte golf (0,4 m, 3 s) op een lange deining (0,6 m, 10 s). Samen nooit
// hoger dan 1 m boven gemiddeld water, maar de meeste toppen blijven lager.
const (
	proefTop     = 0.4 + 0.6 // hoogst mogelijke top: beide sinussen tegelijk op hun top
	proefMin     = 1.2       // de begrenzer houdt minstens zoveel vrij, zoals de server
	proefVooruit = 3.0       // s, zoals seaVooruit in sea_room.go
	proefCyclus  = 30.0      // s
)

func proefWater(t float64) float64 {
	return 0.4*math.Sin(2*math.Pi*t/3) + 0.6*math.Sin(2*math.Pi*t/10)
}

// proefHoogte is het vliegplan, elke 30 s opnieuw: hoog (veilig), 10 s hangen
// op 2,1 m terwijl een volle deining onder de drone door gaat (golfzone, let
// op, gevaar), dan te laag zakken (de begrenzer grijpt in) en weer stijgen.
func proefHoogte(t float64) float64 {
	c := math.Mod(t, proefCyclus)
	lijn := func(van, naar, t0, t1 float64) float64 { return van + (naar-van)*(c-t0)/(t1-t0) }
	switch {
	case c < 4:
		return 4.8
	case c < 6:
		return lijn(4.8, 2.1, 4, 6)
	case c < 16:
		return 2.1
	case c < 20:
		return lijn(2.1, 1.4, 16, 20)
	case c < 24:
		return 1.4
	}
	return lijn(1.4, 4.8, 24, 30)
}

func proefZee(t float64) zee {
	y := math.Max(proefHoogte(t), proefWater(t)+proefMin)
	z := zee{Mode: "vlucht", T: t, Gap: y - proefWater(t), Kam: y - proefTop}
	z.Voorspeld = z.Gap
	for i := 1; i <= int(proefVooruit*10); i++ {
		tau := float64(i) / 10
		if g := y - proefWater(t+tau); g < z.Voorspeld-1e-9 {
			z.Voorspeld, z.TotKam = g, tau
		}
	}
	return z
}

// ModuleStil: zo lang geen STATUS van de module (ze stuurt er vijf per
// seconde) en ze geldt als vastgelopen.
const ModuleStil = 2 * time.Second

// module houdt bij wat de brug van de golfwacht-module weet.
type module struct {
	mu              sync.Mutex
	failsafe, reden string
	laatste         time.Time // laatste STATUS-regel
	weg             bool      // de poort is dicht of kapot: USB-kabel los
}

func nieuweModule(nu time.Time) *module {
	return &module{failsafe: "geen", reden: "-", laatste: nu}
}

// lees verwerkt de regels van de module tot de poort wegvalt.
func (m *module) lees(r io.Reader, klok func() time.Time) {
	niveau := ""
	s := bufio.NewScanner(r)
	for s.Scan() {
		regel := strings.TrimSpace(s.Text())
		if strings.HasPrefix(regel, "STATUS ") {
			m.mu.Lock()
			m.failsafe, m.reden, m.laatste = veld(regel, "failsafe"), veld(regel, "reden"), klok()
			m.mu.Unlock()
			// Vijf regels per seconde is te veel om te loggen: enkel wissels.
			if n := veld(regel, "niveau"); n != niveau {
				niveau = n
				log.Printf("niveau %s (bron=%s gap=%s voorspeld=%s over=%ss kam=%s afstand=%s sensor=%s kanteling=%s temp=%s)", n,
					veld(regel, "bron"), veld(regel, "gap"), veld(regel, "voorspeld"), veld(regel, "totkam"), veld(regel, "kam"),
					veld(regel, "afstand"), veld(regel, "sensor"), veld(regel, "kanteling"), veld(regel, "temp"))
			}
			continue
		}
		if regel != "" {
			log.Printf("module: %s", regel)
		}
	}
	m.markeerWeg(s.Err())
}

// schrijf stuurt een regel. Lukt dat niet, dan is de module weg; de brug
// stopt niet meteen, want eerst moet de zee nog stilgezet worden.
func (m *module) schrijf(w io.Writer, regel string) {
	if _, err := io.WriteString(w, regel+"\n"); err != nil {
		m.markeerWeg(err)
	}
}

func (m *module) markeerWeg(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.weg {
		log.Printf("module losgekoppeld (%v)", err)
	}
	m.weg = true
}

func (m *module) toestand(nu time.Time) (failsafe, reden string, sindsStatus time.Duration, weg bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.failsafe, m.reden, nu.Sub(m.laatste), m.weg
}

// moduleKwijt zegt of de zee stil moet omdat de golfwacht weg is terwijl de
// piloot vliegt: USB-kabel los, of de module zwijgt (vastgelopen). Bij twijfel
// landen: vliegen zonder golfwacht mag niet. Op het dek is er niets te bewaken.
func moduleKwijt(weg bool, sindsStatus time.Duration, modus string) (string, bool) {
	if modus != "vlucht" {
		return "", false
	}
	switch {
	case weg:
		return "golfwacht-module losgekoppeld (USB)", true
	case sindsStatus >= ModuleStil:
		return "golfwacht-module antwoordt niet (vastgelopen?)", true
	}
	return "", false
}

// moetStoppen zegt of de failsafe van de module de gedeelde zee moet stilzetten:
// vanaf landen, zolang de server nog niet stil of vergrendeld is. Een stop die
// van de server zelf kwam, sturen we niet terug: dat is maar een echo.
func moetStoppen(failsafe, reden, modus string) bool {
	return (failsafe == "landen" || failsafe == "motoren_uit") && !echo(reden) && (modus == "vlucht" || modus == "dek")
}

// echo is waar als de module enkel vergrendeld is omdat de server het zei.
func echo(reden string) bool { return reden == "noodstop-server" || reden == "server-verbinding" }

// herstart herkent een nieuw opgestarte server: de revisie of de golfklok
// liep terug tegenover wat de brug eerder zag.
func herstart(gekend, nu *zee) bool {
	return gekend != nil && (nu.Revision < gekend.Revision || nu.T < gekend.T-1)
}

var redenUitleg = map[string]string{
	"noodstop":       "knop op de module",
	"kanteling":      "module te schuin",
	"omgeslagen":     "module omgeslagen",
	"botsing":        "schok groter dan 4 g: module gestoten of bewogen",
	"temperatuur":    "temperatuur buiten het droneprofiel",
	"imu":            "bewegingssensor antwoordt niet of meet niet meer",
	"kalibratie":     "module niet gekalibreerd in de lucht (herstart?)",
	"afstandssensor": "afstandssensor antwoordt niet",
}

// waaromTekst is de reden die op elk scherm komt.
func waaromTekst(failsafe, reden string) string {
	u, ok := redenUitleg[reden]
	if !ok {
		u = reden
	}
	return "golfwacht-module, " + u + " (" + strings.ReplaceAll(failsafe, "_", " ") + ")"
}

func kiesPoort(naam string) (string, error) {
	if naam != "" {
		return naam, nil
	}
	lijst, err := serial.GetPortsList()
	if err != nil {
		return "", err
	}
	if len(lijst) != 1 {
		return "", fmt.Errorf("kies een poort met -poort, gevonden: %v", lijst)
	}
	return lijst[0], nil
}

func haal(web *http.Client, server string, slot int, z *zee) error {
	r, err := web.Get(server + "/api/sea")
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("status %s", r.Status)
	}
	var a zeeAntwoord
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&a); err != nil {
		return err
	}
	*z = volg(a, slot)
	return nil
}

func stop(web *http.Client, server string, revisie uint64, reden string) error {
	body, _ := json.Marshal(map[string]any{"Action": "stop", "Client": klant, "Revision": revisie, "Reden": reden})
	r, err := web.Post(server+"/api/sea", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("status %s", r.Status)
	}
	return nil
}

// veld haalt sleutel=waarde uit een STATUS-regel.
func veld(regel, sleutel string) string {
	for _, f := range strings.Fields(regel) {
		if k, v, ok := strings.Cut(f, "="); ok && k == sleutel {
			return v
		}
	}
	return ""
}

func toonProfielen(w io.Writer, massa float64) {
	fmt.Fprintf(w, "Golfwacht-module: %s g extra\n\n", strconv.FormatFloat(massa, 'f', -1, 64))
	for _, p := range golfwacht.Profielen {
		c := golfwacht.Controleer(p, massa)
		oordeel := "blijft C0"
		if !c.BlijftC0 {
			oordeel = "GEEN C0 meer"
		}
		fmt.Fprintf(w, "%s (%s): %.0f g + module = %.0f g, %s\n", p.Naam, p.Sleutel, p.MassaG, c.TotaalG, oordeel)
		for _, punt := range c.Punten {
			fmt.Fprintf(w, "  - %s\n", punt)
		}
		fmt.Fprintf(w, "  bron: %s\n\n", p.Bron)
	}
}
