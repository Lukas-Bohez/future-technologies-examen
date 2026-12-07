package main

// Golfwacht via Wi-Fi. De ESP32 met de Arduino-firmware (map golfwacht-wifi)
// meet en schakelt enkel. Elke 10 ms stuurt ze één UDP-pakket:
//
//	G <ms sinds opstart> <14 bytes MPU6050 in hex, of -> <knop 0|1> <echo in µs, of ->
//
// De brug laat die metingen door hetzelfde pakket golfwacht lopen als de
// TinyGo-firmware, en antwoordt met wat de led en de buzzer moeten doen:
//
//	UIT <rood> <groen> <blauw> <toon in Hz, 0 = stil>
//
// Voor de rest van de brug gedraagt een wifiModule zich als een seriële poort:
// wat de brug schrijft (GAP, KAM, MODUS ...) gaat naar golfwacht.Regel, en wat
// golfwacht meldt (STATUS, LOG ...) is te lezen. Zo blijven alle beveiligingen
// van de brug gelden. Valt de Wi-Fi weg, dan komen er geen metingen en dus geen
// STATUS-regels meer, en zet de brug na ModuleStil de zee stil, net als bij een
// vastgelopen module aan USB.

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"boswacht/hardware/golfwacht"
)

const (
	maxPakket = 128             // een meting is ~50 bytes; langer is geen meting
	maxRegel  = 64              // zoals de TinyGo-firmware: langere regels tellen niet
	lusDt     = 0.01            // s, de lus van de module
	maxDt     = 0.1             // s: na een Wi-Fi-hapering niet over seconden integreren
	imuFoutNa = 5               // mislukte lezingen na elkaar, zoals de TinyGo-firmware
	oudPakket = 1000            // ms: zoveel ouder dan het vorige = te laat aangekomen
	wisselNa  = 2 * time.Second // zo lang stil voor een ander adres de module mag zijn
)

// wifiModule is de golfwacht-logica van één module die via Wi-Fi meet.
type wifiModule struct {
	mu        sync.Mutex
	w         *golfwacht.Wacht
	nu        func() time.Duration
	vorigeMs  uint32
	gezien    bool // al een meting gehad
	imuFouten int

	conn   net.PacketConn
	lezer  *io.PipeReader // regels van golfwacht, voor de brug
	regels *io.PipeWriter
}

func nieuweWifiModule(nu func() time.Duration) *wifiModule {
	m := &wifiModule{w: golfwacht.Nieuw(), nu: nu}
	m.lezer, m.regels = io.Pipe()
	return m
}

// luisterWifi wacht op adres (bv. ":4210") op de metingen van één module.
func luisterWifi(adres string) (*wifiModule, error) {
	conn, err := net.ListenPacket("udp", adres)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	m := nieuweWifiModule(func() time.Duration { return time.Since(start) })
	m.conn = conn
	go m.luister(conn)
	return m, nil
}

var errOud = errors.New("te laat aangekomen of dubbel pakket")

// pakket verwerkt één meting en zegt wat de module nu moet doen. Een pakket
// dat niet helemaal klopt, verandert niets.
func (m *wifiModule) pakket(tekst string) (golfwacht.Uitvoer, error) {
	f := strings.Fields(tekst)
	if len(f) != 5 || f[0] != "G" {
		return golfwacht.Uitvoer{}, fmt.Errorf("geen meting: %q", tekst)
	}
	ms, err := strconv.ParseUint(f[1], 10, 32)
	if err != nil {
		return golfwacht.Uitvoer{}, fmt.Errorf("tijd: %w", err)
	}
	var ruw []byte
	if f[2] != "-" {
		if ruw, err = hex.DecodeString(f[2]); err != nil || len(ruw) != golfwacht.MPUDataLengte {
			return golfwacht.Uitvoer{}, fmt.Errorf("bewegingssensor: %q", f[2])
		}
	}
	if f[3] != "0" && f[3] != "1" {
		return golfwacht.Uitvoer{}, fmt.Errorf("knop: %q", f[3])
	}
	echo := time.Duration(-1)
	if f[4] != "-" {
		us, err := strconv.ParseUint(f[4], 10, 32)
		if err != nil {
			return golfwacht.Uitvoer{}, fmt.Errorf("echo: %w", err)
		}
		echo = time.Duration(us) * time.Microsecond
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	dt := lusDt
	if m.gezien {
		// Verschil met overloop: millis() telt na 49 dagen opnieuw vanaf 0.
		switch d := int32(uint32(ms) - m.vorigeMs); {
		case d > 0:
			dt = min(float64(d)/1000, maxDt)
		case d >= -oudPakket:
			return golfwacht.Uitvoer{}, errOud
		default: // veel ouder: de ESP32 is herstart, de tijd begint opnieuw
			log.Print("module via Wi-Fi herstart")
		}
	}
	m.vorigeMs, m.gezien = uint32(ms), true

	nu := m.nu()
	if ruw == nil {
		if m.imuFouten++; m.imuFouten >= imuFoutNa {
			m.w.IMUFout(nu)
		}
	} else {
		m.imuFouten = 0
		m.w.IMURuw(nu, ruw, dt)
	}
	if echo >= 0 {
		m.w.Echo(nu, echo)
	}
	m.w.Knop(nu, f[3] == "1")
	return m.w.Stap(nu), nil
}

// Write geeft de regels van de brug door aan golfwacht, zoals de UART doet.
func (m *wifiModule) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range strings.Split(string(p), "\n") {
		if r = strings.TrimRight(r, "\r"); r != "" && len(r) <= maxRegel {
			m.w.Regel(m.nu(), r)
		}
	}
	return len(p), nil
}

// Read geeft de regels van golfwacht (STATUS, LOG ...).
func (m *wifiModule) Read(p []byte) (int, error) { return m.lezer.Read(p) }

func (m *wifiModule) Close() error {
	m.regels.Close()
	if m.conn != nil {
		return m.conn.Close()
	}
	return nil
}

// antwoord is wat de ESP32 met de led en de buzzer moet doen.
func antwoord(u golfwacht.Uitvoer) string {
	return fmt.Sprintf("UIT %d %d %d %d\n", u.R, u.G, u.B, u.ToonHz)
}

// luister verwerkt de pakketten tot de verbinding sluit. De brug bewaakt één
// module: pakketten van een tweede adres tellen niet, tenzij de eerste al
// wisselNa stil is (bv. een ESP32 die na een herstart een ander IP kreeg).
func (m *wifiModule) luister(conn net.PacketConn) {
	buf := make([]byte, maxPakket)
	var module string
	var laatst time.Time
	for {
		n, van, err := conn.ReadFrom(buf)
		if err != nil {
			m.regels.CloseWithError(err)
			return
		}
		if n == maxPakket {
			continue // afgekapt: geen meting
		}
		nu := time.Now()
		if a := van.String(); a != module {
			if module != "" && nu.Sub(laatst) < wisselNa {
				continue
			}
			log.Printf("module via Wi-Fi: %s", a)
			module = a
		}
		u, err := m.pakket(string(buf[:n]))
		if err != nil {
			continue
		}
		laatst = nu
		if _, err := conn.WriteTo([]byte(antwoord(u)), van); err != nil {
			log.Printf("antwoord naar module: %v", err)
		}
		for _, r := range u.Regels {
			if _, err := io.WriteString(m.regels, r+"\n"); err != nil {
				return
			}
		}
	}
}
