package main

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"boswacht/internal/telemetry"
	"boswacht/internal/tello"
)

// hardwarePilot koppelt de Tello-piloot aan HTTP. Enkel actief met -tello-cmd.
type hardwarePilot struct {
	pilot   *tello.Pilot
	dji     *djiBridge // enkel met -dji-token
	mock    bool
	mu      sync.Mutex
	weather tello.Weather
}

type pilotCommand struct {
	Action  string  `json:"action"`
	RC      string  `json:"rc,omitempty"`
	WindMps float64 `json:"wind_mps,omitempty"`
	Raining bool    `json:"raining,omitempty"`
}

func startHardwarePilot(cmdAddr string, armed bool, status *droneStatus) (*hardwarePilot, error) {
	link, err := tello.Dial("", cmdAddr)
	if err != nil {
		return nil, err
	}
	return newHardwarePilot(link, cmdAddr, armed, status), nil
}

// newHardwarePilot werkt met elke verbinding: een Tello over UDP of de DJI-app via de brug.
func newHardwarePilot(link tello.Link, name string, armed bool, status *droneStatus) *hardwarePilot {
	read := func() telemetry.Measurement {
		if status == nil {
			return telemetry.Measurement{Status: "onbekend", Reason: "geen telemetrie-ontvanger (-tello-listen)"}
		}
		return status.snapshot(time.Now())
	}
	return runHardwarePilot(link, name, armed, read, nil)
}

func runHardwarePilot(link tello.Link, name string, armed bool, read func() telemetry.Measurement, done <-chan struct{}) *hardwarePilot {
	cfg := tello.DefaultConfig()
	cfg.Armed = armed
	h := &hardwarePilot{pilot: tello.NewPilot(cfg, link, read)}
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case now := <-ticker.C:
				h.mu.Lock()
				w := h.weather
				h.mu.Unlock()
				h.pilot.Tick(now, w)
			}
		}
	}()
	if armed {
		log.Printf("Piloot GEWAPEND naar %s: test eerst de noodstop op de grond", name)
	} else {
		log.Printf("Piloot naar %s (niet gewapend: verbinden, noodstop en landen, geen opstijgen)", name)
	}
	return h
}

func (h *hardwarePilot) status() any {
	return struct {
		tello.Status
		Mock bool `json:"mock,omitempty"`
	}{Status: h.pilot.Status(), Mock: h.mock}
}

func (h *hardwarePilot) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if h == nil {
		json.NewEncoder(w).Encode(map[string]string{"mode": "uitgeschakeld"})
		return
	}
	if !localHardwareRequest(r) {
		http.Error(w, "hardwarebediening is alleen lokaal beschikbaar", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPost {
		if !sameOrigin(r) {
			http.Error(w, "herkomst", http.StatusForbidden)
			return
		}
		var c pilotCommand
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&c) != nil {
			http.Error(w, "opdracht", http.StatusBadRequest)
			return
		}
		if err := h.do(c, time.Now()); err != nil {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "status": h.status()})
			return
		}
	}
	json.NewEncoder(w).Encode(h.status())
}

func (h *hardwarePilot) do(c pilotCommand, now time.Time) error {
	h.mu.Lock()
	weather := h.weather
	h.mu.Unlock()
	switch c.Action {
	case "connect":
		return h.pilot.Connect()
	case "test-kill":
		return h.pilot.TestKill()
	case "takeoff":
		return h.pilot.Takeoff(now, weather)
	case "land":
		h.pilot.Land()
	case "kill", "stop":
		h.pilot.Kill()
	case "heartbeat":
		h.pilot.Heartbeat(now)
	case "rc":
		v, err := tello.ParseRC(c.RC)
		if err != nil {
			return err
		}
		return h.pilot.RC(now, v[0], v[1], v[2], v[3])
	case "weather":
		// De Tello meet geen wind of regen: de vluchtleider vult dat in (windmeter, kijken).
		if c.WindMps < 0 || c.WindMps > 60 {
			return errBadCommand
		}
		h.mu.Lock()
		h.weather = tello.Weather{WindMps: c.WindMps, Raining: c.Raining}
		h.mu.Unlock()
	default:
		return errBadCommand
	}
	return nil
}

type commandError string

func (e commandError) Error() string { return string(e) }

const errBadCommand = commandError("onbekende of ongeldige opdracht")

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host {
			return false
		}
	}
	return strings.Split(r.Header.Get("Content-Type"), ";")[0] == "application/json"
}

func localHardwareRequest(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(peer)
	if err != nil || !ip.Unmap().IsLoopback() {
		return false
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err = netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && ip.Unmap().IsLoopback()
}

// De klasdemo behoudt haar eigen noodstop. De fysieke proef heeft een
// aparte route die alleen vanaf de servercomputer bereikbaar is.
func withHardware(next http.Handler, h *hardwarePilot) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/hardware/pilot" {
			h.serve(w, r)
			return
		}
		// De DJI-app belt vanaf de telefoon in het lokale netwerk binnen: daarom een token
		// in plaats van de lokale-schermcontrole.
		if strings.HasPrefix(r.URL.Path, "/api/hardware/dji/") {
			if h == nil || h.dji == nil {
				http.NotFound(w, r)
				return
			}
			h.dji.serve(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
