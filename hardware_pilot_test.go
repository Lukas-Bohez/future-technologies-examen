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
	req.Host, req.RemoteAddr = "127.0.0.1:4175", "127.0.0.1:54000"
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

func TestNoodstoppenBlijvenGescheiden(t *testing.T) {
	mock, h := hardwareRig(t, false)
	if rec := post(t, h, "/api/sea", `{"action":"stop","client":"scherm-1234"}`, ""); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	if rec := post(t, h, "/api/hardware/pilot", `{"action":"heartbeat"}`, ""); !strings.Contains(rec.Body.String(), `"killed":false`) {
		t.Fatal("simulatienoodstop bereikte hardware", rec.Body)
	}
	if rec := post(t, h, "/api/hardware/pilot", `{"action":"kill"}`, ""); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	waitFor(t, "hardwarestop niet verstuurd", func() bool { return mock.Count("emergency") >= 1 })
}

func TestHardwareVereistLokaalScherm(t *testing.T) {
	_, h := hardwareRig(t, true)
	for _, peer := range []struct{ remote, host string }{
		{"192.0.2.10:54000", "127.0.0.1:4175"},
		{"127.0.0.1:54000", "demo.example:4175"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/hardware/pilot", strings.NewReader(`{"action":"kill"}`))
		req.RemoteAddr, req.Host = peer.remote, peer.host
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatal(rec.Code, rec.Body)
		}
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

func TestHardwaretafelMetNepTello(t *testing.T) {
	hw, closeBench, err := startBenchMock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeBench)
	h := withHardware((&room{}).handler(), hw)
	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/hardware.html", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "bench-mode") {
		t.Fatalf("Hardwaretafel ontbreekt: %d", page.Code)
	}
	for _, step := range []string{"connect", "test-kill", "kill"} {
		rec := post(t, h, "/api/hardware/pilot", `{"action":"`+step+`"}`, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mock":true`) {
			t.Fatalf("%s: %d %s", step, rec.Code, rec.Body)
		}
	}
	if s := hw.pilot.Status(); s.Armed || !s.Killed || !s.KillTested || s.Battery == nil || *s.Battery != 74 {
		t.Fatalf("onverwachte oefentoestand: %+v", s)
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
