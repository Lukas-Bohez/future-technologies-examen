package djiapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newApp(t *testing.T) (*App, *SimCraft, *time.Time) {
	t.Helper()
	now := time.Unix(1_800_000_000, 0)
	clock := func() time.Time { return now }
	craft := NewSimCraft(80, clock)
	return &App{Craft: craft, Now: clock}, craft, &now
}

func deadline(now time.Time, d time.Duration) int64 { return now.Add(d).UnixMilli() }

func TestOpstijgenEnkelVoorDeDeadline(t *testing.T) {
	app, craft, now := newApp(t)
	if r := app.Execute(Cmd{Seq: 1, Cmd: "takeoff", NeedAck: true}); r != "error deadline verstreken" {
		t.Fatalf("zonder deadline: %q", r)
	}
	if r := app.Execute(Cmd{Seq: 2, Cmd: "takeoff", NeedAck: true, DeadlineUnixMS: deadline(*now, -time.Millisecond)}); r != "error deadline verstreken" {
		t.Fatalf("te laat: %q", r)
	}
	if r := app.Execute(Cmd{Seq: 2, Cmd: "takeoff", NeedAck: true, DeadlineUnixMS: now.UnixMilli()}); r != "error deadline verstreken" {
		t.Fatalf("precies op de deadline geweigerd verwacht: %q", r)
	}
	if craft.Height() != 0 {
		t.Fatal("een verlopen opstijgcommando mocht niets doen")
	}
	if r := app.Execute(Cmd{Seq: 3, Cmd: "takeoff", NeedAck: true, DeadlineUnixMS: deadline(*now, time.Second)}); r != "ok" {
		t.Fatalf("op tijd: %q", r)
	}
	if craft.Height() == 0 {
		t.Fatal("hoort te vliegen")
	}
}

func TestServerWegLandtLokaalEnVergrendeltBesturing(t *testing.T) {
	var phase atomic.Int32
	acks := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/hardware/dji/telemetry":
			w.WriteHeader(http.StatusNoContent)
		case "/api/hardware/dji/commands":
			switch {
			case phase.CompareAndSwap(0, 1):
				json.NewEncoder(w).Encode([]Cmd{{Seq: 1, Cmd: "takeoff", NeedAck: true, DeadlineUnixMS: time.Now().Add(time.Second).UnixMilli()}})
			case phase.CompareAndSwap(2, 3):
				json.NewEncoder(w).Encode([]Cmd{{Seq: 2, Cmd: "takeoff", NeedAck: true, DeadlineUnixMS: time.Now().Add(time.Second).UnixMilli()}})
			default:
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		case "/api/hardware/dji/ack":
			var body struct{ Reply string }
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			acks <- body.Reply
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	craft := NewSimCraft(80, nil)
	app := &App{Server: server.URL, Craft: craft}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	defer func() { cancel(); <-done }()
	expectAck := func(expected string) {
		t.Helper()
		select {
		case reply := <-acks:
			if reply != expected {
				t.Fatalf("antwoord %q, verwacht %q", reply, expected)
			}
		case <-time.After(4 * time.Second):
			t.Fatalf("antwoord %q ontbreekt", expected)
		}
	}
	expectAck("ok")
	if craft.Height() <= 0 {
		t.Fatal("nepdrone is niet opgestegen")
	}
	end := time.Now().Add(4 * time.Second)
	for craft.Height() > 0 && time.Now().Before(end) {
		time.Sleep(10 * time.Millisecond)
	}
	if craft.Height() != 0 {
		t.Fatal("nepdrone is niet lokaal geland tijdens de serverstoring")
	}
	phase.Store(2)
	expectAck("error besturing vergrendeld na verbindingsverlies")
	if craft.Height() != 0 {
		t.Fatal("nepdrone is opnieuw opgestegen na herstel")
	}
}

func TestVerlopenStickstandWordtOvergeslagen(t *testing.T) {
	app, craft, now := newApp(t)
	app.Execute(Cmd{Seq: 1, Cmd: "takeoff", NeedAck: true, DeadlineUnixMS: deadline(*now, time.Second)})
	app.Execute(Cmd{Seq: 2, Cmd: "rc 0 0 100 0", DeadlineUnixMS: deadline(*now, -time.Millisecond)})
	*now = now.Add(time.Second)
	if h := craft.Height(); h != 1.2 {
		t.Fatalf("verlopen rc mocht de hoogte niet veranderen: %.2f", h)
	}
	app.Execute(Cmd{Seq: 3, Cmd: "rc 0 0 500 0", DeadlineUnixMS: deadline(*now, time.Second)})
	*now = now.Add(time.Second)
	if h := craft.Height(); h < 3.1 || h > 3.3 {
		t.Fatalf("rc begrensd tot 100 = 2 m/s, hoogte %.2f", h)
	}
}

func TestMotorstopGeweigerdDanLanden(t *testing.T) {
	app, craft, now := newApp(t)
	craft.RefuseMotorStop = true
	app.Execute(Cmd{Seq: 1, Cmd: "takeoff", NeedAck: true, DeadlineUnixMS: deadline(*now, time.Second)})
	r := app.Execute(Cmd{Seq: 2, Cmd: "emergency", NeedAck: true})
	if r != "error motorstop geweigerd, landing gestart" {
		t.Fatalf("antwoord %q", r)
	}
	if craft.Height() != 0 {
		t.Fatal("na een geweigerde motorstop hoort de drone te landen")
	}
}

func TestNoodstopZonderDeadlineWerktAltijd(t *testing.T) {
	app, craft, now := newApp(t)
	app.Execute(Cmd{Seq: 1, Cmd: "takeoff", NeedAck: true, DeadlineUnixMS: deadline(*now, time.Second)})
	if r := app.Execute(Cmd{Seq: 2, Cmd: "emergency", NeedAck: true}); r != "ok" {
		t.Fatalf("%q", r)
	}
	if craft.Height() != 0 {
		t.Fatal("motoren uit")
	}
}

func TestNietGekoppeld(t *testing.T) {
	app, craft, _ := newApp(t)
	craft.Disconnected = true
	if r := app.Execute(Cmd{Seq: 1, Cmd: "command", NeedAck: true}); r != "error toestel niet gekoppeld" {
		t.Fatalf("%q", r)
	}
	if err := app.SendTelemetry(context.Background()); err == nil {
		t.Fatal("zonder toestel geen telemetrie sturen")
	}
}

func TestOnbekendOfOngeldig(t *testing.T) {
	app, _, now := newApp(t)
	if r := app.Execute(Cmd{Seq: 1, Cmd: "flip", NeedAck: true}); r != "error onbekend commando" {
		t.Fatalf("%q", r)
	}
	if r := app.Execute(Cmd{Seq: 2, Cmd: "rc a b c d", NeedAck: true, DeadlineUnixMS: deadline(*now, time.Second)}); r != "error ongeldige rc" {
		t.Fatalf("%q", r)
	}
	if r := app.Execute(Cmd{Seq: 3, Cmd: "rc 1 2 3 4", DeadlineUnixMS: deadline(*now, time.Second)}); r != "" {
		t.Fatalf("rc zonder ack hoort geen antwoord te geven: %q", r)
	}
}
