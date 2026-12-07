package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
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
	}}
	for _, c := range []struct {
		slot int
		want zee
	}{
		{-1, zee{Mode: "vlucht", T: 12, Revision: 3, Gap: 3.0, Kam: 1.5, Voorspeld: 2.4, TotKam: 0.5}},
		{4, zee{Mode: "vlucht", T: 12, Revision: 3, Gap: 2.1, Kam: 0.9, Voorspeld: 1.6, TotKam: 1.2}},
		{1, zee{Mode: "verbinding weg", T: 12, Revision: 3}},
		{0, zee{Mode: "dek", T: 12, Revision: 3}},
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
