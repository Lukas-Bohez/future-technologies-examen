package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"boswacht/internal/telemetry"
)

func TestHardwareStatusRoute(t *testing.T) {
	read := func(r *room) map[string]any {
		t.Helper()
		out := httptest.NewRecorder()
		r.handler().ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/api/hardware/telemetry", nil))
		if out.Code != http.StatusOK || out.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("onverwacht antwoord: %+v", out.Result())
		}
		var data map[string]any
		if err := json.Unmarshal(out.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	r := &room{}
	if got := read(r); got["status"] != "uitgeschakeld" {
		t.Fatal(got)
	}
	r.droneStatus = &droneStatus{timeout: 2 * time.Second}
	m, err := telemetry.ParseState("h:0;bat:74;")
	if err != nil {
		t.Fatal(err)
	}
	r.droneStatus.store(m)
	if got := read(r); got["status"] != "ontvangen" || got["battery_percent"] != float64(74) || got["height_m"] != float64(0) {
		t.Fatal(got)
	}
	// De route wist oude waarden ook als de UDP-ontvanger nog geen timeout meldde.
	r.droneStatus.receivedAt = time.Now().Add(-3 * time.Second)
	if got := read(r); got["status"] != "onbekend" || got["battery_percent"] != nil || got["height_m"] != nil {
		t.Fatal(got)
	}
	r.droneStatus.store(telemetry.Measurement{Status: "onbekend", Reason: "geen recente telemetrie"})
	if got := read(r); got["status"] != "onbekend" || got["battery_percent"] != nil || got["height_m"] != nil {
		t.Fatal(got)
	}
	out := httptest.NewRecorder()
	r.handler().ServeHTTP(out, httptest.NewRequest(http.MethodPost, "/api/hardware/telemetry", nil))
	if out.Code < 400 {
		t.Fatalf("POST onverwacht aanvaard: %d", out.Code)
	}
}

func TestHardwareStatusVanUDPtotHTTP(t *testing.T) {
	conn, peer, err := telemetry.Listen("127.0.0.1:0", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sender, err := net.DialUDP("udp4", nil, conn.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	const expiry = 350 * time.Millisecond
	handler := (&room{droneStatus: watchDrone(conn, peer, expiry)}).handler()
	send := func(packet string) {
		t.Helper()
		if _, err := sender.Write([]byte(packet)); err != nil {
			t.Fatal(err)
		}
	}
	waitFor := func(want string) telemetry.Measurement {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/api/hardware/telemetry", nil))
			var data telemetry.Measurement
			if err := json.Unmarshal(out.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			if data.Status == want {
				return data
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("status %q ontbreekt", want)
		return telemetry.Measurement{}
	}
	send("bat:74;h:120;")
	m := waitFor("ontvangen")
	if m.Battery == nil || *m.Battery != 74 || m.Height == nil || *m.Height != 1.2 {
		t.Fatalf("onverwachte eerste meting: %+v", m)
	}
	m = waitFor("onbekend")
	if m.Battery != nil || m.Height != nil {
		t.Fatalf("verouderde waarden blijven zichtbaar: %+v", m)
	}
	send("bat:14;h:0;")
	m = waitFor("ontvangen")
	if m.Battery == nil || *m.Battery != 14 || m.Height == nil || *m.Height != 0 {
		t.Fatalf("onverwachte meting na herstel: %+v", m)
	}
}
