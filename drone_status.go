package main

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"boswacht/internal/telemetry"
)

type droneStatus struct {
	mu         sync.RWMutex
	latest     telemetry.Measurement
	receivedAt time.Time
	timeout    time.Duration
}

func listenForDrone(address, source string) (*droneStatus, error) {
	conn, peer, err := telemetry.Listen(address, source)
	if err != nil {
		return nil, err
	}
	log.Printf("Tello State op %s van %s", conn.LocalAddr(), peer)
	return watchDrone(conn, peer, 2*time.Second), nil
}

func watchDrone(conn *net.UDPConn, peer netip.Addr, timeout time.Duration) *droneStatus {
	status := &droneStatus{
		latest:  telemetry.Measurement{Status: "onbekend", Reason: "wacht op telemetrie"},
		timeout: timeout,
	}
	go func() {
		defer conn.Close()
		// Monitor loopt tot er een fout is, en geeft die dan altijd terug.
		err := telemetry.Monitor(conn, peer, timeout, status.store)
		status.store(telemetry.Measurement{Status: "onbekend", Reason: "UDP-ontvanger gestopt"})
		log.Printf("Tello State: %v", err)
	}()
	return status
}

func (s *droneStatus) store(m telemetry.Measurement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latest = m
	if m.Status == "ontvangen" {
		s.receivedAt = time.Now()
	}
	return nil
}

func (s *droneStatus) snapshot(now time.Time) telemetry.Measurement {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// Ook een vertraagde UDP-ontvanger mag geen verlopen velden publiceren.
	if s.latest.Status == "ontvangen" && now.Sub(s.receivedAt) >= s.timeout {
		return telemetry.Measurement{Status: "onbekend", Reason: "geen recente telemetrie"}
	}
	return s.latest
}

func (s *droneStatus) serve(w http.ResponseWriter, _ *http.Request) {
	status := telemetry.Measurement{Status: "uitgeschakeld"}
	if s != nil {
		status = s.snapshot(time.Now())
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}
