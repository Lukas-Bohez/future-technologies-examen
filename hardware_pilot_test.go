package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"boswacht/internal/telemetry"
	"boswacht/internal/tello"
)

func hardwareRig(t *testing.T, armed bool) (*tello.Mock, http.Handler) {
	t.Helper()
	mock, err := tello.NewMock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mock.Close() })
	battery, height := 80, 0.0
	status := &droneStatus{timeout: time.Hour, receivedAt: time.Now(),
		latest: telemetry.Measurement{Status: "ontvangen", Battery: &battery, Height: &height}}
	hw, err := startHardwarePilot(mock.Addr(), armed, status)
	if err != nil {
		t.Fatal(err)
	}
	r := &room{sea: newSea(time.Now()), state: newFlight(4), clients: make(map[chan []byte]bool)}
	return mock, withHardware(r.handler(), hw)
}

func post(t *testing.T, h http.Handler, path, body string, origin string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for k := 0; k < 200; k++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestHardwarePilotVolgorde(t *testing.T) {
	mock, h := hardwareRig(t, true)
	// Opstijgen voor de noodstoptest: geweigerd, en de drone hoort niets.
	post(t, h, "/api/hardware/pilot", `{"action":"connect"}`, "")
	if rec := post(t, h, "/api/hardware/pilot", `{"action":"takeoff"}`, ""); rec.Code != http.StatusConflict {
		t.Fatalf("takeoff zonder noodstoptest: %d %s", rec.Code, rec.Body)
	}
	if mock.Count("takeoff") != 0 {
		t.Fatal("takeoff bereikte de drone")
	}
	if rec := post(t, h, "/api/hardware/pilot", `{"action":"test-kill"}`, ""); rec.Code != http.StatusOK {
		t.Fatalf("noodstoptest: %d %s", rec.Code, rec.Body)
	}
	if rec := post(t, h, "/api/hardware/pilot", `{"action":"takeoff"}`, ""); rec.Code != http.StatusOK {
		t.Fatalf("takeoff: %d %s", rec.Code, rec.Body)
	}
	var s tello.Status
	json.NewDecoder(post(t, h, "/api/hardware/pilot", `{"action":"heartbeat"}`, "").Body).Decode(&s)
	if !s.Flying || !s.KillTested {
		t.Fatalf("status %+v", s)
	}
}

func TestBrowserNoodstopStoptOokDeEchteDrone(t *testing.T) {
	for _, path := range []string{"/api/sea", "/api/action"} {
		t.Run(path, func(t *testing.T) {
			mock, h := hardwareRig(t, false)
			post(t, h, path, `{"action":"stop","client":"scherm-1234"}`, "")
			waitFor(t, "emergency niet verstuurd", func() bool { return mock.Count("emergency") >= 1 })
		})
	}
}

func TestNoodstopVanAndereSiteTeltNiet(t *testing.T) {
	mock, h := hardwareRig(t, false)
	post(t, h, "/api/sea", `{"action":"stop"}`, "https://evil.example")
	if rec := post(t, h, "/api/hardware/pilot", `{"action":"kill"}`, "https://evil.example"); rec.Code != http.StatusForbidden {
		t.Fatalf("vreemde herkomst: %d", rec.Code)
	}
	time.Sleep(50 * time.Millisecond)
	if mock.Count("emergency") != 0 {
		t.Fatal("een andere site mag de drone niet bedienen")
	}
}

func TestHardwareUitgeschakeld(t *testing.T) {
	r := &room{sea: newSea(time.Now()), state: newFlight(4), clients: make(map[chan []byte]bool)}
	h := withHardware(r.handler(), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/hardware/pilot", nil))
	if !strings.Contains(rec.Body.String(), "uitgeschakeld") {
		t.Fatalf("%s", rec.Body)
	}
}

func TestOnbekendeOpdracht(t *testing.T) {
	_, h := hardwareRig(t, true)
	for _, body := range []string{`{"action":"flip"}`, `{"action":"rc","rc":"1 2"}`, `{"action":"weather","wind_mps":-3}`} {
		if rec := post(t, h, "/api/hardware/pilot", body, ""); rec.Code != http.StatusConflict {
			t.Fatalf("%s: %d", body, rec.Code)
		}
	}
}
