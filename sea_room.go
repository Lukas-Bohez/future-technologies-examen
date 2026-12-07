package main

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
)

const seaMaxPilots = 8
const seaDeckRadius = 7

// Spelgrenzen voor de vrije hoogte, in meter: de begrenzer houdt de drone
// minstens seaBegrenzer boven water en grond, onder seaWaarschuwing waarschuwt
// het scherm. Dezelfde waarden gelden in de browser en de golfwacht; de bron
// is src/zee-grenzen.json (zie zee_grenzen_test.go).
const (
	seaBegrenzer    = 1.2
	seaWaarschuwing = 1.85
)

type seaPose struct {
	Mode             string
	Realm            string
	X, Y, Z, Gap     float64
	Pitch, Roll, Yaw float64
	Warning          bool
	Intervening      bool
	Assisted         bool
	RadioLimit       bool
	TrafficLimit     bool
	AlertIn          float64
	Fault            string
	Ontwijkt         string // "ballon" of "meeuwen" als de stuurhulp uitwijkt
	Stil             bool   // de piloot zette het piepen uit (ook op de golfwacht-module)
	// Golfvoorspelling voor de golfwacht (hardware/), enkel in de vlucht:
	// Kam: vrije hoogte boven de hoogst mogelijke golf.
	// Voorspeld: kleinste vrije hoogte in de komende 3 s als de drone blijft hangen.
	// TotKam: seconden tot dat moment. Zie docs/golfberekening.md.
	Kam, Voorspeld, TotKam float64
	// Nabij: afstand tot grond, boom of rotswand in elke richting (parkeersensor).
	Nabij float64
}

type seaPlayer struct {
	seaPose
	Training     seaTraining
	Slot         int
	Ring         int
	Course       int
	Pattern      int
	HomeX, HomeZ float64
	VX, VY, VZ   float64
}

type seaState struct {
	seaPlayer
	N              int
	Seed           uint32
	RadioX         float64
	RadioZ         float64
	LandRadioX     float64
	LandRadioZ     float64
	Targets        []seaTarget
	Rings          []seaObjectiveRing
	RingsCollected int
	T              float64
	Revision       uint64
	Peers          []seaPlayer
	Found          []int
	Round          int
	Rescued        int
	RoundAt        float64
	CanReset       bool
	CanResume      bool
	Search         *seaSearch
	Weather        seaWeather
	Reden          string // waarom de zee stilstaat
	// Golfwacht: dek (slot) dat de golfwacht-module volgt, -1 = automatisch, -2 = uit.
	Golfwacht int
}

type seaCommand struct {
	Action, Client string
	Training       string
	Fault, Reden   string
	Target, Round  int
	TargetSerial   uint32
	N              int
	X, Y, Z, Yaw   float64
	Aspect         float64
	Revision       uint64
	Boost          bool
	Stil           bool // bij input: de piloot zette het piepen uit
}

type seaPilot struct {
	seaPlayer
	input               seaCommand
	vx, vy, vz          float64
	radios              *seaRadios
	courseNext          float64
	turnRemaining       float64
	modeBeforeStop      string
	arenaAlertUntil     float64
	forestTraining      seaTraining
	caveTraining        seaTraining
	heartbeat, lastSeen time.Time
	// Nabij van de laatste tik (sea_nabij.go), gedeeld door alle schermen.
	nabijAfstand, nabijT float64
	nabijKlaar           bool
}

// Alle piloten delen de golfklok, de missie en de noodstop.
type seaRoom struct {
	sync.Mutex
	seed            uint32
	pilots          map[string]*seaPilot
	found           map[int]bool
	people          []seaTarget
	rings           []seaObjectiveRing
	ringsCollected  int
	objectiveSerial uint32
	round           int
	rescued         int
	roundAt         float64
	n               int
	t               float64
	revision        uint64
	stopped         bool
	stopFromModule  bool
	reden           string
	golfwacht       int // dek dat de golfwacht-module volgt, -1 = automatisch
	last            time.Time
	search          seaSearch
	weather         seaWeather
}

// redenTekst houdt een meegestuurde reden kort en leesbaar: enkel drukbare
// tekens, hoogstens 80.
func redenTekst(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if n == 80 {
			break
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
			n++
		}
	}
	if b.Len() == 0 {
		return "noodstop op een scherm (knop of spatiebalk)"
	}
	return b.String()
}

func newSea(now time.Time) *seaRoom {
	s := &seaRoom{seed: defaultWorldSeed,
		pilots: make(map[string]*seaPilot), found: make(map[int]bool), n: 6, last: now, round: 1, golfwacht: -1}
	s.resetObjectives()
	return s
}

// Zo ver kijkt de golfvoorspelling vooruit, in seconden.
const seaVooruit = 3.0
const seaHullRadius = 1.24
const seaBoostSpeed = 18.0

// Hoogste tegel onder de omhullende straal plus de afstand tot de romp.
func seaFloor(x, y, z, t, pitch, roll float64, people []seaTarget, weather seaWeather, seed ...uint32) float64 {
	land := seaCoast.landFloor(x, y, z, seaHullRadius, seed...)
	return seaFloorAtTime(x, z, t, land, people, weather) + .24 + .86*(math.Abs(math.Sin(pitch))+math.Abs(math.Sin(roll)))
}

func seaFloorAtTime(x, z, t, land float64, people []seaTarget, weather seaWeather) float64 {
	crest := math.Max(land, seaCoast.personFloor(x, z, t, people, weather))
	for u := math.Floor((x-seaHullRadius)/2 + .5); u <= math.Floor((x+seaHullRadius)/2+.5); u++ {
		for v := math.Floor((z-seaHullRadius)/2 + .5); v <= math.Floor((z+seaHullRadius)/2+.5); v++ {
			crest = math.Max(crest, weather.wave(u*2, v*2, t))
		}
	}
	return crest
}

func (p *seaPilot) active() bool {
	return p.Mode == "vlucht" || p.Mode == "terugkeer"
}

func (p *seaPilot) snapshot(t float64, seed ...uint32) seaPlayer {
	pose := p.seaPlayer
	pose.VX, pose.VY, pose.VZ = p.vx, p.vy, p.vz
	if p.Mode == "vlucht" {
		// Eén keer per tik van de spelklok: alle schermen delen de uitkomst.
		if !p.nabijKlaar || p.nabijT != t {
			p.nabijAfstand, p.nabijT, p.nabijKlaar = p.nabij(t, seed...), t, true
		}
		pose.Nabij = p.nabijAfstand
	}
	return pose
}

func (p *seaPilot) limitFlight(x, z float64) (float64, float64, bool) {
	if p.radios != nil {
		return p.radios.limitFlight(x, z)
	}
	return seaCoast.limitFlight(x, z)
}

// Volg het snelheidstraject en bereken ook de golfhoogte van die toekomstige positie.
func (p *seaPilot) clearanceForecast(t float64, people []seaTarget, weather seaWeather, seed ...uint32) float64 {
	for step := 1; step <= 12; step++ {
		seconds := float64(step) * .125
		x, z, _ := p.limitFlight(p.X+p.vx*seconds, p.Z+p.vz*seconds)
		y := math.Min(seaCoast.Ceiling, p.Y+p.vy*seconds)
		if y-seaFloor(x, p.Y, z, t+seconds, p.Pitch, p.Roll, people, weather, seed...) < seaBegrenzer || seaCoast.blocked(x, y, z, seed...) {
			return seconds
		}
	}
	return 0
}

// voorspelGolf rekent met dezelfde sinussen als de golven zelf vooruit: hoe
// laag komt de volgende golftop onder de drone als ze blijft hangen, en wanneer?
// Anders dan AlertIn volgt dit niet de snelheid: het is wat de golfwacht nodig
// heeft om vroeg genoeg te piepen.
func (p *seaPilot) voorspelGolf(t float64, people []seaTarget, weather seaWeather, seed ...uint32) {
	romp := .24 + .86*(math.Abs(math.Sin(p.Pitch))+math.Abs(math.Sin(p.Roll)))
	land := seaCoast.landFloor(p.X, p.Y, p.Z, seaHullRadius, seed...)
	p.Voorspeld, p.TotKam = p.Gap, 0
	for i := 1; i <= int(seaVooruit*10); i++ {
		tau := float64(i) / 10
		if g := p.Y - seaFloorAtTime(p.X, p.Z, t+tau, land, people, weather) - romp; g < p.Voorspeld-1e-9 {
			p.Voorspeld, p.TotKam = g, tau
		}
	}
	// Boven land of bij de kust kan de grond hoger liggen dan de hoogste golf.
	p.Kam = math.Min(p.Y-(weather.maxCrest(t)+romp), p.Voorspeld)
}

func (p *seaPilot) assistForest(weight float64, seed ...uint32) {
	p.Assisted = false
	if p.Ring < len(seaCoast.Rings) {
		ring := seaCoast.ringForCourse(p.Ring, p.Pattern)
		distance := ring.Z - p.Z
		if p.vz > .7 && distance > 0 && distance < 11 && math.Abs(ring.X-p.X) < 6 && math.Abs(ring.Y-p.Y) < 5 {
			if p.input.X == 0 {
				p.vx += math.Max(-2.5, math.Min(2.5, (ring.X-p.X)*.8)) * weight
			}
			if p.input.Y == 0 {
				p.vy += math.Max(-3, math.Min(3, (ring.Y-p.Y)*.85)) * weight
			}
			p.Assisted = true
		}
	}
	if math.Hypot(p.vx, p.vz) < .5 {
		return
	}
	forwardX, forwardZ := p.X+p.vx*.65, p.Z+p.vz*.65
	if seaCoast.blocked(forwardX, p.Y, forwardZ, seed...) {
		p.vx *= .55
		p.vz *= .55
		if p.input.X == 0 && p.Ring < len(seaCoast.Rings) {
			ring := seaCoast.ringForCourse(p.Ring, p.Pattern)
			side := math.Max(-2, math.Min(2, ring.X-p.X))
			if !seaCoast.blocked(p.X+side, p.Y, forwardZ, seed...) {
				p.vx += side * weight
			}
		}
		p.Assisted = true
	}
}

func (p *seaPilot) advance(dt, t float64, people []seaTarget, weather seaWeather, seed ...uint32) {
	if p.Realm == moonRealm {
		if p.active() {
			p.advanceMoon(dt, t)
		}
		return
	}
	if p.courseNext > 0 && t >= p.courseNext {
		p.Course++
		p.Ring, p.courseNext = 0, 0
		pattern := 2 + rand.IntN(15)
		if pattern == p.Pattern {
			pattern = 2 + (pattern-1)%15
		}
		p.Pattern = pattern
	}
	if p.Mode == "geland" {
		p.Y = weather.wave(p.HomeX, p.HomeZ, t) + .8
		return
	}
	if !p.active() {
		return
	}
	if p.Mode == "terugkeer" {
		p.turnRemaining = 0
		p.returnToDeck(dt, t, people, weather, seed...)
		return
	}
	dx, dz := p.input.X, p.input.Z
	turnDelta := p.input.Yaw * dt * 1.6
	if p.input.Yaw != 0 {
		p.turnRemaining = 0
	} else if p.turnRemaining > 0 {
		turnDelta = math.Min(p.turnRemaining, dt*1.6)
		p.turnRemaining -= turnDelta
		dx, dz = 0, 0
	}
	norm := math.Max(1, math.Hypot(dx, dz))
	side, forward := dx/norm, dz/norm
	p.Yaw = math.Mod(p.Yaw+turnDelta, 2*math.Pi)
	sin, cos := math.Sincos(p.Yaw)
	weight := 1 - math.Exp(-4*dt)
	p.Pitch += (forward*.35 - p.Pitch) * weight
	p.Roll += (-side*.35 - p.Roll) * weight
	speed := 7.0
	if p.input.Boost {
		speed = seaBoostSpeed
	}
	p.vx += ((side*cos+forward*sin)*speed - p.vx) * weight
	p.vz += ((forward*cos-side*sin)*speed - p.vz) * weight
	p.vy += (p.input.Y*4 - p.vy) * weight
	previous := p.seaPose
	p.assistForest(weight, seed...)
	// Ballonnen en meeuwen: de stuurhulp wijkt zelf uit, daarna gelden de hoogtegrenzen nog.
	if p.Ontwijkt = p.avoidHazards(t, weight, seed...); p.Ontwijkt != "" {
		p.Assisted = true
	}
	p.X, p.Z, p.RadioLimit = p.limitFlight(p.X+p.vx*dt, p.Z+p.vz*dt)
	if p.RadioLimit {
		p.vx, p.vz = 0, 0
	}
	requested := math.Min(seaCoast.Ceiling, p.Y+p.vy*dt)
	if seaCoast.blocked(p.X, requested, p.Z, seed...) {
		if !seaCoast.blocked(p.X, previous.Y, p.Z, seed...) {
			requested, p.vy = previous.Y, 0
		} else {
			p.X, p.Z, p.vx, p.vz = previous.X, previous.Z, 0, 0
			if seaCoast.blocked(p.X, requested, p.Z, seed...) {
				requested, p.vy = previous.Y, 0
			}
		}
		p.Assisted = true
	}
	floor := seaFloor(p.X, previous.Y, p.Z, t, p.Pitch, p.Roll, people, weather, seed...)
	p.keepClearance(requested, floor)
	if !p.Intervening {
		p.AlertIn = p.clearanceForecast(t, people, weather, seed...)
	} else {
		p.AlertIn = 0
	}
	p.voorspelGolf(t, people, weather, seed...)
	if p.Ring < len(seaCoast.Rings) && seaCoast.ringForCourse(p.Ring, p.Pattern).crossed(previous, p.seaPose) {
		p.Ring++
		if p.Ring == len(seaCoast.Rings) {
			p.courseNext = t + 3
		}
	}
}

func (p *seaPilot) keepClearance(requested, floor float64) {
	p.Warning = requested-floor < seaWaarschuwing
	p.Intervening = requested < floor+seaBegrenzer
	p.Y = math.Max(requested, floor+seaBegrenzer)
	p.Gap = p.Y - floor
	if p.Intervening && p.vy < 0 {
		p.vy = 0
	}
}

func (p *seaPilot) returnToDeck(dt, t float64, people []seaTarget, weather seaWeather, seed ...uint32) {
	p.AlertIn, p.Intervening, p.Assisted, p.RadioLimit = 0, false, false, false
	p.Ontwijkt = ""
	p.Kam, p.Voorspeld, p.TotKam = 0, 0, 0
	p.Pitch, p.Roll = 0, 0
	p.vx, p.vy, p.vz = 0, 0, 0
	dx, dz := p.HomeX-p.X, p.HomeZ-p.Z
	speed := 5 - 1.6*weather.strength(t)
	if math.Hypot(dx, dz) <= speed*dt {
		p.X, p.Z = p.HomeX, p.HomeZ
		deck := weather.wave(p.X, p.Z, t) + .8
		p.Y = math.Max(deck, p.Y-.8*dt)
		p.Gap = math.Max(0, p.Y-seaFloor(p.X, p.Y, p.Z, t, 0, 0, people, weather, seed...))
		p.Warning = false
		if p.Y == deck {
			p.Mode = "geland"
		}
		return
	}
	// Verlaat de grot door zijn opening voordat de drone naar haar dek draait.
	if p.Y < 9.5 && p.Z > 60 && p.Z < 72 && math.Abs(p.X) < 3 {
		dx, dz = -p.X*.75, 59-p.Z
	}
	p.returnStep(dx, dz, dt, speed, seed...)
	floor := seaFloor(p.X, p.Y, p.Z, t, 0, 0, people, weather, seed...)
	p.keepClearance(p.Y, floor)
}

func (p *seaPilot) returnStep(dx, dz, dt, speed float64, seed ...uint32) {
	heading := math.Atan2(dx, dz)
	distance := math.Hypot(dx, dz)
	step := math.Min(speed*dt, distance)
	lookahead := math.Min(distance, speed*.5)
	canClimb := math.Min(seaCoast.Ceiling, p.Y+2*dt)
	canClimbAhead := math.Min(seaCoast.Ceiling, p.Y+1)
	limit := p.limitFlight
	if _, _, outside := limit(p.X, p.Z); outside {
		// De drone vliegt op eigen boordregeling terug naar het bereik.
		limit = func(x, z float64) (float64, float64, bool) { return x, z, false }
	}
	if x, z, _ := limit(p.X+math.Sin(heading)*lookahead, p.Z+math.Cos(heading)*lookahead); seaCoast.blocked(x, p.Y, z, seed...) &&
		canClimb > p.Y && !seaCoast.blocked(p.X, canClimbAhead, p.Z, seed...) {
		p.Y, p.Assisted = canClimb, true
		return
	}
	for _, detour := range []float64{0, .8, -.8, 1.4, -1.4} {
		x, z, _ := limit(p.X+math.Sin(heading+detour)*step, p.Z+math.Cos(heading+detour)*step)
		if !seaCoast.blocked(x, p.Y, z, seed...) {
			p.vx, p.vz = (x-p.X)/dt, (z-p.Z)/dt
			if math.Hypot(p.vx, p.vz) > .05 {
				p.Yaw = math.Atan2(p.vx, p.vz)
			}
			p.X, p.Z = x, z
			p.Assisted = detour != 0
			return
		}
	}
	if canClimb > p.Y && !seaCoast.blocked(p.X, canClimb, p.Z, seed...) {
		p.Y, p.Assisted = canClimb, true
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
		s.search.advance(dt, s.t, s.weather)
		for _, pilot := range s.pilots {
			previous := pilot.seaPose
			ring, next := pilot.Ring, pilot.courseNext
			pilot.advance(dt, s.t, s.people, s.weather, s.seed)
			pilot.TrafficLimit = false
			if !pilot.active() {
				continue
			}
			for _, peer := range s.pilots {
				if peer == pilot || peer.Realm != pilot.Realm || peer.Mode == "onbekend" || math.Abs(peer.Y-pilot.Y) >= 1.15 {
					continue
				}
				distance := math.Hypot(peer.X-pilot.X, peer.Z-pilot.Z)
				if distance < 1.7 && (distance < math.Hypot(peer.X-previous.X, peer.Z-previous.Z) || math.Abs(peer.Y-previous.Y) >= 1.15) {
					pilot.X, pilot.Z = previous.X, previous.Z
					pilot.Ring, pilot.courseNext = ring, next
					pilot.TrafficLimit = true
					pilot.vx, pilot.vy, pilot.vz = 0, 0, 0
					pilot.AlertIn = 0
					if pilot.Realm == moonRealm {
						pilot.Y, pilot.Gap = previous.Y, previous.Gap
						break
					}
					floor := seaFloor(pilot.X, previous.Y, pilot.Z, s.t, pilot.Pitch, pilot.Roll, s.people, s.weather, s.seed)
					pilot.keepClearance(previous.Y, floor)
					if pilot.Mode == "vlucht" {
						pilot.voorspelGolf(s.t, s.people, s.weather, s.seed)
					}
					if pilot.Intervening && previous.Y < peer.Y && math.Abs(peer.Y-pilot.Y) < 1.15 &&
						math.Hypot(peer.X-pilot.X, peer.Z-pilot.Z) < 1.7 {
						s.makeRoomAbove(peer, pilot.Y+1.15)
					}
					break
				}
			}
			if pilot.Mode == "vlucht" && !pilot.TrafficLimit {
				pilot.Training.advance(previous, pilot.seaPose)
			}
			if pilot.Mode == "vlucht" && pilot.Realm != moonRealm && !pilot.TrafficLimit {
				for _, objective := range s.rings {
					if objective.crossed(previous, pilot.seaPose) {
						s.replaceRing(objective.ID, pilot.X, pilot.Z)
						break
					}
				}
			}
		}
	}
}

// Geef een toestel onderaan ruimte voor een noodzakelijke stijgbeweging.
func (s *seaRoom) makeRoomAbove(pilot *seaPilot, y float64) {
	floor := seaFloor(pilot.X, y, pilot.Z, s.t, pilot.Pitch, pilot.Roll, s.people, s.weather, s.seed)
	y = math.Max(y, floor+seaBegrenzer)
	if !pilot.active() || y > seaCoast.Ceiling || seaCoast.blocked(pilot.X, y, pilot.Z, s.seed) {
		return
	}
	for _, other := range s.pilots {
		if other != pilot && other.Realm == pilot.Realm && other.Mode != "onbekend" && math.Hypot(other.X-pilot.X, other.Z-pilot.Z) < 1.7 &&
			other.Y > pilot.Y && other.Y-y < 1.15 {
			return
		}
	}
	pilot.vy = math.Max(0, pilot.vy)
	pilot.keepClearance(y, floor)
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
	if s.weather.active(s.t) || s.pilots[client] != nil || len(s.pilots) >= seaMaxPilots {
		return false
	}
	if len(s.pilots) == 0 && s.round == 1 && s.rescued == 0 {
		s.roundAt = s.t
	}
	slot, x, z := s.availableDeck()
	floor := seaFloor(x, 4, z, s.t, 0, 0, s.people, s.weather, s.seed)
	y := math.Max(4, floor+seaBegrenzer)
	radios := defaultSeaRadios(slot)
	s.pilots[client] = &seaPilot{
		seaPlayer: seaPlayer{
			seaPose: seaPose{Mode: "vlucht", X: x, Y: y, Z: z, Gap: y - floor},
			Slot:    slot,
			Course:  1,
			Pattern: 1,
			HomeX:   x,
			HomeZ:   z,
		},
		heartbeat: now,
		lastSeen:  now,
		radios:    &radios,
	}
	return true
}

func (s *seaRoom) availableDeck() (int, float64, float64) {
	var used [seaMaxPilots]bool
	for _, pilot := range s.pilots {
		used[pilot.Slot] = true
	}
	for slot, occupied := range used {
		if occupied {
			continue
		}
		if slot == 0 {
			return 0, 0, 0
		}
		angle := 2 * math.Pi * float64(slot-1) / (seaMaxPilots - 1)
		return slot, seaDeckRadius * math.Sin(angle), -seaDeckRadius * math.Cos(angle)
	}
	return -1, 0, -14
}

func (s *seaRoom) apply(c seaCommand, now time.Time) bool {
	if len(c.Client) < 8 || len(c.Client) > 64 {
		return false
	}
	// Een noodstop telt ook vanaf een scherm dat achterloopt.
	if c.Action == "stop" {
		if c.Client == "golfwacht-module" {
			s.stopFromModule = true
		}
		if pilot := s.pilots[c.Client]; pilot != nil {
			*pilot.radios = defaultSeaRadios(pilot.Slot)
		}
		if !s.stopped {
			// De eerste reden is de echte oorzaak: een latere stop overschrijft ze niet.
			s.stopped, s.reden = true, redenTekst(c.Reden)
			s.revision++
			for _, pilot := range s.pilots {
				pilot.modeBeforeStop = pilot.Mode
				pilot.Mode = "stil"
				pilot.input = seaCommand{}
				pilot.vx, pilot.vy, pilot.vz, pilot.turnRemaining = 0, 0, 0, 0
			}
		}
		return true
	}
	// Welke speler de golfwacht-module volgt: iedereen mag kiezen, ook tijdens
	// een noodstop, en het blijft na een nieuwe oefening.
	if c.Action == "golfwacht" {
		// -2 = uit (de module volgt niemand), -1 = automatisch, 0..7 = dat dek.
		if c.Target < -2 || c.Target >= 8 {
			return false
		}
		s.golfwacht = c.Target
		return true
	}
	if c.Revision != s.revision {
		return false
	}
	switch c.Action {
	case "resume":
		if !s.stopped || s.stopFromModule {
			return false
		}
		s.stopped, s.reden, s.last = false, "", now
		s.revision++
		for client, pilot := range s.pilots {
			pilot.Mode = pilot.modeBeforeStop
			if pilot.Mode != "vlucht" {
				continue
			}
			_, _, outside := pilot.limitFlight(pilot.X, pilot.Z)
			if client != c.Client && now.Sub(pilot.lastSeen) > 2*time.Second {
				pilot.Mode, pilot.Fault = "terugkeer", "verbinding"
			} else if pilot.Realm != moonRealm && outside {
				pilot.Mode, pilot.Fault = "terugkeer", "zenderbereik"
			} else {
				pilot.heartbeat = now
			}
		}
		return true
	case "reset":
		if (c.N != 6 && c.N != 12 && c.N != 64 && c.N != 256 && c.N != 1000) || !s.canReset() {
			return false
		}
		s.n, s.t, s.stopped, s.reden = c.N, 0, false, ""
		s.stopFromModule = false
		s.round, s.rescued = 1, 0
		s.roundAt = 0
		s.ringsCollected = 0
		s.resetObjectives()
		s.search = seaSearch{}
		s.weather = seaWeather{}
		s.revision++
		s.last = now
		clear(s.pilots)
		clear(s.found)
		return true
	case "start":
		if s.stopped || !s.takeoff(c.Client, now) {
			return false
		}
		if _, ok := trainingRoutes[c.Training]; ok {
			s.pilots[c.Client].Training = seaTraining{Kind: c.Training}
		}
		return true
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
		pilot.Stil = c.Stil
	case "turnaround":
		if pilot.turnRemaining == 0 {
			pilot.turnRemaining = math.Pi
		}
	case "portal":
		return s.crossMoonGate(pilot)
	case "training":
		if _, ok := trainingRoutes[c.Training]; !ok {
			return false
		}
		pilot.Training = seaTraining{Kind: c.Training}
	case "training-photo":
		return pilot.Training.photograph(pilot.seaPose, c.Aspect, s.t, s.weather)
	case "relocate":
		// Elk van de twee dekkingsgebieden omvat het eigen landingsdek.
		if pilot.Realm == moonRealm || math.Hypot(pilot.X-pilot.HomeX, pilot.Z-pilot.HomeZ) > seaCoast.Radio.Range {
			return false
		}
		position := seaRadioPoint{pilot.X, pilot.Z}
		if math.IsInf(seaCoast.ground(position.X, position.Z, s.seed), -1) {
			pilot.radios.water = position
		} else {
			pilot.radios.land = position
		}
	case "search":
		if pilot.Realm == moonRealm || (s.search.Site != "" && !s.search.Found) {
			return false
		}
		s.search = startSeaSearch(s.search)
	case "bottle":
		if pilot.Realm == moonRealm || !s.search.canPhotograph(pilot.seaPose, c.Aspect, s.t, s.weather) {
			return false
		}
		s.search.Found, s.search.Scouting = true, false
	case "fault":
		switch c.Fault {
		case "wind", "regen":
			if pilot.Realm == moonRealm {
				return false
			}
			s.weather = seaWeather{Kind: c.Fault, Since: s.t}
			for _, drone := range s.pilots {
				if drone.Mode == "vlucht" && drone.Realm != moonRealm {
					drone.Mode, drone.Fault = "terugkeer", c.Fault
					drone.input = seaCommand{}
				}
			}
			return true
		case "batterij":
			pilot.Mode = "terugkeer"
		case "telemetrie":
			pilot.Mode = "onbekend"
		default:
			return false
		}
		pilot.Fault = c.Fault
		pilot.input = seaCommand{}
	case "photo":
		if pilot.Realm == moonRealm || c.Round != s.round {
			return false
		}
		for _, target := range s.people {
			if target.ID == c.Target && target.Serial == c.TargetSerial && s.t >= target.AvailableAt &&
				cockpitCanFrame(pilot.seaPose, target.X, target.head(s.t, s.weather)-.15, target.Z, c.Aspect, s.t, s.weather) {
				return s.replaceTarget(target.ID, pilot.X, pilot.Z)
			}
		}
		return false
	default:
		return false
	}
	return true
}

func (s *seaRoom) frame(client string, now time.Time) seaState {
	slot, x, z := s.availableDeck()
	radios := defaultSeaRadios(slot)
	f := seaState{
		seaPlayer: seaPlayer{seaPose: seaPose{Mode: "dek", X: x, Y: s.weather.wave(x, z, s.t) + .8, Z: z, Gap: .8},
			Slot: -1, HomeX: x, HomeZ: z},
		N:              s.n,
		Seed:           s.seed,
		Targets:        append([]seaTarget(nil), s.people...),
		Rings:          append([]seaObjectiveRing(nil), s.rings...),
		RingsCollected: s.ringsCollected,
		T:              s.t,
		Revision:       s.revision,
		Peers:          make([]seaPlayer, 0, len(s.pilots)),
		Golfwacht:      s.golfwacht,
		Found:          make([]int, 0, len(s.found)),
		Round:          s.round,
		Rescued:        s.rescued,
		RoundAt:        s.roundAt,
		CanReset:       s.canReset(),
		CanResume:      s.stopped && !s.stopFromModule,
		Weather:        s.weather,
	}
	if s.stopped {
		f.Mode, f.Reden = "stil", s.reden
	}
	if s.search.Site != "" {
		search := s.search
		search.Site = ""
		f.Search = &search
	}
	for id, pilot := range s.pilots {
		if id == client {
			pilot.lastSeen = now
			f.seaPlayer = pilot.snapshot(s.t, s.seed)
			radios = *pilot.radios
		} else {
			f.Peers = append(f.Peers, pilot.snapshot(s.t, s.seed))
		}
	}
	f.RadioX, f.RadioZ = radios.water.X, radios.water.Z
	f.LandRadioX, f.LandRadioZ = radios.land.X, radios.land.Z
	for _, target := range s.people {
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
