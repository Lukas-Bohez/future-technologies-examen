package main

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const seaMaxPilots = 8

type seaPose struct {
	Mode             string
	X, Y, Z, Gap     float64
	Pitch, Roll, Yaw float64
	Warning          bool
	Intervening      bool
	AlertIn          float64
	Fault            string
}

type seaPlayer struct {
	seaPose
	Slot         int
	HomeX, HomeZ float64
}

type seaState struct {
	seaPlayer
	N        int
	T        float64
	Revision uint64
	Peers    []seaPlayer
	Found    []string
	CanReset bool
}

type seaCommand struct {
	Action, Client string
	Fault, Target  string
	N              int
	X, Y, Z, Yaw   float64
	Revision       uint64
}

type seaTarget struct {
	ID   string
	X, Z float64
}

var seaTargets = func() []seaTarget {
	data, err := assets.ReadFile("src/rescue-targets.json")
	if err != nil {
		log.Panic(err)
	}
	var targets []seaTarget
	if err := json.Unmarshal(data, &targets); err != nil {
		log.Panic(err)
	}
	return targets
}()

type seaPilot struct {
	seaPlayer
	input               seaCommand
	vx, vy, vz          float64
	heartbeat, lastSeen time.Time
}

// Alle piloten delen de golfklok, de missie en de noodstop.
type seaRoom struct {
	sync.Mutex
	pilots   map[string]*seaPilot
	found    map[string]bool
	n        int
	t        float64
	revision uint64
	stopped  bool
	last     time.Time
}

func newSea(now time.Time) *seaRoom {
	return &seaRoom{pilots: make(map[string]*seaPilot), found: make(map[string]bool), n: 64, last: now}
}

func seaWave(x, z, t float64) float64 {
	u := 2 * math.Floor(x/2+.5)
	v := 2 * math.Floor(z/2+.5)
	return math.Floor((1.6*math.Sin(.11*u+.16*v-t*1.1)+.65*math.Sin(.24*u-.08*v-t*.7))*5+.5) / 5
}

func seaSurface(x, z, t float64) float64 {
	shore := 14 + 2*math.Floor(math.Abs(x)/8)
	if x < 0 {
		shore += 2
	}
	switch inland := z - shore; {
	case inland < 0:
		return seaWave(x, z, t)
	case inland < 4:
		return 2.4
	case inland < 10:
		return 3.2
	default:
		return 4.4
	}
}

// Hoogste tegel onder de omhullende straal plus de afstand tot de romp.
func seaFloor(x, z, t, pitch, roll float64) float64 {
	const radius = 1.24
	crest := math.Inf(-1)
	for u := math.Floor((x-radius)/2 + .5); u <= math.Floor((x+radius)/2+.5); u++ {
		for v := math.Floor((z-radius)/2 + .5); v <= math.Floor((z+radius)/2+.5); v++ {
			crest = math.Max(crest, seaSurface(u*2, v*2, t))
		}
	}
	return crest + .24 + .86*(math.Abs(math.Sin(pitch))+math.Abs(math.Sin(roll)))
}

func (p *seaPilot) active() bool {
	return p.Mode == "vlucht" || p.Mode == "terugkeer"
}

// Volg het snelheidstraject en bereken ook de golfhoogte van die toekomstige positie.
func (p *seaPilot) clearanceForecast(t float64) float64 {
	for step := 1; step <= 12; step++ {
		seconds := float64(step) * .125
		x := math.Max(-24, math.Min(24, p.X+p.vx*seconds))
		z := math.Max(-24, math.Min(24, p.Z+p.vz*seconds))
		y := math.Min(18, p.Y+p.vy*seconds)
		if y-seaFloor(x, z, t+seconds, p.Pitch, p.Roll) < 1.2 {
			return seconds
		}
	}
	return 0
}

func (p *seaPilot) advance(dt, t float64) {
	if p.Mode == "geland" {
		p.Y = seaWave(p.HomeX, p.HomeZ, t) + .8
		return
	}
	if !p.active() {
		return
	}
	if p.Mode == "terugkeer" {
		p.AlertIn, p.Intervening = 0, false
		p.Pitch, p.Roll = 0, 0
		p.vx, p.vy, p.vz = 0, 0, 0
		dx, dz := p.HomeX-p.X, p.HomeZ-p.Z
		distance := math.Hypot(dx, dz)
		if distance <= 5*dt {
			p.X, p.Z = p.HomeX, p.HomeZ
			deck := seaWave(p.X, p.Z, t) + .8
			p.Y = math.Max(deck, p.Y-.8*dt)
			p.Gap = math.Max(0, p.Y-seaFloor(p.X, p.Z, t, 0, 0))
			p.Warning = false
			if p.Y == deck {
				p.Mode = "geland"
			}
			return
		}
		p.X += dx / distance * 5 * dt
		p.Z += dz / distance * 5 * dt
	}
	dx, dz := p.input.X, p.input.Z
	norm := math.Max(1, math.Hypot(dx, dz))
	side, forward := dx/norm, dz/norm
	p.Yaw = math.Mod(p.Yaw+p.input.Yaw*dt*1.6, 2*math.Pi)
	sin, cos := math.Sincos(p.Yaw)
	weight := 1 - math.Exp(-4*dt)
	p.Pitch += (forward*.35 - p.Pitch) * weight
	p.Roll += (-side*.35 - p.Roll) * weight
	p.vx += ((side*cos+forward*sin)*7 - p.vx) * weight
	p.vz += ((forward*cos-side*sin)*7 - p.vz) * weight
	p.vy += (p.input.Y*4 - p.vy) * weight
	p.X = math.Max(-24, math.Min(24, p.X+p.vx*dt))
	p.Z = math.Max(-24, math.Min(24, p.Z+p.vz*dt))
	floor := seaFloor(p.X, p.Z, t, p.Pitch, p.Roll)
	requested := math.Min(18, p.Y+p.vy*dt)
	p.Warning = requested-floor < 1.85
	p.Intervening = requested < floor+1.2
	p.Y = math.Max(requested, floor+1.2)
	p.Gap = p.Y - floor
	if p.Mode == "vlucht" && !p.Intervening {
		p.AlertIn = p.clearanceForecast(t)
	} else {
		p.AlertIn = 0
	}
}

func (s *seaRoom) advance(now time.Time) {
	elapsed := math.Min(.5, now.Sub(s.last).Seconds())
	s.last = now
	if s.stopped {
		return
	}
	for client, pilot := range s.pilots {
		if pilot.Mode == "vlucht" && now.Sub(pilot.heartbeat) >= 2*time.Second {
			pilot.Mode, pilot.Fault = "terugkeer", "verbinding"
			pilot.input = seaCommand{}
		}
		if !pilot.active() && now.Sub(pilot.lastSeen) > 30*time.Second {
			delete(s.pilots, client)
		}
	}
	for elapsed > 0 {
		dt := math.Min(.05, elapsed)
		elapsed -= dt
		s.t += dt
		for _, pilot := range s.pilots {
			pilot.advance(dt, s.t)
		}
	}
}

func (s *seaRoom) tick() {
	s.Lock()
	defer s.Unlock()
	s.advance(time.Now())
}

func (s *seaRoom) canReset() bool {
	if s.stopped {
		return true
	}
	for _, pilot := range s.pilots {
		if pilot.active() {
			return false
		}
	}
	return true
}

func (s *seaRoom) takeoff(client string, now time.Time) bool {
	if s.pilots[client] != nil || len(s.pilots) >= seaMaxPilots {
		return false
	}
	var used [seaMaxPilots]bool
	for _, pilot := range s.pilots {
		used[pilot.Slot] = true
	}
	slot := 0
	for used[slot] {
		slot++
	}
	var x, z float64
	if slot != 0 {
		angle := 2 * math.Pi * float64(slot-1) / (seaMaxPilots - 1)
		x, z = 7*math.Sin(angle), 7*math.Cos(angle)
	}
	s.pilots[client] = &seaPilot{
		seaPlayer: seaPlayer{
			seaPose: seaPose{Mode: "vlucht", X: x, Y: 4, Z: z, Gap: 4 - seaFloor(x, z, s.t, 0, 0)},
			Slot:    slot,
			HomeX:   x,
			HomeZ:   z,
		},
		heartbeat: now,
		lastSeen:  now,
	}
	return true
}

func canPhotograph(p seaPose, target seaTarget) bool {
	dx, dz := target.X-p.X, target.Z-p.Z
	distance := math.Hypot(dx, dz)
	return distance >= 2 && distance <= 19 &&
		(dx*math.Sin(p.Yaw)+dz*math.Cos(p.Yaw))/distance >= math.Cos(math.Pi/8)
}

func (s *seaRoom) apply(c seaCommand, now time.Time) bool {
	if len(c.Client) < 8 || len(c.Client) > 64 {
		return false
	}
	// Een noodstop telt ook vanaf een scherm dat achterloopt.
	if c.Action == "stop" {
		if !s.stopped {
			s.stopped = true
			s.revision++
			for _, pilot := range s.pilots {
				pilot.Mode = "stil"
				pilot.input = seaCommand{}
			}
		}
		return true
	}
	if c.Revision != s.revision {
		return false
	}
	switch c.Action {
	case "reset":
		if (c.N != 64 && c.N != 256 && c.N != 1000) || !s.canReset() {
			return false
		}
		s.n, s.t, s.stopped = c.N, 0, false
		s.revision++
		s.last = now
		clear(s.pilots)
		clear(s.found)
		return true
	case "start":
		return !s.stopped && s.takeoff(c.Client, now)
	}
	pilot := s.pilots[c.Client]
	if s.stopped || pilot == nil || pilot.Mode != "vlucht" {
		return false
	}
	switch c.Action {
	case "input":
		if math.Abs(c.X) > 1 || math.Abs(c.Y) > 1 || math.Abs(c.Z) > 1 || math.Abs(c.Yaw) > 1 {
			return false
		}
		pilot.input = c
		pilot.heartbeat = now
	case "fault":
		switch c.Fault {
		case "wind", "regen", "batterij":
			pilot.Mode = "terugkeer"
		case "telemetrie":
			pilot.Mode = "onbekend"
		default:
			return false
		}
		pilot.Fault = c.Fault
		pilot.input = seaCommand{}
	case "photo":
		for _, target := range seaTargets {
			if target.ID == c.Target && !s.found[target.ID] && canPhotograph(pilot.seaPose, target) {
				s.found[target.ID] = true
				return true
			}
		}
		return false
	default:
		return false
	}
	return true
}

func (s *seaRoom) frame(client string, now time.Time) seaState {
	f := seaState{
		seaPlayer: seaPlayer{seaPose: seaPose{Mode: "dek", Y: seaWave(0, 0, s.t) + .8, Gap: .8}},
		N:         s.n,
		T:         s.t,
		Revision:  s.revision,
		Peers:     make([]seaPlayer, 0, len(s.pilots)),
		Found:     make([]string, 0, len(s.found)),
		CanReset:  s.canReset(),
	}
	if s.stopped {
		f.Mode = "stil"
	}
	for id, pilot := range s.pilots {
		if id == client {
			pilot.lastSeen = now
			f.seaPlayer = pilot.seaPlayer
		} else {
			f.Peers = append(f.Peers, pilot.seaPlayer)
		}
	}
	for _, target := range seaTargets {
		if s.found[target.ID] {
			f.Found = append(f.Found, target.ID)
		}
	}
	return f
}

func (s *seaRoom) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var c seaCommand
	client := r.Header.Get("X-Getij-Client")
	if r.Method == http.MethodPost {
		u, err := url.Parse(r.Header.Get("Origin"))
		if err != nil || (r.Header.Get("Origin") != "" && u.Host != r.Host) || strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
			http.Error(w, "herkomst", http.StatusForbidden)
			return
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&c) != nil {
			http.Error(w, "opdracht", http.StatusBadRequest)
			return
		}
		client = c.Client
	} else if r.Method != http.MethodGet {
		http.Error(w, "methode", http.StatusMethodNotAllowed)
		return
	}
	s.Lock()
	defer s.Unlock()
	now := time.Now()
	s.advance(now)
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodPost && !s.apply(c, now) {
		w.WriteHeader(http.StatusConflict)
	}
	json.NewEncoder(w).Encode(s.frame(client, now))
}
