package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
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
	cfg := tello.DefaultConfig()
	cfg.Armed = armed
	read := func() telemetry.Measurement {
		if status == nil {
			return telemetry.Measurement{Status: "onbekend", Reason: "geen telemetrie-ontvanger (-tello-listen)"}
		}
		return status.snapshot(time.Now())
	}
	h := &hardwarePilot{pilot: tello.NewPilot(cfg, link, read)}
	go func() {
		for now := range time.NewTicker(100 * time.Millisecond).C {
			h.mu.Lock()
			w := h.weather
			h.mu.Unlock()
			h.pilot.Tick(now, w)
		}
	}()
	if armed {
		log.Printf("Tello-piloot GEWAPEND naar %s: test eerst de noodstop op de grond", cmdAddr)
	} else {
		log.Printf("Tello-piloot naar %s (niet gewapend: verbinden, noodstop en landen, geen opstijgen)", cmdAddr)
	}
	return h, nil
}

func (h *hardwarePilot) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if h == nil {
		json.NewEncoder(w).Encode(map[string]string{"mode": "uitgeschakeld"})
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
			json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "status": h.pilot.Status()})
			return
		}
	}
	json.NewEncoder(w).Encode(h.pilot.Status())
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

// withHardware voegt /api/hardware/pilot toe en zorgt dat de gedeelde noodstop uit de
// browser (zee of kaart) ook de echte drone stopt. De bestaande routes blijven ongewijzigd.
func withHardware(next http.Handler, h *hardwarePilot) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/hardware/pilot" {
			h.serve(w, r)
			return
		}
		if h != nil && r.Method == http.MethodPost && (r.URL.Path == "/api/sea" || r.URL.Path == "/api/action") && sameOrigin(r) {
			body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
			if err == nil {
				var c struct{ Action string }
				// encoding/json negeert hoofdletters: "action" en "Action" werken allebei.
				if json.Unmarshal(body, &c) == nil && c.Action == "stop" {
					h.pilot.Kill()
				}
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		next.ServeHTTP(w, r)
	})
}
