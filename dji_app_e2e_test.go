package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"boswacht/internal/djiapp"
)

// De volledige DJI-route over echte HTTP: server, brug, piloot en de referentie-app
// met een gesimuleerde Mini. Zo zou de Android-app zich moeten gedragen.
func TestDJIRouteVanBeginTotEinde(t *testing.T) {
	hw, err := startDJIPilot(testToken, true)
	if err != nil {
		t.Fatal(err)
	}
	r := &room{sea: newSea(time.Now()), state: newFlight(4), clients: make(map[chan []byte]bool)}
	h := withHardware(r.handler(), hw)
	server := httptest.NewServer(h)
	defer server.Close()

	craft := djiapp.NewSimCraft(80, nil)
	app := &djiapp.App{Server: server.URL, Token: testToken, Craft: craft, Log: func(s string) { t.Log(s) }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- app.Run(ctx) }()
	defer func() {
		cancel()
		<-done
	}()

	waitFor(t, "telemetrie van de app", func() bool {
		req := httptest.NewRequest(http.MethodGet, "/api/hardware/pilot", nil)
		req.Host, req.RemoteAddr = "127.0.0.1:4175", "127.0.0.1:54000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), `"battery_percent":80`)
	})
	for _, step := range []string{"connect", "test-kill", "takeoff"} {
		if rec := post(t, h, "/api/hardware/pilot", `{"action":"`+step+`"}`, ""); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", step, rec.Code, rec.Body)
		}
	}
	if craft.Height() < 1 {
		t.Fatalf("de gesimuleerde Mini hoort te vliegen, hoogte %.2f", craft.Height())
	}
	if rec := post(t, h, "/api/hardware/pilot", `{"action":"kill"}`, ""); rec.Code != http.StatusOK {
		t.Fatalf("kill: %d %s", rec.Code, rec.Body)
	}
	waitFor(t, "noodstop bereikt de Mini", func() bool { return craft.Height() == 0 })
}

func TestDJITelefoonWegDanLanden(t *testing.T) {
	hw, err := startDJIPilot(testToken, true)
	if err != nil {
		t.Fatal(err)
	}
	r := &room{sea: newSea(time.Now()), state: newFlight(4), clients: make(map[chan []byte]bool)}
	h := withHardware(r.handler(), hw)
	server := httptest.NewServer(h)
	defer server.Close()

	craft := djiapp.NewSimCraft(80, nil)
	app := &djiapp.App{Server: server.URL, Token: testToken, Craft: craft}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- app.Run(ctx) }()
	defer func() {
		cancel()
		<-done
	}()
	waitFor(t, "telemetrie", func() bool { return hw.pilot.Status().Battery != nil })
	for _, step := range []string{"connect", "test-kill", "takeoff"} {
		if rec := post(t, h, "/api/hardware/pilot", `{"action":"`+step+`"}`, ""); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", step, rec.Code, rec.Body)
		}
	}
	// De telefoon verliest het toestel: geen telemetrie meer. De server moet landen
	// (en blijft "land" sturen); zodra de koppeling terug is, voert de app dat uit.
	craft.SetDisconnected(true)
	// Na 2 s zonder telemetrie meldt de server "onbekend".
	deadline := time.Now().Add(5 * time.Second)
	for hw.pilot.Status().Battery != nil {
		if time.Now().After(deadline) {
			t.Fatal("server ziet niet dat de telemetrie weg is")
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	craft.SetDisconnected(false)
	waitFor(t, "Mini landt na het herstel van de koppeling", func() bool { return craft.Height() == 0 })
}
