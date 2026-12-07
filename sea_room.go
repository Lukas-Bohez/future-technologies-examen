package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// De server bewaart één piloot en één golfklok. Elke laptop tekent zelf de zwerm.
type seaState struct {
	Mode            string
	N               int
	T, X, Y, Z, Gap float64
	Warning         bool
	Fault           string
	Revision        uint64
}
type seaCommand struct {
	Action, Client string
	Fault          string
	N, X, Y, Z     int
	Revision       uint64
}
type seaRoom struct {
	sync.Mutex
	state           seaState
	pilot           string
	input           seaCommand
	last, heartbeat time.Time
}

func newSea(now time.Time) *seaRoom {
	return &seaRoom{state: seaState{Mode: "dek", N: 64, Y: .8, Gap: .8}, last: now}
}
func seaWave(x, z, t float64) float64 {
	u := 2 * math.Floor(x/2+.5)
	v := 2 * math.Floor(z/2+.5)
	return math.Floor((1.6*math.Sin(.11*u+.16*v-t*1.1)+.65*math.Sin(.24*u-.08*v-t*.7))*5+.5) / 5
}

// Hoogste watertegel onder het volledige toestel plus de halve romphoogte.
func seaFloor(x, z, t float64) float64 {
	return .24 + math.Max(math.Max(seaWave(x-.85, z-.86, t), seaWave(x+.85, z-.86, t)),
		math.Max(seaWave(x-.85, z+.86, t), seaWave(x+.85, z+.86, t)))
}
func (s *seaRoom) advance(now time.Time) {
	elapsed := now.Sub(s.last).Seconds()
	s.last = now
	f := &s.state
	if f.Mode == "vlucht" && now.Sub(s.heartbeat) >= 2*time.Second {
		f.Mode = "terugkeer"
		f.Fault = "verbinding"
		s.input = seaCommand{}
	}
	if f.Mode != "vlucht" && f.Mode != "dek" && f.Mode != "terugkeer" {
		return
	}
	for elapsed > 0 {
		// Beperk inhalen na een slapende server en gebruik kleine simulatiestappen.
		elapsed = math.Min(.5, elapsed)
		dt := math.Min(.05, elapsed)
		elapsed -= dt
		f.T += dt
		if f.Mode == "dek" {
			f.Y = seaWave(0, 0, f.T) + .8
			continue
		}
		if f.Mode == "terugkeer" {
			distance := math.Hypot(f.X, f.Z)
			if distance <= 5*dt {
				f.X, f.Z = 0, 0
				deck := seaWave(0, 0, f.T) + .8
				f.Y = math.Max(deck, f.Y-.8*dt)
				f.Gap = math.Max(0, f.Y-seaFloor(0, 0, f.T))
				f.Warning = false
				if f.Y == deck {
					f.Mode = "geland"
					return
				}
				continue
			}
			s.input = seaCommand{}
			f.X -= f.X / distance * 5 * dt
			f.Z -= f.Z / distance * 5 * dt
		}
		dx, dz := float64(s.input.X), float64(s.input.Z)
		norm := math.Max(1, math.Hypot(dx, dz))
		f.X = math.Max(-24, math.Min(24, f.X+dx/norm*7*dt))
		f.Z = math.Max(-24, math.Min(24, f.Z+dz/norm*7*dt))
		water := seaFloor(f.X, f.Z, f.T)
		requested := math.Min(18, f.Y+float64(s.input.Y)*4*dt)
		f.Warning = requested-water < 1.85
		f.Y = math.Max(requested, water+1.2)
		f.Gap = f.Y - water
	}
}

func (s *seaRoom) tick() {
	s.Lock()
	defer s.Unlock()
	s.advance(time.Now())
}
func (s *seaRoom) apply(c seaCommand, now time.Time) bool {
	f := &s.state
	if len(c.Client) < 8 || len(c.Client) > 64 {
		return false
	}
	// Een noodstop telt ook vanaf een scherm dat achterloopt. Verhoog de
	// revisie zodat een eerder verstuurde reset de stop niet meteen opheft.
	if c.Action == "stop" {
		if f.Mode != "stil" {
			f.Mode = "stil"
			f.Revision++
			s.input = seaCommand{}
		}
		return true
	}
	if c.Revision != f.Revision {
		return false
	}
	switch c.Action {
	case "reset":
		if c.N != 64 && c.N != 256 && c.N != 1000 {
			return false
		}
		s.state = seaState{Mode: "dek", N: c.N, Y: .8, Gap: .8, Revision: f.Revision + 1}
		s.input = seaCommand{}
		s.pilot = ""
	case "start":
		if f.Mode != "dek" {
			return false
		}
		f.Mode = "vlucht"
		f.Y = 4
		f.Gap = 4 - seaFloor(f.X, f.Z, f.T)
		s.pilot = c.Client
		s.heartbeat = now
	case "input":
		if f.Mode != "vlucht" || s.pilot != c.Client || c.X < -1 || c.X > 1 || c.Y < -1 || c.Y > 1 || c.Z < -1 || c.Z > 1 {
			return false
		}
		s.input = c
		s.heartbeat = now
	case "fault":
		if f.Mode != "vlucht" {
			return false
		}
		switch c.Fault {
		case "wind", "regen", "batterij":
			f.Mode = "terugkeer"
		case "telemetrie":
			f.Mode = "onbekend"
		default:
			return false
		}
		f.Fault = c.Fault
		s.input = seaCommand{}
	default:
		return false
	}
	return true
}
func (s *seaRoom) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var c seaCommand
	if r.Method == http.MethodPost {
		u, err := url.Parse(r.Header.Get("Origin"))
		if err != nil || (r.Header.Get("Origin") != "" && u.Host != r.Host) || strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
			http.Error(w, "herkomst", 403)
			return
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&c) != nil {
			http.Error(w, "opdracht", 400)
			return
		}
	} else if r.Method != http.MethodGet {
		http.Error(w, "methode", 405)
		return
	}
	s.Lock()
	defer s.Unlock()
	now := time.Now()
	s.advance(now)
	if r.Method == http.MethodPost && !s.apply(c, now) {
		http.Error(w, "vlucht gewijzigd", 409)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.state)
}
