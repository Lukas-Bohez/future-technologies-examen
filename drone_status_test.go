package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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
	r.droneStatus = &droneStatus{}
	m, err := telemetry.ParseState("h:0;bat:74;")
	if err != nil {
		t.Fatal(err)
	}
	r.droneStatus.store(m)
	if got := read(r); got["status"] != "ontvangen" || got["battery_percent"] != float64(74) || got["height_m"] != float64(0) {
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
