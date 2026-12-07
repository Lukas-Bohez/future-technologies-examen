package tello

import (
	"errors"
	"math"
	"net"
	"strings"
	"testing"
	"time"

	"boswacht/internal/telemetry"
)

// rig koppelt een piloot aan een nep-Tello over echte UDP op loopback.
type rig struct {
	t       *testing.T
	mock    *Mock
	pilot   *Pilot
	battery int
	stale   bool
	now     time.Time
}

func newRig(t *testing.T, cfg Config) *rig {
	t.Helper()
	mock, err := NewMock()
	if err != nil {
		t.Fatal(err)
	}
	link, err := Dial("", mock.Addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { link.Close(); mock.Close() })
	r := &rig{t: t, mock: mock, battery: 80, now: time.Unix(1000, 0)}
	r.pilot = NewPilot(cfg, link, r.read)
	return r
}

// read speelt de telemetrie-ontvanger: hoogte komt van de nep-Tello.
func (r *rig) read() telemetry.Measurement {
	if r.stale {
		return telemetry.Measurement{Status: "onbekend", Reason: "geen recente telemetrie"}
	}
	h, _ := r.mock.State()
	b := r.battery
	return telemetry.Measurement{Status: "ontvangen", Battery: &b, Height: &h}
}

func (r *rig) tick(d time.Duration) {
	r.now = r.now.Add(d)
	r.pilot.Tick(r.now, Weather{})
	time.Sleep(5 * time.Millisecond) // UDP-pakket laten aankomen
}

func armed() Config {
	c := DefaultConfig()
	c.Armed = true
	return c
}

// ready: verbonden en noodstop getest.
func (r *rig) ready() {
	r.t.Helper()
	if err := r.pilot.Connect(); err != nil {
		r.t.Fatal(err)
	}
	if err := r.pilot.TestKill(); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) flying() {
	r.t.Helper()
	r.ready()
	if err := r.pilot.Takeoff(r.now, Weather{}); err != nil {
		r.t.Fatal(err)
	}
	r.tick(100 * time.Millisecond)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for k := 0; k < 100; k++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestGeenOpstijgenZonderGetesteNoodstop(t *testing.T) {
	r := newRig(t, armed())
	if err := r.pilot.Connect(); err != nil {
		t.Fatal(err)
	}
	if err := r.pilot.Takeoff(r.now, Weather{}); !errors.Is(err, ErrKillNotTested) {
		t.Fatalf("verwacht ErrKillNotTested, kreeg %v", err)
	}
	if r.mock.Count("takeoff") != 0 {
		t.Fatal("takeoff mocht de drone niet bereiken")
	}
}

func TestGeenOpstijgenAlsServerNietGewapendIs(t *testing.T) {
	r := newRig(t, DefaultConfig())
	r.ready()
	if err := r.pilot.Takeoff(r.now, Weather{}); !errors.Is(err, ErrNotArmed) {
		t.Fatalf("verwacht ErrNotArmed, kreeg %v", err)
	}
	if r.mock.Count("takeoff") != 0 {
		t.Fatal("takeoff mocht de drone niet bereiken")
	}
}

func TestNoodstopTestMislukt(t *testing.T) {
	r := newRig(t, armed())
	if err := r.pilot.Connect(); err != nil {
		t.Fatal(err)
	}
	r.mock.SetSilent(true)
	if err := r.pilot.TestKill(); err == nil {
		t.Fatal("zonder bevestiging mag de test niet slagen")
	}
	r.mock.SetSilent(false)
	if err := r.pilot.Takeoff(r.now, Weather{}); !errors.Is(err, ErrKillNotTested) {
		t.Fatalf("verwacht ErrKillNotTested, kreeg %v", err)
	}
}

func TestWeigertBijLageBatterijOfSlechtWeer(t *testing.T) {
	r := newRig(t, armed())
	r.ready()
	r.battery = 30
	if err := r.pilot.Takeoff(r.now, Weather{}); err == nil {
		t.Fatal("lage batterij: niet opstijgen")
	}
	r.battery = 80
	if err := r.pilot.Takeoff(r.now, Weather{Raining: true}); err == nil {
		t.Fatal("regen: niet opstijgen")
	}
	r.stale = true
	if err := r.pilot.Takeoff(r.now, Weather{}); err == nil {
		t.Fatal("geen telemetrie: niet opstijgen")
	}
}

func TestNoodstopZetMotorenUitEnBlijftVergrendeld(t *testing.T) {
	r := newRig(t, armed())
	r.flying()
	r.pilot.Kill()
	eventually(t, "nep-Tello kreeg geen emergency", func() bool { _, on := r.mock.State(); return !on })
	if err := r.pilot.Takeoff(r.now, Weather{}); !errors.Is(err, ErrKilled) {
		t.Fatalf("na noodstop: geen nieuwe vlucht, kreeg %v", err)
	}
	if err := r.pilot.RC(r.now, 0, 30, 0, 0); !errors.Is(err, ErrKilled) {
		t.Fatalf("na noodstop: geen sturing, kreeg %v", err)
	}
	if s := r.pilot.Status(); s.Mode != "noodstop" || !s.Killed || s.Reason != "motorstatus onbekend" {
		t.Fatalf("status %+v", s)
	}
}

func TestNoodstopOnderbreektEenOpstijgaanvraag(t *testing.T) {
	r := newRig(t, armed())
	r.ready()
	blocked, proceed := make(chan struct{}), make(chan struct{})
	r.pilot.telemetry = func() telemetry.Measurement {
		close(blocked)
		<-proceed
		return r.read()
	}
	result := make(chan error, 1)
	go func() { result <- r.pilot.Takeoff(r.now, Weather{}) }()
	select {
	case <-blocked:
	case <-time.After(time.Second):
		t.Fatal("opstijgaanvraag wacht niet op de grondmeting")
	}
	r.pilot.Kill()
	close(proceed)
	select {
	case err := <-result:
		if !errors.Is(err, ErrKilled) || r.mock.Count("takeoff") != 0 {
			t.Fatalf("opstijgaanvraag had afgebroken moeten zijn: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("opstijgaanvraag bleef hangen")
	}
}

func TestOngeldigeGrondmetingEnWeerBlokkerenOpstijgen(t *testing.T) {
	r := newRig(t, armed())
	r.ready()
	if err := r.pilot.Takeoff(r.now, Weather{WindMps: math.NaN()}); err == nil {
		t.Fatal("onbekende wind moet opstijgen blokkeren")
	}
	battery := 80
	r.pilot.telemetry = func() telemetry.Measurement {
		return telemetry.Measurement{Status: "ontvangen", Battery: &battery}
	}
	if err := r.pilot.Takeoff(r.now, Weather{}); err == nil {
		t.Fatal("zonder grondmeting mag de drone niet opstijgen")
	}
}

func TestGeslotenLinkBlijftNietWachten(t *testing.T) {
	replies := make(chan string)
	close(replies)
	link := &UDPLink{replies: replies}
	result := make(chan error, 1)
	go func() {
		_, err := link.Command("command", time.Second, nil)
		result <- err
	}()
	select {
	case err := <-result:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("gesloten verbinding: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("gesloten verbinding bleef draaien")
	}
}

func TestNoodstopWerktOokNietGewapend(t *testing.T) {
	r := newRig(t, DefaultConfig())
	r.pilot.Kill()
	eventually(t, "emergency niet verstuurd", func() bool { return r.mock.Count("emergency") >= 1 })
}

func TestPilootWegEerstStilhangenDanLanden(t *testing.T) {
	r := newRig(t, armed())
	r.flying()
	before := r.mock.Count("rc 0 0 0 0")
	r.tick(1200 * time.Millisecond) // > 1 s zonder piloot
	eventually(t, "na 1 s: stilhangen", func() bool { return r.mock.Count("rc 0 0 0 0") > before })
	if r.mock.Count("land") != 0 {
		t.Fatal("na 1 s nog niet landen")
	}
	r.tick(2 * time.Second) // > 3 s
	eventually(t, "na 3 s: landen", func() bool { h, _ := r.mock.State(); return h == 0 })
	r.tick(100 * time.Millisecond)
	if s := r.pilot.Status(); s.Flying {
		t.Fatalf("hoort geland te zijn: %+v", s)
	}
}

func TestTelemetrieWegDanLanden(t *testing.T) {
	r := newRig(t, armed())
	r.flying()
	r.stale = true
	r.tick(100 * time.Millisecond)
	eventually(t, "zonder telemetrie: blind landen", func() bool { return r.mock.Count("land") >= 1 })
	// Blijft "land" herhalen zolang we de hoogte niet kennen.
	n := r.mock.Count("land")
	r.tick(100 * time.Millisecond)
	eventually(t, "land herhalen", func() bool { return r.mock.Count("land") > n })
	if err := r.pilot.RC(r.now, 0, 20, 0, 0); err == nil {
		t.Fatal("tijdens landen: geen sturing")
	}
}

func TestBatterijReserveLandt(t *testing.T) {
	r := newRig(t, armed())
	r.flying()
	r.battery = 20
	r.tick(100 * time.Millisecond)
	eventually(t, "batterijreserve: landen", func() bool { return r.mock.Count("land") >= 1 })
	if s := r.pilot.Status(); s.Reason != "batterijreserve" {
		t.Fatalf("reden %q", s.Reason)
	}
}

func TestSticksBegrensdEnPlafond(t *testing.T) {
	r := newRig(t, armed())
	r.flying()
	if err := r.pilot.RC(r.now, 100, -100, 100, 5); err != nil {
		t.Fatal(err)
	}
	eventually(t, "rc begrensd", func() bool { return r.mock.Count("rc 30 -30 30 5") == 1 })
	// Op het plafond van 1,5 m (hackathonregel): niet hoger.
	if got := DefaultConfig().MaxHeight; got != 1.5 {
		t.Fatalf("plafond %.1f m, de regels zeggen 1,5 m", got)
	}
	r.mock.mu.Lock()
	r.mock.height = 1.55
	r.mock.mu.Unlock()
	r.tick(50 * time.Millisecond)
	if err := r.pilot.RC(r.now, 0, 0, 50, 0); err != nil {
		t.Fatal(err)
	}
	eventually(t, "op het plafond geen stijgen", func() bool { return r.mock.Count("rc 0 0 0 0") >= 1 })
	// Erboven geduwd: terug naar beneden, ook als de piloot stijgen vraagt.
	r.mock.mu.Lock()
	r.mock.height = 1.9
	r.mock.mu.Unlock()
	r.tick(50 * time.Millisecond)
	if err := r.pilot.RC(r.now, 0, 0, 50, 0); err != nil {
		t.Fatal(err)
	}
	eventually(t, "boven het plafond: dalen", func() bool { return r.mock.Count("rc 0 0 -15 0") >= 1 })
	for _, c := range r.mock.Received() {
		if strings.HasPrefix(c, "rc 0 0 30") {
			t.Fatalf("stijgen boven het plafond: %q", c)
		}
	}
}

func TestOpstijgenNietBevestigdDanLanden(t *testing.T) {
	cfg := armed()
	cfg.TakeoffTimeout = 300 * time.Millisecond
	r := newRig(t, cfg)
	r.ready()
	r.mock.SetSilent(true)
	start := time.Now()
	err := r.pilot.Takeoff(r.now, Weather{})
	if err == nil {
		t.Fatal("zonder bevestiging: fout verwacht")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("te lang gewacht")
	}
	eventually(t, "bij twijfel landen", func() bool { return r.mock.Count("land") >= 1 })
}

func TestParseRC(t *testing.T) {
	v, err := ParseRC("10 -20 0 5.4")
	if err != nil || v != [4]int{10, -20, 0, 5} {
		t.Fatalf("%v %v", v, err)
	}
	for _, bad := range []string{"", "1 2 3", "a b c d", "NaN 0 0 0"} {
		if _, err := ParseRC(bad); err == nil {
			t.Fatalf("%q moet falen", bad)
		}
	}
}

func TestStatusNaOpstijgenIsNietGeland(t *testing.T) {
	r := newRig(t, armed())
	r.ready()
	if err := r.pilot.Takeoff(r.now, Weather{}); err != nil {
		t.Fatal(err)
	}
	if s := r.pilot.Status(); !s.Flying || s.Mode == "landed" {
		t.Fatalf("vlak na opstijgen: %+v", s)
	}
}
