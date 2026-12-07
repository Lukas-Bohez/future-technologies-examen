package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"boswacht/internal/bridge"
	"boswacht/internal/telemetry"
)

// djiBridge is de HTTP-kant voor de Android-app met DJI MSDK V5 (zie docs/dji-bridge.md).
// De app praat niet vanuit een browser maar vanuit het lokale netwerk: daarom een geheim token.
type djiBridge struct {
	token  string
	link   *bridge.Bridge
	status *droneStatus
}

func startDJIPilot(token string, armed bool) (*hardwarePilot, error) {
	if len(token) < 16 {
		return nil, errors.New("-dji-token moet minstens 16 tekens hebben")
	}
	status := &droneStatus{latest: telemetry.Measurement{Status: "onbekend", Reason: "wacht op de DJI-app"}, timeout: 2 * time.Second}
	link := bridge.New()
	h := newHardwarePilot(link, "DJI-app (MSDK V5)", armed, status)
	h.dji = &djiBridge{token: token, link: link, status: status}
	return h, nil
}

type djiTelemetry struct {
	Battery *int     `json:"battery_percent"`
	Height  *float64 `json:"height_m"`
}

type djiAck struct {
	Seq   int    `json:"seq"`
	Reply string `json:"reply"`
}

func (d *djiBridge) authorized(r *http.Request) bool {
	got := r.Header.Get("Authorization")
	want := "Bearer " + d.token
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (d *djiBridge) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if !d.authorized(r) {
		http.Error(w, "token", http.StatusUnauthorized)
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/hardware/dji/telemetry":
		var t djiTelemetry
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&t) != nil ||
			t.Battery == nil || t.Height == nil || *t.Battery < 0 || *t.Battery > 100 ||
			math.IsNaN(*t.Height) || math.IsInf(*t.Height, 0) || *t.Height < -5 || *t.Height > 500 {
			http.Error(w, "telemetrie", http.StatusBadRequest)
			return
		}
		// Hoogte onder 0 (meetruis op de grond) telt als 0.
		h := math.Max(0, *t.Height)
		d.status.store(telemetry.Measurement{Status: "ontvangen", Battery: t.Battery, Height: &h})
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && r.URL.Path == "/api/hardware/dji/commands":
		wait := 10 * time.Second
		if s := r.URL.Query().Get("wait_ms"); s != "" {
			if ms, err := strconv.Atoi(s); err == nil && ms >= 0 && ms <= 25000 {
				wait = time.Duration(ms) * time.Millisecond
			}
		}
		json.NewEncoder(w).Encode(d.link.PollContext(r.Context(), time.Now(), wait))
	case r.Method == http.MethodPost && r.URL.Path == "/api/hardware/dji/ack":
		var a djiAck
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&a) != nil {
			http.Error(w, "ack", http.StatusBadRequest)
			return
		}
		if !d.link.Ack(a.Seq, a.Reply) {
			http.Error(w, "onbekend of verlopen commando", http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}
