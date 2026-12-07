package tello

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"boswacht/internal/safety"
	"boswacht/internal/telemetry"
)

// Config bevat de grenzen voor een proef binnen. Strenger dan wat de Tello zelf toelaat.
type Config struct {
	// Armed moet expliciet aan staan (vlag -tello-arm). Zonder dat vertrekt er geen vliegcommando.
	Armed bool
	// MaxHeight in meter: boven deze hoogte negeren we "omhoog". Duidelijk erboven (bv. door
	// een windstoot of een opwaartse luchtstroom) duwen we de drone terug naar beneden.
	// De hackathonregels laten binnen maximaal 1,5 m toe.
	MaxHeight float64
	// MaxRC begrenst de stickwaarden (Tello: -100..100).
	MaxRC int
	// TakeoffMinBattery in procent.
	TakeoffMinBattery int
	// Zonder teken van de piloot (rc of hartslag): na HoldAfter stilhangen, na LandAfter landen.
	HoldAfter, LandAfter time.Duration
	// TakeoffTimeout: de Tello antwoordt pas "ok" als hij in de lucht hangt.
	TakeoffTimeout time.Duration
}

// DefaultConfig past bij een tafel- of klasproef binnen in een afgebakende zone.
func DefaultConfig() Config {
	return Config{MaxHeight: 1.5, MaxRC: 30, TakeoffMinBattery: 50, HoldAfter: time.Second, LandAfter: 3 * time.Second, TakeoffTimeout: 20 * time.Second}
}

// Status is wat de browser of de vluchtleider ziet.
type Status struct {
	Connected  bool     `json:"connected"`
	Armed      bool     `json:"armed"`
	KillTested bool     `json:"kill_tested"`
	Killed     bool     `json:"killed"`
	Flying     bool     `json:"flying"`
	Mode       string   `json:"mode"`
	Reason     string   `json:"reason,omitempty"`
	Battery    *int     `json:"battery_percent,omitempty"`
	Height     *float64 `json:"height_m,omitempty"`
	Log        []string `json:"log"`
}

// Pilot zit tussen de vluchtleider en de drone. Elke beweging gaat eerst door de veiligheidspoort.
type Pilot struct {
	cfg       Config
	link      Link
	gate      *safety.Gate
	telemetry func() telemetry.Measurement

	mu         sync.Mutex
	connected  bool
	killTested bool
	killed     bool
	flying     bool
	landing    bool
	holding    bool
	lastInput  time.Time
	lastTick   time.Time
	decision   safety.Decision
	log        []string
}

// Weather vult wat de Tello zelf niet meet. Binnen: geen wind, geen regen.
type Weather struct {
	WindMps float64
	Raining bool
}

var (
	ErrKilled        = errors.New("noodstop actief: drone eerst nakijken, server herstarten")
	ErrKillNotTested = errors.New("test eerst de noodstop op de grond")
	ErrNotArmed      = errors.New("server niet gewapend: start met -tello-arm voor een echte vlucht")
	ErrNotConnected  = errors.New("nog niet verbonden: eerst verbinden (SDK-modus)")
)

func NewPilot(cfg Config, link Link, readTelemetry func() telemetry.Measurement) *Pilot {
	return &Pilot{cfg: cfg, link: link, gate: safety.New(), telemetry: readTelemetry, decision: safety.Decision{Mode: safety.Unknown}}
}

func (p *Pilot) note(format string, args ...any) {
	p.log = append(p.log, fmt.Sprintf(format, args...))
	if len(p.log) > 30 {
		p.log = p.log[len(p.log)-30:]
	}
}

// Connect zet de Tello in SDK-modus ("command"). Dat doet niets aan de motoren.
func (p *Pilot) Connect() error {
	r, err := p.link.Command("command", 2*time.Second, nil)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil || r != "ok" {
		p.note("verbinden mislukt: %v %q", err, r)
		return fmt.Errorf("verbinden mislukt: %v %q", err, r)
	}
	p.connected = true
	p.note("verbonden, SDK-modus")
	return nil
}

// TestKill stuurt "emergency" terwijl de drone op de grond staat en de motoren uit zijn.
// Pas als de drone dat bevestigt, mag hij opstijgen. Zo weten we dat de noodstop aankomt.
func (p *Pilot) TestKill() error {
	p.mu.Lock()
	if !p.connected {
		p.mu.Unlock()
		return ErrNotConnected
	}
	if p.flying {
		p.mu.Unlock()
		return errors.New("noodstop testen kan enkel op de grond")
	}
	p.mu.Unlock()
	m := p.telemetry()
	if m.Status != "ontvangen" || m.Height == nil || !(math.Abs(*m.Height) <= 0.1) {
		return errors.New("geen verse telemetrie of drone niet op de grond: test geweigerd")
	}
	r, err := p.link.Command("emergency", 2*time.Second, func(send func() error) error {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.flying || p.killed {
			return errors.New("grondtest afgebroken")
		}
		return send()
	})
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil || r != "ok" {
		p.note("noodstoptest mislukt: %v %q", err, r)
		return fmt.Errorf("noodstoptest mislukt: %v %q", err, r)
	}
	p.killTested = true
	p.note("noodstop getest: de drone bevestigt")
	return nil
}

// Kill vergrendelt de piloot en vraagt een onmiddellijke motorstop.
// De fysieke motorstatus blijft onbekend. Voor een normale landing gebruik je Land.
func (p *Pilot) Kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.killed, p.landing, p.holding = true, false, false
	p.gate.Stop()
	sent := false
	for k := 0; k < 3; k++ {
		if p.link.Fire("emergency") == nil {
			sent = true
		}
	}
	if sent {
		p.note("NOODSTOP: verzoek verzonden, motorstatus onbevestigd")
	} else {
		p.note("NOODSTOP: verzenden mislukt, motorstatus onbekend")
	}
}

// Takeoff kan enkel als alles in orde is. Het antwoord van de Tello komt pas na het opstijgen.
func (p *Pilot) Takeoff(now time.Time, w Weather) error {
	p.mu.Lock()
	switch {
	case p.killed:
		p.mu.Unlock()
		return ErrKilled
	case !p.connected:
		p.mu.Unlock()
		return ErrNotConnected
	case !p.killTested:
		p.mu.Unlock()
		return ErrKillNotTested
	case !p.cfg.Armed:
		p.mu.Unlock()
		return ErrNotArmed
	case p.flying:
		p.mu.Unlock()
		return errors.New("vliegt al")
	}
	p.mu.Unlock()
	m := p.telemetry()
	if m.Status != "ontvangen" || m.Battery == nil || m.Height == nil {
		return errors.New("geen verse telemetrie: niet opstijgen")
	}
	if !(math.Abs(*m.Height) <= 0.1) || *m.Battery < 0 || *m.Battery > 100 {
		return errors.New("geen geldige grondmeting: niet opstijgen")
	}
	if *m.Battery < p.cfg.TakeoffMinBattery {
		return fmt.Errorf("batterij %d%% < %d%%: niet opstijgen", *m.Battery, p.cfg.TakeoffMinBattery)
	}
	if w.Raining || !(w.WindMps >= 0 && w.WindMps < safety.Limits.MaxWindMps) {
		return errors.New("weer buiten de grenzen: niet opstijgen")
	}
	attempted := false
	r, err := p.link.Command("takeoff", p.cfg.TakeoffTimeout, func(send func() error) error {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.killed {
			return ErrKilled
		}
		if p.flying || p.landing {
			return errors.New("een vlucht of landing loopt al")
		}
		p.gate = safety.New()
		p.flying, p.landing, p.holding = true, false, false
		p.lastInput = now
		p.note("opstijgen")
		attempted = true
		return send()
	})
	p.mu.Lock()
	killed := p.killed
	p.mu.Unlock()
	if killed {
		return ErrKilled
	}
	if !attempted && err != nil {
		return err
	}
	if err != nil || r != "ok" {
		// Onzeker of hij vliegt: behandel hem als vliegend en laat de failsafe landen.
		p.mu.Lock()
		p.note("opstijgen niet bevestigd (%v %q): we landen voor de zekerheid", err, r)
		p.mu.Unlock()
		p.Land()
		return fmt.Errorf("opstijgen niet bevestigd: %v %q", err, r)
	}
	return nil
}

// Land vraagt een gewone landing. Mag altijd, ook als de server niet gewapend is.
func (p *Pilot) Land() {
	p.mu.Lock()
	if p.killed || p.landing {
		p.mu.Unlock()
		return
	}
	p.landing = true
	p.note("landen")
	p.mu.Unlock()
	// Wacht niet op het antwoord: de tick blijft "land" herhalen tot de hoogte 0 is.
	_ = p.link.Fire("land")
}

// overshoot is hoeveel de drone boven MaxHeight mag zweven voor we hem terugduwen (meetruis).
const overshoot = .15

// RC stuurt de sticks: links/rechts, voor/achter, op/neer, draaien. Elke rc telt als hartslag.
func (p *Pilot) RC(now time.Time, lr, fb, ud, yaw int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.killed {
		return ErrKilled
	}
	if !p.flying || p.landing || p.decision.Mode != safety.Ready {
		return errors.New("geen sturing: drone vliegt niet of is aan het landen")
	}
	p.lastInput = now
	p.holding = false
	c := func(v int) int { return max(-p.cfg.MaxRC, min(p.cfg.MaxRC, v)) }
	lr, fb, ud, yaw = c(lr), c(fb), c(ud), c(yaw)
	if alt := p.decision.Altitude; alt != nil {
		switch {
		case *alt > p.cfg.MaxHeight+overshoot:
			ud = -p.cfg.MaxRC / 2
		case *alt >= p.cfg.MaxHeight && ud > 0:
			ud = 0
		}
	}
	return p.link.Fire(fmt.Sprintf("rc %d %d %d %d", lr, fb, ud, yaw))
}

// Heartbeat: de vluchtleider is er nog, ook als hij niet stuurt.
func (p *Pilot) Heartbeat(now time.Time) {
	p.mu.Lock()
	p.lastInput = now
	p.mu.Unlock()
}

// Tick draait ~10 keer per seconde: veiligheidspoort, deadman en herhaald landen.
func (p *Pilot) Tick(now time.Time, w Weather) {
	m := p.telemetry()
	var tel *safety.Telemetry
	if m.Status == "ontvangen" && m.Battery != nil && m.Height != nil {
		// De telemetrie-ontvanger zegt al "onbekend" na 2 s; vers betekent hier dus: jonger dan 2 s.
		tel = &safety.Telemetry{Altitude: *m.Height, BatteryPercent: float64(*m.Battery), WindMps: w.WindMps, Raining: w.Raining}
	}
	p.mu.Lock()
	if p.killed {
		p.mu.Unlock()
		return
	}
	dt := 0.0
	if !p.lastTick.IsZero() {
		dt = now.Sub(p.lastTick).Seconds()
	}
	p.lastTick = now
	if !p.flying {
		if tel != nil {
			alt := tel.Altitude
			p.decision = safety.Decision{Mode: safety.Landed, Altitude: &alt}
		} else {
			p.decision = safety.Decision{Mode: safety.Unknown}
		}
		p.mu.Unlock()
		return
	}
	idle := now.Sub(p.lastInput)
	gate := p.gate
	p.mu.Unlock()

	if tel != nil && idle >= p.cfg.LandAfter {
		tel.LinkAgeSeconds = safety.Limits.LinkTimeoutSeconds // piloot weg telt als verbinding weg
	}
	d, err := gate.Evaluate(0, tel, max(0, dt))
	if err != nil {
		d = safety.Decision{Mode: safety.Unknown, Reason: err.Error()}
	}

	p.mu.Lock()
	if p.killed || p.gate != gate {
		p.mu.Unlock()
		return
	}
	p.decision = d
	needLand := d.Mode != safety.Ready && !p.landing
	stillDescending := p.landing && (tel == nil || tel.Altitude > 0.05)
	if p.landing && tel != nil && tel.Altitude <= 0.05 {
		p.flying, p.landing = false, false
		p.note("geland")
	}
	hold := d.Mode == safety.Ready && idle >= p.cfg.HoldAfter && !p.holding
	if hold {
		p.holding = true
		p.note("geen piloot sinds %.1f s: stilhangen", idle.Seconds())
	}
	if needLand {
		p.note("veiligheid: landen (%s)", d.Reason)
	}
	p.mu.Unlock()

	switch {
	case needLand:
		p.Land()
	case stillDescending:
		// UDP kan "land" verliezen: blijven herhalen tot de hoogte 0 is.
		_ = p.link.Fire("land")
	case hold:
		_ = p.link.Fire("rc 0 0 0 0")
	}
}

// Status voor de browser.
func (p *Pilot) Status() Status {
	m := p.telemetry()
	p.mu.Lock()
	defer p.mu.Unlock()
	mode := string(p.decision.Mode)
	switch {
	case p.killed:
		mode = "noodstop"
	case p.landing:
		mode = "landing"
	case p.flying && p.holding:
		mode = "stilhangen"
	case p.flying && p.decision.Mode == safety.Landed:
		// Net opgestegen: de poort heeft nog geen tick gedraaid sinds de start.
		mode = "opstijgen"
	}
	s := Status{Connected: p.connected, Armed: p.cfg.Armed, KillTested: p.killTested, Killed: p.killed, Flying: p.flying,
		Mode: mode, Reason: p.decision.Reason, Log: append([]string(nil), p.log...)}
	if m.Status == "ontvangen" {
		s.Battery, s.Height = m.Battery, m.Height
	}
	if p.killed {
		s.Reason = "motorstatus onbekend"
	}
	return s
}

// ParseRC leest "lr fb ud yaw" uit tekst (voor de HTTP-route).
func ParseRC(s string) ([4]int, error) {
	var v [4]int
	parts := strings.Fields(s)
	if len(parts) != 4 {
		return v, errors.New("rc verwacht 4 getallen")
	}
	for i, part := range parts {
		var f float64
		if _, err := fmt.Sscan(part, &f); err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return v, errors.New("ongeldige rc-waarde")
		}
		v[i] = int(math.Round(f))
	}
	return v, nil
}
