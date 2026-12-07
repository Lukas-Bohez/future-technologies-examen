package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go.bug.st/serial/enumerator"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"boswacht/hardware/golfwacht"
)

func TestMoetStoppen(t *testing.T) {
	for _, c := range []struct {
		failsafe, reden, modus string
		want                   bool
	}{
		{"landen", "noodstop", "vlucht", true},
		{"motoren_uit", "botsing", "vlucht", true},
		{"landen", "noodstop", "dek", true}, // noodknop op het dek vergrendelt ook
		{"landen", "kanteling", "stil", false},
		{"motoren_uit", "omgeslagen", "verbinding weg", false},
		{"terugkeren", "verbinding", "vlucht", false}, // komt van de brug zelf: niet doorgeven
		{"stilhangen", "verbinding", "vlucht", false},
		{"geen", "-", "vlucht", false},
		{"", "", "vlucht", false},
		// Echo: de module is enkel vergrendeld omdat een (vorige) server stil stond.
		// Terugsturen zette na een herstart van de server de nieuwe zee meteen stil.
		{"landen", "noodstop-server", "dek", false},
		{"landen", "noodstop-server", "vlucht", false},
		{"terugkeren", "server-verbinding", "dek", false},
	} {
		if got := moetStoppen(c.failsafe, c.reden, c.modus); got != c.want {
			t.Errorf("%s (%s) bij %s: %v", c.failsafe, c.reden, c.modus, got)
		}
	}
}

func TestHerstartVanDeServer(t *testing.T) {
	oud := &zee{Mode: "stil", T: 278, Revision: 1}
	for _, c := range []struct {
		nu   zee
		want bool
	}{
		{zee{Mode: "dek", T: 2, Revision: 0}, true},       // nieuwe server: alles terug naar nul
		{zee{Mode: "dek", T: 3, Revision: 1}, true},       // zelfde revisie, maar de golfklok liep terug
		{zee{Mode: "stil", T: 278.1, Revision: 1}, false}, // gewoon de volgende meting
		{zee{Mode: "stil", T: 277.5, Revision: 1}, false}, // kleine schommeling
	} {
		if got := herstart(oud, &c.nu); got != c.want {
			t.Errorf("%+v: %v", c.nu, got)
		}
	}
	if herstart(nil, &zee{}) {
		t.Error("eerste contact is geen herstart")
	}
}

func TestWaaromTekst(t *testing.T) {
	if s := waaromTekst("landen", "noodstop"); s != "golfwacht-module, knop op de module (landen)" {
		t.Fatal(s)
	}
	if s := waaromTekst("motoren_uit", "iets-nieuws"); s != "golfwacht-module, iets-nieuws (motoren uit)" {
		t.Fatal(s)
	}
}

// De stopopdracht moet de vorm hebben die sea_room.go aanvaardt.
func TestStopZoalsDeServerHetVerwacht(t *testing.T) {
	var kreeg map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/sea" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "vorm", 400)
			return
		}
		json.NewDecoder(r.Body).Decode(&kreeg)
	}))
	defer srv.Close()
	if err := stop(srv.Client(), srv.URL, 7, "golfwacht-module, knop op de module (landen)"); err != nil {
		t.Fatal(err)
	}
	if kreeg["Action"] != "stop" || kreeg["Revision"] != 7.0 || len(klant) < 8 || len(klant) > 64 || kreeg["Client"] != klant ||
		kreeg["Reden"] != "golfwacht-module, knop op de module (landen)" {
		t.Fatalf("opdracht %v", kreeg)
	}
}

func TestVeldUitStatus(t *testing.T) {
	r := "STATUS niveau=gevaar failsafe=landen reden=noodstop modus=vlucht gap=1.31"
	if veld(r, "failsafe") != "landen" || veld(r, "gap") != "1.31" || veld(r, "bestaat") != "" {
		t.Fatal(r)
	}
}

func TestKamRegel(t *testing.T) {
	if r, ok := kamRegel(zee{Voorspeld: 1.4, TotKam: 0.8, Kam: 0.5}); !ok || r != "KAM 1.400 0.800 0.500" {
		t.Fatalf("%q %v", r, ok)
	}
	if _, ok := kamRegel(zee{Gap: 3}); ok {
		t.Fatal("een server zonder voorspelling mag geen KAM 0 0 0 geven")
	}
}

// Het proefscenario volgt dezelfde regels als de server: de begrenzer houdt
// 1,2 m vrij en de voorspelling ziet de golftop vóór hij er is.
func TestProefZee(t *testing.T) {
	for i := 0; i < 400; i++ {
		ts := float64(i) / 10
		z := proefZee(ts)
		if z.Gap < proefMin-1e-9 || z.Voorspeld > z.Gap+1e-9 || z.TotKam < 0 || z.TotKam > proefVooruit {
			t.Fatalf("t=%.1f: %+v", ts, z)
		}
		if math.Abs(z.Kam-(z.Gap+proefWater(ts)-proefTop)) > 1e-9 {
			t.Fatalf("t=%.1f: kam %v klopt niet met gap %v", ts, z.Kam, z.Gap)
		}
	}
}

// De module aan het proefscenario, zoals op de tafel: elk niveau komt voorbij,
// en let op komt ruim voor de vrije hoogte zelf onder 1,85 m zakt.
func TestProefDoorDeModule(t *testing.T) {
	w := golfwacht.Nieuw()
	stil := golfwacht.Meting{A: [3]float64{0, 0, 1}, TempC: 22}
	nu := time.Duration(0)
	for ; w.Kalibreert(); nu += 10 * time.Millisecond {
		w.IMU(nu, stil, 0.01)
		w.Knop(nu, false)
		w.Stap(nu)
		if nu > 5*time.Second {
			t.Fatal("kalibratie raakt niet klaar")
		}
	}
	begin := nu
	gezien := map[golfwacht.Niveau]bool{}
	eersteLetOp, eersteLaag := -1.0, -1.0
	for i := 0; i < int(proefCyclus*100); i++ { // één volledige proefvlucht
		nu = begin + time.Duration(i)*10*time.Millisecond
		if i%10 == 0 { // de brug stuurt elke 100 ms
			z := proefZee(float64(i) / 100)
			w.Regel(nu, "MODUS vlucht")
			w.Regel(nu, fmt.Sprintf("GAP %.3f", z.Gap))
			r, _ := kamRegel(z)
			w.Regel(nu, r)
			if eersteLaag < 0 && z.Gap < golfwacht.ZeeGrenzen.LetOp {
				eersteLaag = float64(i) / 100
			}
		}
		w.IMU(nu, stil, 0.01)
		w.Knop(nu, false)
		w.Stap(nu)
		gezien[w.Niveau()] = true
		if eersteLetOp < 0 && w.Niveau() >= golfwacht.LetOp {
			eersteLetOp = float64(i) / 100
		}
	}
	if w.Failsafe() != golfwacht.Geen {
		t.Fatalf("failsafe %v", w.Failsafe())
	}
	for _, n := range []golfwacht.Niveau{golfwacht.Veilig, golfwacht.Golfzone, golfwacht.LetOp, golfwacht.Gevaar, golfwacht.Begrensd} {
		if !gezien[n] {
			t.Errorf("niveau %v kwam niet voorbij", n)
		}
	}
	t.Logf("let op na %.2f s, vrije hoogte pas onder 1,85 m na %.2f s", eersteLetOp, eersteLaag)
	if eersteLetOp < 0 || eersteLaag-eersteLetOp < 1 {
		t.Fatalf("de voorspelling waarschuwt niet vroeger: let op %.2f s, laag %.2f s", eersteLetOp, eersteLaag)
	}
}

// De server kent tot 8 piloten; de module bewaakt er één.
func TestVolgPiloot(t *testing.T) {
	a := zeeAntwoord{T: 12, Revision: 3, Peers: []piloot{
		{Mode: "geland", Slot: 0},
		{Mode: "vlucht", Slot: 4, Gap: 2.1, Kam: 0.9, Voorspeld: 1.6, TotKam: 1.2},
		{Mode: "vlucht", Slot: 2, Gap: 3.0, Kam: 1.5, Voorspeld: 2.4, TotKam: 0.5},
		{Mode: "terugkeer", Slot: 1},
		{Mode: "onbekend", Slot: 5}, // telemetrie weg: positie onbekend
		{Mode: "stil", Slot: 6},
	}}
	for _, c := range []struct {
		slot int
		want zee
	}{
		{-1, zee{Mode: "vlucht", T: 12, Revision: 3, Gap: 3.0, Kam: 1.5, Voorspeld: 2.4, TotKam: 0.5}},
		{4, zee{Mode: "vlucht", T: 12, Revision: 3, Gap: 2.1, Kam: 0.9, Voorspeld: 1.6, TotKam: 1.2}},
		{1, zee{Mode: "verbinding weg", T: 12, Revision: 3}},
		{0, zee{Mode: "dek", T: 12, Revision: 3}},
		{5, zee{Mode: "verbinding weg", T: 12, Revision: 3}},
		{6, zee{Mode: "stil", T: 12, Revision: 3}},
		{7, zee{Mode: "dek", T: 12, Revision: 3}},
	} {
		if got := volg(a, c.slot); got != c.want {
			t.Errorf("slot %d: %+v, wil %+v", c.slot, got, c.want)
		}
	}
	if got := volg(zeeAntwoord{Mode: "dek"}, -1); got.Mode != "dek" {
		t.Errorf("niemand in de lucht: %+v", got)
	}
	a.Mode = "stil"
	if got := volg(a, 4); got.Mode != "stil" {
		t.Errorf("noodstop geldt voor iedereen: %+v", got)
	}
}

// Zo ziet /api/sea eruit sinds er meerdere piloten zijn.
func TestHaalLeestPeers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"Mode":"dek","T":5,"Revision":2,"Slot":-1,"Peers":[{"Mode":"vlucht","Slot":3,"Gap":2.5,"Kam":1.1,"Voorspeld":1.7,"TotKam":2.2,"Ring":0}]}`))
	}))
	defer srv.Close()
	var z zee
	if err := haal(srv.Client(), srv.URL, -1, &z); err != nil {
		t.Fatal(err)
	}
	if z != (zee{Mode: "vlucht", T: 5, Revision: 2, Gap: 2.5, Kam: 1.1, Voorspeld: 1.7, TotKam: 2.2}) {
		t.Fatalf("%+v", z)
	}
}

// Wat er mis kan gaan tussen brug en server. Bij elke fout geeft haal een
// fout terug: de brug stuurt dan niets, en de module merkt zelf na 1 s dat
// de verbinding weg is (stilhangen, na 3 s terugkeren).
func TestHaalBijFouteServer(t *testing.T) {
	for _, c := range []struct {
		naam string
		doe  func(w http.ResponseWriter)
	}{
		{"500", func(w http.ResponseWriter) { http.Error(w, "kapot", 500) }},
		{"409 met lege body", func(w http.ResponseWriter) { w.WriteHeader(409) }},
		{"html i.p.v. json (verkeerde server)", func(w http.ResponseWriter) { w.Write([]byte("<!DOCTYPE html><p>Boswacht</p>")) }},
		{"afgebroken json", func(w http.ResponseWriter) { w.Write([]byte(`{"Mode":"vlucht","Peers":[{"Gap":`)) }},
		{"veld van het verkeerde type", func(w http.ResponseWriter) { w.Write([]byte(`{"Mode":"vlucht","Peers":"geen lijst"}`)) }},
		{"veel te groot", func(w http.ResponseWriter) {
			w.Write([]byte(`{"Mode":"dek","Peers":[` + strings.Repeat(`{"Mode":"dek"},`, 10000)))
		}},
		{"te traag", func(w http.ResponseWriter) { time.Sleep(time.Second) }},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { c.doe(w) }))
		web := &http.Client{Timeout: 300 * time.Millisecond}
		z := zee{Mode: "vlucht", Gap: 3}
		err := haal(web, srv.URL, -1, &z)
		srv.Close()
		if err == nil {
			t.Errorf("%s: geen fout, zee %+v", c.naam, z)
		}
		if z.Mode != "vlucht" || z.Gap != 3 {
			t.Errorf("%s: de oude toestand werd half overschreven: %+v", c.naam, z)
		}
	}
	// Geen server op dat adres.
	if err := haal(&http.Client{Timeout: 300 * time.Millisecond}, "http://127.0.0.1:1", -1, &zee{}); err == nil {
		t.Error("geen server, toch geen fout")
	}
}

// Onzin in de antwoorden die toch geldige json is.
func TestVolgOnzin(t *testing.T) {
	for _, a := range []zeeAntwoord{
		{Mode: "vlucht", Peers: []piloot{{Mode: "vliegend schotel", Slot: 0}}},
		{Mode: "", Peers: nil},
		{Mode: "vlucht", Peers: []piloot{{Mode: "vlucht", Slot: -5}, {Mode: "vlucht", Slot: 99}}},
	} {
		z := volg(a, -1)
		switch z.Mode {
		case "dek", "vlucht", "stil", "verbinding weg":
		default:
			t.Errorf("%+v gaf modus %q", a, z.Mode)
		}
	}
}

// Een noodstop die de server niet aanneemt, moet als fout terugkomen: de brug
// probeert het dan 100 ms later opnieuw.
func TestStopDieMislukt(t *testing.T) {
	for _, code := range []int{403, 409, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
		err := stop(srv.Client(), srv.URL, 1, "proef")
		srv.Close()
		if err == nil {
			t.Errorf("status %d: geen fout", code)
		}
	}
	if err := stop(&http.Client{Timeout: 300 * time.Millisecond}, "http://127.0.0.1:1", 1, "proef"); err == nil {
		t.Error("geen server, toch geen fout")
	}
}

// Kapotte of halve STATUS-regels van de module.
func TestKapotteStatus(t *testing.T) {
	for _, r := range []string{"STATUS", "STATUS failsafe", "STATUS failsafe=", "STATUS =landen", "STATUS failsafe==landen", "STAT\x00US failsafe=landen"} {
		f := veld(r, "failsafe")
		if moetStoppen(f, veld(r, "reden"), "vlucht") && f != "landen" {
			t.Errorf("%q: stopt de zee met failsafe %q", r, f)
		}
	}
}

// De golfwacht verdwijnt terwijl de piloot vliegt: dan moet de zee stil.
func TestModuleKwijt(t *testing.T) {
	for _, c := range []struct {
		weg   bool
		stil  time.Duration
		modus string
		want  bool
	}{
		{false, 200 * time.Millisecond, "vlucht", false}, // gewoon
		{true, 0, "vlucht", true},                        // USB-kabel los
		{false, ModuleStil, "vlucht", true},              // vastgelopen
		{false, ModuleStil - time.Millisecond, "vlucht", false},
		{true, time.Hour, "dek", false}, // niemand vliegt: niets te bewaken
		{true, time.Hour, "stil", false},
		{true, time.Hour, "verbinding weg", false}, // de server laat al terugkeren
	} {
		uitleg, kwijt := moduleKwijt(c.weg, c.stil, c.modus)
		if kwijt != c.want || (kwijt && !strings.Contains(uitleg, "golfwacht-module")) {
			t.Errorf("weg=%v stil=%v %s: %v %q", c.weg, c.stil, c.modus, kwijt, uitleg)
		}
	}
}

// De kabel wordt uitgetrokken: de poort sluit, en de brug weet het.
func TestKabelLos(t *testing.T) {
	r, w := io.Pipe()
	nu := time.Unix(1000, 0)
	m := nieuweModule(nu)
	klaar := make(chan bool)
	go func() { m.lees(r, func() time.Time { return nu.Add(time.Second) }); close(klaar) }()
	io.WriteString(w, "STATUS niveau=letop failsafe=geen reden=- modus=vlucht\n")
	io.WriteString(w, "STATUS niveau=gevaar failsafe=landen reden=noodstop modus=vlucht\n")
	w.CloseWithError(errors.New("de USB-kabel is los"))
	select {
	case <-klaar:
	case <-time.After(time.Second):
		t.Fatal("lees stopt niet als de poort wegvalt")
	}
	mt := m.toestand(nu.Add(1500 * time.Millisecond))
	f, reden, sinds, weg := mt.failsafe, mt.reden, mt.sindsStatus, mt.weg
	if f != "landen" || reden != "noodstop" || sinds != 500*time.Millisecond || !weg {
		t.Fatalf("%s %s %v %v", f, reden, sinds, weg)
	}
	if _, kwijt := moduleKwijt(weg, sinds, "vlucht"); !kwijt {
		t.Fatal("kabel los in de vlucht moet de zee stilzetten")
	}
}

// De module blijft aangesloten maar zwijgt (vastgelopen firmware).
func TestModuleZwijgt(t *testing.T) {
	nu := time.Unix(1000, 0)
	m := nieuweModule(nu)
	m.lees(strings.NewReader("STATUS niveau=veilig failsafe=geen reden=-\nLOG iets\nrommel zonder status\n"), func() time.Time { return nu })
	sinds := m.toestand(nu.Add(ModuleStil)).sindsStatus
	if _, kwijt := moduleKwijt(false, sinds, "vlucht"); !kwijt {
		t.Fatalf("%v zonder STATUS, toch niet kwijt", sinds)
	}
	// Andere regels dan STATUS tellen niet als teken van leven.
	m2 := nieuweModule(nu)
	m2.lees(strings.NewReader("LOG nog bezig\nFAILSAFE landen imu\n"), func() time.Time { return nu.Add(time.Minute) })
	if sinds := m2.toestand(nu.Add(ModuleStil)).sindsStatus; sinds < ModuleStil {
		t.Fatalf("LOG-regels hielden de module levend: %v", sinds)
	}
}

type kapotteSchrijver struct{}

func (kapotteSchrijver) Write([]byte) (int, error) { return 0, errors.New("toegang geweigerd") }

// Schrijven mislukt (kabel net los): de brug sluit niet meteen af, want eerst
// moet de zee nog stil.
func TestSchrijfFoutIsKabelLos(t *testing.T) {
	m := nieuweModule(time.Now())
	m.schrijf(kapotteSchrijver{}, "GAP 3")
	if !m.toestand(time.Now()).weg {
		t.Fatal("schrijffout niet gezien")
	}
}

// Kabel los tijdens de vlucht, van begin tot eind tegen een nagebootste
// server: de brug stuurt een noodstop met de juiste reden.
func TestKabelLosStuurtNoodstop(t *testing.T) {
	var ontvangen map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&ontvangen)
	}))
	defer srv.Close()
	m := nieuweModule(time.Now())
	m.schrijf(kapotteSchrijver{}, "MODUS vlucht")
	mt := m.toestand(time.Now())
	sinds, weg := mt.sindsStatus, mt.weg
	uitleg, kwijt := moduleKwijt(weg, sinds, "vlucht")
	if !kwijt {
		t.Fatal("niet kwijt")
	}
	if err := stop(srv.Client(), srv.URL, 4, uitleg); err != nil {
		t.Fatal(err)
	}
	if ontvangen["Action"] != "stop" || ontvangen["Reden"] != "golfwacht-module losgekoppeld (USB)" {
		t.Fatalf("server kreeg %v", ontvangen)
	}
}

// De beslissingen van de brug, tik per tik, zonder poort of netwerk.
func TestBewakerTik(t *testing.T) {
	nu := time.Unix(1000, 0)
	gewoon := moduleToestand{failsafe: "geen", reden: "-", sindsStatus: 200 * time.Millisecond}
	vlucht := zee{Mode: "vlucht", T: 10, Gap: 2.5, Kam: 1.1, Voorspeld: 1.7, TotKam: 2.2, Revision: 3}

	b := &bewaker{bron: "sim"}
	u := b.tik(vlucht, nu, gewoon)
	want := []string{"BRON sim", "MODUS vlucht", "GAP 2.500", "KAM 1.700 2.200 1.100"}
	if fmt.Sprint(u.regels) != fmt.Sprint(want) || u.stop != "" || u.einde {
		t.Fatalf("eerste tik: %+v", u)
	}
	if u = b.tik(vlucht, nu.Add(100*time.Millisecond), gewoon); len(u.regels) != 3 {
		t.Fatalf("BRON enkel elke seconde: %v", u.regels)
	}

	// Nieuwe oefening op de server: eerst RESET, en de STATUS van vlak
	// daarvoor (nog met de oude failsafe) telt even niet.
	oefening := vlucht
	oefening.Revision = 4
	oud := moduleToestand{failsafe: "landen", reden: "noodstop", sindsStatus: 100 * time.Millisecond}
	u = b.tik(oefening, nu.Add(200*time.Millisecond), oud)
	if len(u.regels) == 0 || u.regels[0] != "RESET" || u.stop != "" {
		t.Fatalf("nieuwe oefening: %+v", u)
	}
	if u = b.tik(oefening, nu.Add(800*time.Millisecond), oud); u.stop != "golfwacht-module, knop op de module (landen)" {
		t.Fatalf("na de wachttijd telt de failsafe wel: %+v", u)
	}
}

func TestBewakerServerHerstart(t *testing.T) {
	nu := time.Unix(1000, 0)
	b := &bewaker{}
	b.tik(zee{Mode: "stil", T: 300, Revision: 9}, nu, moduleToestand{failsafe: "landen", reden: "noodstop-server"})
	if !b.serverWeg() || b.serverWeg() {
		t.Fatal("serverWeg meldt enkel het begin van een onderbreking")
	}
	// De nieuwe server begint opnieuw bij revisie 0: de oude servernoodstop
	// van de module wordt gewist...
	u := b.tik(zee{Mode: "dek", T: 1}, nu.Add(5*time.Second), moduleToestand{failsafe: "landen", reden: "noodstop-server"})
	if len(u.regels) == 0 || u.regels[0] != "RESET" || u.log == "" {
		t.Fatalf("server herstart: %+v", u)
	}
	// Zo ook de verbindingsfailsafe die ontstond omdat de server even weg was
	// (server herstart tijdens een vlucht): anders blijft de module in
	// "terugkeren" hangen en speelt ze nooit meer de parkeersensor.
	b = &bewaker{}
	b.tik(zee{Mode: "vlucht", T: 300, Revision: 9}, nu, moduleToestand{failsafe: "geen", reden: "-"})
	b.serverWeg()
	u = b.tik(zee{Mode: "dek", T: 1}, nu.Add(5*time.Second), moduleToestand{failsafe: "terugkeren", reden: "verbinding"})
	if len(u.regels) == 0 || u.regels[0] != "RESET" {
		t.Fatalf("verbindingsfailsafe na server herstart blijft: %+v", u)
	}
	// Dezelfde server die gewoon doorloopt: de verbindingsfailsafe blijft.
	b = &bewaker{}
	b.tik(zee{Mode: "vlucht", T: 300, Revision: 9}, nu, moduleToestand{failsafe: "geen", reden: "-"})
	b.serverWeg()
	u = b.tik(zee{Mode: "vlucht", T: 304, Revision: 9}, nu.Add(4*time.Second), moduleToestand{failsafe: "terugkeren", reden: "verbinding"})
	if len(u.regels) > 0 && u.regels[0] == "RESET" {
		t.Fatalf("verbindingsfailsafe gewist zonder herstart: %+v", u)
	}
	// ...maar een failsafe van de module zelf blijft staan.
	b = &bewaker{}
	b.tik(zee{Mode: "vlucht", T: 300, Revision: 9}, nu, moduleToestand{failsafe: "landen", reden: "kanteling"})
	b.serverWeg()
	u = b.tik(zee{Mode: "dek", T: 1}, nu.Add(5*time.Second), moduleToestand{failsafe: "landen", reden: "kanteling"})
	if len(u.regels) > 0 && u.regels[0] == "RESET" {
		t.Fatalf("eigen failsafe gewist: %+v", u)
	}
}

func TestBewakerModuleWeg(t *testing.T) {
	nu := time.Unix(1000, 0)
	b := &bewaker{}
	weg := moduleToestand{failsafe: "geen", weg: true}
	if u := b.tik(zee{Mode: "vlucht", Revision: 1}, nu, weg); u.stop != "golfwacht-module losgekoppeld (USB)" || u.einde {
		t.Fatalf("in de vlucht: eerst de zee stil: %+v", u)
	}
	if u := b.tik(zee{Mode: "stil", Revision: 2}, nu, weg); !u.einde {
		t.Fatalf("zee stil: nu mag de brug stoppen: %+v", u)
	}
	if u := (&bewaker{proef: true}).tik(proefZee(0), nu, weg); !u.einde || u.stop != "" {
		t.Fatalf("proef zonder server: gewoon stoppen: %+v", u)
	}
}

func TestBewakerProefStuurtGeenNoodstop(t *testing.T) {
	b := &bewaker{proef: true}
	u := b.tik(proefZee(0), time.Unix(1000, 0), moduleToestand{failsafe: "motoren_uit", reden: "botsing"})
	if u.stop != "" {
		t.Fatalf("zonder server is er niemand om te stoppen: %+v", u)
	}
}

// Een boom of muur opzij telt zoals water eronder: de module krijgt de
// kleinste afstand. Een oudere server zonder Nabij werkt zoals voordien.
func TestVolgNabij(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	for _, c := range []struct {
		gap   float64
		nabij *float64
		wil   float64
	}{
		{3, nil, 3},      // oudere server
		{3, f(1.3), 1.3}, // boom opzij
		{1.5, f(4), 1.5}, // niets in de buurt, water dichter
		{2, f(0), 0},     // tegen de muur
	} {
		z := volg(zeeAntwoord{Peers: []piloot{{Mode: "vlucht", Gap: c.gap, Nabij: c.nabij}}}, -1)
		if z.Gap != c.wil {
			t.Errorf("gap %v nabij %v: %v, wil %v", c.gap, c.nabij, z.Gap, c.wil)
		}
	}
	var a zeeAntwoord
	if err := json.Unmarshal([]byte(`{"Peers":[{"Mode":"vlucht","Gap":3,"Nabij":0.9}]}`), &a); err != nil {
		t.Fatal(err)
	}
	if z := volg(a, -1); z.Gap != .9 {
		t.Fatalf("uit json: %v", z.Gap)
	}
}

// De speler die in het spel gekozen is, krijgt de module. -slot gaat voor, en
// een oudere server zonder keuze werkt zoals voordien.
func TestVolgGekozenSpeler(t *testing.T) {
	een, min1, uit := 1, -1, golfwachtUit
	peers := []piloot{{Mode: "vlucht", Slot: 0, Gap: 5}, {Mode: "vlucht", Slot: 1, Gap: 2}}
	for _, c := range []struct {
		golfwacht *int
		slot      int
		wil       float64
	}{
		{nil, -1, 5},   // oudere server: laagste dek
		{&min1, -1, 5}, // automatisch
		{&een, -1, 2},  // speler 2 gekozen
		{&een, 0, 5},   // -slot 0 gaat voor
		{&uit, 0, 5},   // -slot gaat ook voor op "uit"
	} {
		if z := volg(zeeAntwoord{Peers: peers, Golfwacht: c.golfwacht}, c.slot); z.Gap != c.wil {
			t.Errorf("golfwacht %v slot %d: gap %v, wil %v", c.golfwacht, c.slot, z.Gap, c.wil)
		}
	}
}

// "Uit" in het spel: de module volgt niemand. De brug stuurt dan geen vlucht
// door, dus de module piept niet en kent geen verbindingsfailsafe in de lucht.
func TestVolgUit(t *testing.T) {
	uit := golfwachtUit
	z := volg(zeeAntwoord{Peers: []piloot{{Mode: "vlucht", Slot: 0, Gap: 1.3}}, Golfwacht: &uit}, -1)
	if z.Mode != "dek" || z.Gap != 0 {
		t.Fatalf("module uit: %+v, wil dek zonder gap", z)
	}
	// Een noodstop van de server blijft wel doorkomen.
	if z := volg(zeeAntwoord{Mode: "stil", Golfwacht: &uit}, -1); z.Mode != "stil" {
		t.Fatalf("noodstop met module uit: %+v", z)
	}
}

// Piepen uit in het spel: de brug zegt het de module bij een wissel, en elke
// seconde opnieuw zolang het uit staat (een herstarte module piept weer).
func TestBewakerGeluid(t *testing.T) {
	b := &bewaker{proef: true}
	nu := time.Unix(1000, 0)
	geluid := func(z zee) []string {
		var g []string
		for _, r := range b.tik(z, nu, moduleToestand{failsafe: "geen", reden: "-"}).regels {
			if strings.HasPrefix(r, "GELUID") {
				g = append(g, r)
			}
		}
		return g
	}
	if g := geluid(zee{Mode: "vlucht", Gap: 3}); len(g) != 0 {
		t.Fatalf("geluid aan is de standaard, niets te zeggen: %v", g)
	}
	if g := geluid(zee{Mode: "vlucht", Gap: 3, Stil: true}); len(g) != 1 || g[0] != "GELUID uit" {
		t.Fatalf("wissel naar uit: %v", g)
	}
	herhaald := 0
	for range 20 {
		herhaald += len(geluid(zee{Mode: "vlucht", Gap: 3, Stil: true}))
	}
	if herhaald != 2 {
		t.Fatalf("in 2 s %d keer herhaald, wil 2 (elke seconde)", herhaald)
	}
	if g := geluid(zee{Mode: "vlucht", Gap: 3}); len(g) != 1 || g[0] != "GELUID aan" {
		t.Fatalf("wissel naar aan: %v", g)
	}
	if z := volg(zeeAntwoord{Peers: []piloot{{Mode: "vlucht", Gap: 3, Stil: true}}}, -1); !z.Stil {
		t.Fatal("volg geeft Stil niet door")
	}
}

func TestBrugKiestDeEnigeUSBPoort(t *testing.T) {
	bt := func(n string) *enumerator.PortDetails { return &enumerator.PortDetails{Name: n} }
	usb := &enumerator.PortDetails{Name: "COM3", IsUSB: true, VID: "10C4", PID: "EA60"}
	if got, err := kiesUitLijst([]*enumerator.PortDetails{bt("COM4"), usb, bt("COM5"), bt("COM7")}); err != nil || got != "COM3" {
		t.Fatalf("met Bluetooth-poorten erbij: %q, %v", got, err)
	}
	if got, err := kiesUitLijst([]*enumerator.PortDetails{bt("COM1")}); err != nil || got != "COM1" {
		t.Fatalf("enige poort: %q, %v", got, err)
	}
	if _, err := kiesUitLijst([]*enumerator.PortDetails{bt("COM4"), bt("COM5")}); err == nil {
		t.Fatal("zonder USB-poort moet de brug om -poort vragen")
	}
	if _, err := kiesUitLijst(nil); err == nil {
		t.Fatal("zonder poorten moet de brug een fout geven")
	}
}
