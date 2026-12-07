package main

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"boswacht/hardware/golfwacht"
)

// ruwHex is een echte MPU6050-meting op een bureau, met wat ruis, zoals de
// ESP32 ze in een pakket zet.
func ruwHex(i int) string {
	ruw := make([]byte, 14)
	for k, v := range []int16{-2335 + int16(i%7), -1516 - int16(i%5), -3031 + int16(i%3), -4464, -262 + int16(i%4), 131, int16(i % 2)} {
		binary.BigEndian.PutUint16(ruw[2*k:], uint16(v))
	}
	return hex.EncodeToString(ruw)
}

// wifiKlaar geeft een gekalibreerde module die vliegt, met een eigen klok.
func wifiKlaar(t *testing.T) (*wifiModule, *time.Duration, *int) {
	t.Helper()
	klok := time.Duration(0)
	m := nieuweWifiModule(func() time.Duration { return klok })
	ms := 0
	for i := 0; m.w.Kalibreert(); i++ {
		klok += 10 * time.Millisecond
		ms += 10
		if _, err := m.pakket(fmt.Sprintf("G %d %s 0 -", ms, ruwHex(i))); err != nil {
			t.Fatal(err)
		}
		if klok > 5*time.Second {
			t.Fatal("kalibratie raakt niet klaar via Wi-Fi")
		}
	}
	m.Write([]byte("MODUS vlucht\nGAP 3\n"))
	return m, &klok, &ms
}

// Via Wi-Fi beslist dezelfde golfwacht-logica als via USB: te laag boven het
// water is begrensd, met de aanhoudende toon.
func TestWifiZoalsUSB(t *testing.T) {
	m, klok, ms := wifiKlaar(t)
	var u golfwacht.Uitvoer
	status := ""
	for i := 0; i < 50; i++ {
		*klok += 10 * time.Millisecond
		*ms += 10
		if i%10 == 0 {
			m.Write([]byte("GAP 1.0\r\n"))
		}
		var err error
		if u, err = m.pakket(fmt.Sprintf("G %d %s 0 -", *ms, ruwHex(i))); err != nil {
			t.Fatal(err)
		}
		for _, r := range u.Regels {
			if strings.HasPrefix(r, "STATUS ") {
				status = r
			}
		}
	}
	if m.w.Niveau() != golfwacht.Begrensd || u.ToonHz == 0 {
		t.Fatalf("niveau %v, toon %d Hz: wil begrensd met toon", m.w.Niveau(), u.ToonHz)
	}
	if !strings.Contains(status, "niveau=begrensd") {
		t.Fatalf("de brug ziet het niet: %q", status)
	}
	if a := antwoord(u); !strings.HasPrefix(a, "UIT ") || !strings.HasSuffix(a, fmt.Sprintf(" %d\n", u.ToonHz)) {
		t.Fatalf("antwoord %q", a)
	}
}

// Kapotte pakketten (storing, iemand anders op het netwerk) veranderen niets.
func TestWifiKapotPakket(t *testing.T) {
	m, _, ms := wifiKlaar(t)
	goed := ruwHex(0)
	for _, p := range []string{
		"",
		"G",
		fmt.Sprintf("G %d %s 0", *ms+10, goed), // veld te weinig
		fmt.Sprintf("G %d %s 0 - x", *ms+10, goed),     // veld te veel
		fmt.Sprintf("X %d %s 0 -", *ms+10, goed),       // ander soort pakket
		fmt.Sprintf("G -5 %s 0 -", goed),               // negatieve tijd
		fmt.Sprintf("G 99999999999 %s 0 -", goed),      // past niet in 32 bit
		fmt.Sprintf("G %d %s 0 -", *ms+10, goed[:26]),  // 13 bytes
		fmt.Sprintf("G %d %s00 0 -", *ms+10, goed),     // 15 bytes
		fmt.Sprintf("G %d zz%s 0 -", *ms+10, goed[2:]), // geen hex
		fmt.Sprintf("G %d %s 2 -", *ms+10, goed),       // knop
		fmt.Sprintf("G %d %s 0 NaN", *ms+10, goed),     // echo
		fmt.Sprintf("G %d %s 0 -1", *ms+10, goed),      // negatieve echo
		"UIT 255 0 0 2700",                             // ons eigen antwoord, teruggekaatst
	} {
		voor := *m.w
		if _, err := m.pakket(p); err == nil {
			t.Errorf("%q aanvaard", p)
		}
		if m.vorigeMs != uint32(*ms) || m.w.Niveau() != voor.Niveau() || m.w.Failsafe() != voor.Failsafe() {
			t.Errorf("%q veranderde de toestand", p)
		}
	}
}

// UDP kan pakketten dubbel of in de verkeerde volgorde afleveren. Een oud
// pakket telt niet; een ESP32 die herstart (tijd weer bij 0) wel.
func TestWifiVolgorde(t *testing.T) {
	m, _, ms := wifiKlaar(t)
	for _, oud := range []int{*ms, *ms - 10, *ms - oudPakket} {
		if _, err := m.pakket(fmt.Sprintf("G %d %s 0 -", oud, ruwHex(1))); !errors.Is(err, errOud) {
			t.Errorf("pakket van %d ms (laatste %d): %v, wil errOud", oud, *ms, err)
		}
	}
	if _, err := m.pakket(fmt.Sprintf("G 20 %s 0 -", ruwHex(2))); err != nil {
		t.Fatalf("herstart van de ESP32 niet aanvaard: %v", err)
	}
	if m.vorigeMs != 20 {
		t.Fatalf("na herstart: vorige %d ms", m.vorigeMs)
	}
	// Na 49 dagen loopt millis() over: dat is gewoon de volgende meting.
	m.vorigeMs = 1<<32 - 5
	if _, err := m.pakket(fmt.Sprintf("G 5 %s 0 -", ruwHex(3))); err != nil {
		t.Fatalf("overloop van millis(): %v", err)
	}
}

// De ESP32 stuurt "-" als de MPU6050 niet antwoordt. Eén keer is een storing,
// vijf keer na elkaar is een kapotte sensor: landen. Een herstart van de ESP32
// wist dat niet, want de logica draait in de brug.
func TestWifiSensorWeg(t *testing.T) {
	m, klok, ms := wifiKlaar(t)
	stuur := func(ruw string) {
		t.Helper()
		*klok += 10 * time.Millisecond
		*ms += 10
		m.Write([]byte("GAP 3\n"))
		if _, err := m.pakket(fmt.Sprintf("G %d %s 0 -", *ms, ruw)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < imuFoutNa-1; i++ {
		stuur("-")
	}
	stuur(ruwHex(0))
	if m.w.Failsafe() != golfwacht.Geen {
		t.Fatalf("vier storingen met een goede meting ertussen: %v", m.w.Failsafe())
	}
	for i := 0; i < imuFoutNa; i++ {
		stuur("-")
	}
	if m.w.Failsafe() != golfwacht.Landen {
		t.Fatalf("vijf keer geen sensor: %v, wil landen", m.w.Failsafe())
	}
	*ms = 0 // herstart van de ESP32, de sensor werkt weer
	stuur(ruwHex(1))
	if m.w.Failsafe() != golfwacht.Landen {
		t.Fatalf("na herstart van de ESP32: %v, de failsafe moet blijven", m.w.Failsafe())
	}
}

// Regels die de UART van de module ook niet zou aannemen, tellen niet.
func TestWifiLangeRegel(t *testing.T) {
	m, _, _ := wifiKlaar(t)
	n, err := m.Write([]byte("GAP 3" + strings.Repeat(" ", maxRegel) + "\nMODUS dek\n"))
	if err != nil || n == 0 {
		t.Fatal(n, err)
	}
	if m.w.Failsafe() != golfwacht.Geen {
		t.Fatalf("%v", m.w.Failsafe())
	}
}

// Over echte UDP: de module krijgt antwoord, de brug leest STATUS, een tweede
// toestel op dezelfde poort telt niet, en valt de Wi-Fi weg, dan zet de brug
// de zee stil.
func TestWifiViaUDP(t *testing.T) {
	m, err := luisterWifi("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	b := nieuweModule(time.Now())
	klaar := make(chan struct{})
	go func() { b.lees(m, time.Now); close(klaar) }()

	esp, err := net.DialUDP("udp", nil, m.conn.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer esp.Close()
	ander, err := net.DialUDP("udp", nil, m.conn.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer ander.Close()

	buf := make([]byte, 64)
	for i := 1; i <= 30; i++ {
		esp.Write([]byte(fmt.Sprintf("G %d %s 0 -", i*10, ruwHex(i))))
		esp.SetReadDeadline(time.Now().Add(time.Second))
		n, err := esp.Read(buf)
		if err != nil {
			t.Fatalf("pakket %d: geen antwoord: %v", i, err)
		}
		if !strings.HasPrefix(string(buf[:n]), "UIT ") {
			t.Fatalf("antwoord %q", buf[:n])
		}
	}

	ander.Write([]byte(fmt.Sprintf("G 10 %s 1 -", ruwHex(0))))
	ander.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if n, err := ander.Read(buf); err == nil {
		t.Fatalf("een tweede toestel kreeg antwoord: %q", buf[:n])
	}

	nu := time.Now()
	if s := b.toestand(nu); s.weg || s.sindsStatus > time.Second {
		t.Fatalf("de brug hoort de module niet: %+v", s)
	}
	// Wi-Fi weg: geen metingen meer, dus geen STATUS. Na ModuleStil stopt de zee.
	s := b.toestand(nu.Add(ModuleStil))
	if reden, stop := moduleKwijt(s.weg, s.sindsStatus, "vlucht"); !stop || !strings.Contains(reden, "Wi-Fi") {
		t.Fatalf("Wi-Fi weg: stop=%v (%s)", stop, reden)
	}

	m.Close()
	select {
	case <-klaar:
	case <-time.After(time.Second):
		t.Fatal("de brug merkt niet dat de verbinding dicht is")
	}
	if !b.toestand(time.Now()).weg {
		t.Fatal("verbinding dicht maar niet weg")
	}
}
