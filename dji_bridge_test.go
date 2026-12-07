package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"boswacht/internal/bridge"
)

const testToken = "proef-token-0123456789"

// fakeApp speelt de Android-app: telemetrie sturen, commando's ophalen en bevestigen.
type fakeApp struct {
	t       *testing.T
	h       http.Handler
	mu      sync.Mutex
	height  float64
	battery int
	got     []string
	stop    chan struct{}
}

func (a *fakeApp) req(method, path, body string, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

func (a *fakeApp) sendTelemetry() {
	a.mu.Lock()
	body, _ := json.Marshal(map[string]any{"battery_percent": a.battery, "height_m": a.height})
	a.mu.Unlock()
	a.req(http.MethodPost, "/api/hardware/dji/telemetry", string(body), testToken)
}

func (a *fakeApp) run() {
	for {
		select {
		case <-a.stop:
			return
		default:
		}
		a.sendTelemetry()
		rec := a.req(http.MethodGet, "/api/hardware/dji/commands?wait_ms=50", "", testToken)
		var cmds []bridge.Cmd
		json.NewDecoder(rec.Body).Decode(&cmds)
		for _, c := range cmds {
			a.mu.Lock()
			a.got = append(a.got, c.Cmd)
			switch c.Cmd {
			case "takeoff":
				a.height = 1.2
			case "land", "emergency":
				a.height = 0
			}
			a.mu.Unlock()
			if c.NeedAck {
				a.req(http.MethodPost, "/api/hardware/dji/ack", `{"seq":`+itoa(c.Seq)+`,"reply":"ok"}`, testToken)
			}
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func (a *fakeApp) count(cmd string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, c := range a.got {
		if c == cmd {
			n++
		}
	}
	return n
}

func djiRig(t *testing.T, armed bool) (*fakeApp, http.Handler) {
	t.Helper()
	hw, err := startDJIPilot(testToken, armed)
	if err != nil {
		t.Fatal(err)
	}
	r := &room{sea: newSea(time.Now()), state: newFlight(4), clients: make(map[chan []byte]bool)}
	h := withHardware(r.handler(), hw)
	app := &fakeApp{t: t, h: h, battery: 90, stop: make(chan struct{})}
	go app.run()
	t.Cleanup(func() { close(app.stop) })
	return app, h
}

func TestDJIZelfdeVolgordeAlsTello(t *testing.T) {
	app, h := djiRig(t, true)
	waitFor(t, "telemetrie", func() bool {
		// Status vragen mag enkel vanaf de servercomputer zelf.
		req := httptest.NewRequest(http.MethodGet, "/api/hardware/pilot", nil)
		req.Host, req.RemoteAddr = "127.0.0.1:4175", "127.0.0.1:54000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return strings.Contains(rec.Body.String(), `"battery_percent":90`)
	})
	for _, step := range []string{"connect", "test-kill", "takeoff"} {
		if rec := post(t, h, "/api/hardware/pilot", `{"action":"`+step+`"}`, ""); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", step, rec.Code, rec.Body)
		}
	}
	if app.count("takeoff") != 1 {
		t.Fatal("de app kreeg geen takeoff")
	}
	// De simulatienoodstop blijft apart; de hardwarenoodstop moet de DJI-app wel bereiken.
	if rec := post(t, h, "/api/hardware/pilot", `{"action":"kill"}`, ""); rec.Code != http.StatusOK {
		t.Fatalf("kill: %d %s", rec.Code, rec.Body)
	}
	waitFor(t, "hardwarenoodstop bereikt de DJI-app", func() bool { return app.count("emergency") >= 2 })
}

func TestDJIZonderTokenGeweigerd(t *testing.T) {
	app, _ := djiRig(t, true)
	for _, path := range []string{"/api/hardware/dji/commands", "/api/hardware/dji/telemetry", "/api/hardware/dji/ack"} {
		if rec := app.req(http.MethodPost, path, `{}`, "fout-token-0123456789"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: %d", path, rec.Code)
		}
	}
}

func TestDJIOngeldigeTelemetrie(t *testing.T) {
	app, _ := djiRig(t, true)
	for _, body := range []string{`{"battery_percent":120,"height_m":1}`, `{"height_m":1}`, `{"battery_percent":50,"height_m":9999}`} {
		if rec := app.req(http.MethodPost, "/api/hardware/dji/telemetry", body, testToken); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", body, rec.Code)
		}
	}
}

func TestDJIKortTokenGeweigerd(t *testing.T) {
	if _, err := startDJIPilot("kort", false); err == nil {
		t.Fatal("een kort token mag niet")
	}
}
