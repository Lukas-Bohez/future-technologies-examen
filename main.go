package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed index.html bos.html ocean.html ocean.css hardware.html src/hardware.mjs src/sea.mjs src/sea-camera.mjs src/sea-physics.mjs src/sea-weather.mjs src/coast.mjs src/coast-layout.json src/civilians.mjs src/flight-safety.mjs src/hazards.mjs src/hazards-view.mjs src/swarm.mjs
//go:embed src/procedural-world.mjs src/world-chunks.mjs src/world-objectives.mjs src/sea-search.mjs src/sea-voice.mjs src/moon.mjs src/moon-view.mjs src/sea-training.mjs
//go:embed src/moon-arena.mjs src/moon-arena-view.mjs src/moon-leg.mjs src/people-mesh.mjs
//go:embed vendor/babylon-8.0.0.js vendor/babylon-LICENSE.md vendor/babylon-NOTICE.md
var assets embed.FS

type drone struct {
	ID       int     `json:"id"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Altitude float64 `json:"altitude"`
	Battery  float64 `json:"battery"`
	Phase    float64 `json:"phase"`
	Mode     string  `json:"mode"`
}
type flight struct {
	Drones   []drone  `json:"drones"`
	Running  bool     `json:"running"`
	Stopped  bool     `json:"stopped"`
	Fault    string   `json:"fault"`
	Winner   string   `json:"winner"`
	Searched []string `json:"searched"`
	Message  string   `json:"message"`
	elapsed  float64
	hidden   int
}
type action struct {
	Action   string
	Value    string
	Revision string
}
type room struct {
	sync.Mutex
	sea         *seaRoom
	droneStatus *droneStatus
	state       flight
	revision    int
	clients     map[chan []byte]bool
}

func newFlight(n int) flight {
	f := flight{Drones: make([]drone, n), hidden: rand.Intn(6), Searched: []string{}, Message: "Klaar voor de eerste vlucht."}
	cols := int(math.Ceil(math.Sqrt(float64(n))))
	rows := (n + cols - 1) / cols
	for i := range f.Drones {
		f.Drones[i] = drone{ID: i, X: (float64(i%cols) + .5) / float64(cols), Z: (float64(i/cols) + .5) / float64(rows), Battery: 95, Phase: math.Mod(float64(i)*2.4, 2*math.Pi), Mode: "grond"}
	}
	return f
}
func (f *flight) tick(dt float64) {
	if !f.Running {
		return
	}
	previous := int(f.elapsed / 6)
	f.elapsed += dt
	for i := range f.Drones {
		d := &f.Drones[i]
		if d.Mode == "unknown" || (i == 0 && f.Fault == "verdwenen") {
			d.Mode = "unknown"
			continue
		}
		d.Battery = math.Max(0, d.Battery-dt*.04)
		if i == 0 && f.Fault == "batterij" {
			d.Battery = 15
		}
		if f.Stopped || d.Mode == "landing" || d.Mode == "landed" || d.Battery <= 20 || f.Fault == "regen" || f.Fault == "wind" || (i == 0 && f.Fault == "verbinding") {
			d.Altitude = math.Max(0, d.Altitude-.6*dt)
			d.Mode = "landing"
			if d.Altitude == 0 {
				d.Mode = "landed"
			}
		} else {
			d.Mode = "ready"
			d.Altitude = math.Min(3, d.Altitude+dt)
			d.Phase += .55 * dt
		}
	}
	slot := int(f.elapsed / 6)
	if slot > previous && (slot-1)%6 == f.hidden && f.Winner == "" && f.Drones[f.hidden].Mode == "ready" {
		f.Winner = "Vloot vindt de fles in " + string(rune('A'+f.hidden))
		f.Message = f.Winner
	}
}
func (r *room) apply(a action) bool {
	f := &r.state
	switch a.Action {
	case "reset":
		n, err := strconv.Atoi(a.Value)
		if err != nil || (n != 16 && n != 64 && n != 256 && n != 1000) {
			return false
		}
		r.state = newFlight(n)
		r.revision++
	case "stop":
		f.Stopped = true
		f.Message = "Noodstop vergrendeld. Alle bereikbare toestellen landen."
	case "start":
		if f.Stopped {
			return false
		}
		f.Running = true
		f.Message = "Zoek de fles voordat de vloot hem vindt."
	case "fault":
		if !f.Running || f.Stopped {
			return false
		}
		switch a.Value {
		case "wind", "regen", "verbinding", "batterij", "verdwenen":
		default:
			return false
		}
		f.Fault = a.Value
		f.Message = "Storing actief: " + a.Value
		f.tick(0)
	case "search":
		if !f.Running || f.Stopped || f.Winner != "" || len(a.Value) != 1 || a.Value[0] < 'A' || a.Value[0] > 'F' {
			return false
		}
		for _, s := range f.Searched {
			if s == a.Value {
				return true
			}
		}
		f.Searched = append(f.Searched, a.Value)
		f.Message = "Sector " + a.Value + " is leeg."
		if int(a.Value[0]-'A') == f.hidden {
			f.Winner = "Publiek vindt de fles in " + a.Value
			f.Message = f.Winner
		}
	default:
		return false
	}
	return true
}

// Each client keeps at most one pending frame, including on slow connections.
func (r *room) publish() {
	if len(r.clients) == 0 {
		return
	}
	frame, _ := json.Marshal(map[string]any{"revision": strconv.Itoa(r.revision), "clients": len(r.clients), "state": r.state})
	for ch := range r.clients {
		select {
		case <-ch:
		default:
		}
		ch <- frame
	}
}
func (r *room) handler() http.Handler {
	mux := http.NewServeMux()
	sea := r.sea
	if sea == nil {
		sea = newSea(time.Now())
	}
	mux.HandleFunc("/api/sea", sea.serve)
	mux.HandleFunc("GET /api/hardware/telemetry", r.droneStatus.serve)
	mux.HandleFunc("GET /api/room", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"type":"boswacht"}`)
	})
	mux.HandleFunc("POST /api/action", func(w http.ResponseWriter, q *http.Request) {
		if origin := q.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != q.Host {
				http.Error(w, "origin", http.StatusForbidden)
				return
			}
		}
		if strings.Split(q.Header.Get("Content-Type"), ";")[0] != "application/json" {
			http.Error(w, "json", http.StatusUnsupportedMediaType)
			return
		}
		var a action
		body, err := io.ReadAll(http.MaxBytesReader(w, q.Body, 1024))
		if err != nil || json.Unmarshal(body, &a) != nil {
			http.Error(w, "action", http.StatusBadRequest)
			return
		}
		r.Lock()
		defer r.Unlock()
		if a.Revision != strconv.Itoa(r.revision) || !r.apply(a) {
			http.Error(w, "oefening gewijzigd", http.StatusConflict)
			return
		}
		r.publish()
		w.WriteHeader(204)
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, q *http.Request) {
		ch := make(chan []byte, 1)
		r.Lock()
		r.clients[ch] = true
		r.publish()
		r.Unlock()
		defer func() { r.Lock(); delete(r.clients, ch); r.Unlock() }()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		for {
			select {
			case <-q.Context().Done():
				return
			case frame := <-ch:
				if _, err := fmt.Fprintf(w, "data: %s\n\n", frame); err != nil {
					return
				}
				if err := http.NewResponseController(w).Flush(); err != nil {
					return
				}
			}
		}
	})
	mux.HandleFunc("GET /"+babylonPath, serveBabylon)
	mux.Handle("/", http.FileServer(http.FS(assets)))
	return mux
}
func main() {
	addr := flag.String("listen", "0.0.0.0:4175", "HTTP-adres voor de klasdemo en LAN-spelers")
	tello := flag.String("tello-listen", "", "optioneel lokaal UDP-adres voor Tello State")
	source := flag.String("tello-source", "127.0.0.1", "IPv4-adres van de Tello State-zender")
	telloCmd := flag.String("tello-cmd", "", "optioneel commando-adres van een Tello EDU, bv. 192.168.10.1:8889")
	telloArm := flag.Bool("tello-arm", false, "laat opstijgen toe met Tello of DJI (enkel in een afgebakende proefzone)")
	djiToken := flag.String("dji-token", "", "zet de brug voor de DJI-app (MSDK V5) aan met dit geheime token")
	benchMock := flag.Bool("bench-mock", false, "start de tafelproef met een lokale nep-Tello")
	browser := flag.Bool("browser", true, "open Getij in de standaardbrowser na het starten")
	lan := flag.Bool("lan", true, "zoek andere Getij-servers op het lokale netwerk en speel in dezelfde zee")
	flag.Parse()
	if *benchMock && (*tello != "" || *telloCmd != "" || *telloArm || *djiToken != "") {
		log.Fatal("gebruik -bench-mock zonder fysieke hardwareopties")
	}
	r := &room{sea: newSea(time.Now()), state: newFlight(64), clients: make(map[chan []byte]bool)}
	if *tello != "" {
		status, err := listenForDrone(*tello, *source)
		if err != nil {
			log.Fatal(err)
		}
		r.droneStatus = status
	}
	var hw *hardwarePilot
	if *benchMock {
		var closeBench func()
		var err error
		hw, closeBench, err = startBenchMock()
		if err != nil {
			log.Fatal(err)
		}
		defer closeBench()
	}
	if *telloCmd != "" && *djiToken != "" {
		log.Fatal("kies -tello-cmd of -dji-token, niet allebei")
	}
	if *telloCmd != "" {
		var err error
		if hw, err = startHardwarePilot(*telloCmd, *telloArm, r.droneStatus); err != nil {
			log.Fatal(err)
		}
	}
	if *djiToken != "" {
		var err error
		if hw, err = startDJIPilot(*djiToken, *telloArm); err != nil {
			log.Fatal(err)
		}
	}
	go func() {
		last := time.Now()
		for now := range time.NewTicker(150 * time.Millisecond).C {
			r.Lock()
			r.state.tick(math.Min(.5, now.Sub(last).Seconds()))
			last = now
			r.publish()
			r.Unlock()
		}
	}()
	go func() {
		for range time.NewTicker(30 * time.Millisecond).C {
			r.sea.tick()
		}
	}()
	page := localURL(*addr)
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		// Meestal draait Getij al (tweede dubbelklik). Open dan gewoon die.
		if *browser && strings.Contains(err.Error(), "bind") {
			log.Printf("%s is al in gebruik: Getij draait waarschijnlijk al. %s wordt geopend.", *addr, page)
			if openBrowser(page) == nil {
				time.Sleep(3 * time.Second)
				return
			}
		}
		log.Fatal(err)
	}
	var discovery *lanDiscovery
	if *lan {
		discovery, err = startLANDiscovery(listener)
		if err != nil {
			log.Printf("LAN-ontdekking niet beschikbaar; Getij start solo: %v", err)
			discovery = nil
		} else {
			defer discovery.close()
			log.Printf("LAN-ontdekking actief; de oudste server beheert de gedeelde zee")
		}
	}
	log.Printf("Getij op %s · open %s · sluit dit venster om te stoppen", *addr, page)
	if *browser {
		if err := openBrowser(page); err != nil {
			log.Printf("browser openen lukte niet (%v): open %s zelf", err, page)
		}
	}
	server := http.Server{
		Handler:           withLAN(withHardware(r.handler(), hw), discovery),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.Serve(listener))
}
