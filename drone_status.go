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
	mu     sync.RWMutex
	latest telemetry.Measurement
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
	status := &droneStatus{latest: telemetry.Measurement{Status: "onbekend", Reason: "wacht op telemetrie"}}
	go func() {
		defer conn.Close()
		if err := telemetry.Monitor(conn, peer, timeout, status.store); err != nil {
			status.store(telemetry.Measurement{Status: "onbekend", Reason: "UDP-ontvanger gestopt"})
			log.Printf("Tello State: %v", err)
		}
	}()
	return status
}

func (s *droneStatus) store(m telemetry.Measurement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latest = m
	return nil
}

func (s *droneStatus) serve(w http.ResponseWriter, _ *http.Request) {
	status := telemetry.Measurement{Status: "uitgeschakeld"}
	if s != nil {
		s.mu.RLock()
		status = s.latest
		s.mu.RUnlock()
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}
