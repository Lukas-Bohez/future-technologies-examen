package tello

import (
	"net"
	"strings"
	"sync"
)

// Mock is een nep-Tello op een lokale UDP-poort. Hij antwoordt zoals de SDK 2.0
// ("ok" op commando's, niets op rc) en houdt bij wat hij kreeg. Voor tests en repetities.
type Mock struct {
	conn *net.UDPConn
	mu   sync.Mutex
	// Received bevat alle commando's in volgorde.
	received []string
	// Silent: de nep-drone antwoordt niet meer (verbinding weg).
	silent bool
	// Height in meter: gaat naar 0.8 bij takeoff, 0 bij land of emergency.
	height float64
	motors bool
}

func NewMock() (*Mock, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	m := &Mock{conn: conn}
	go m.serve()
	return m, nil
}

func (m *Mock) Addr() string { return m.conn.LocalAddr().String() }
func (m *Mock) Close() error { return m.conn.Close() }

func (m *Mock) SetSilent(s bool) {
	m.mu.Lock()
	m.silent = s
	m.mu.Unlock()
}

// Received geeft een kopie van de ontvangen commando's.
func (m *Mock) Received() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.received...)
}

// Count telt hoe vaak een commando (of prefix, bv. "rc ") binnenkwam.
func (m *Mock) Count(prefix string) int {
	n := 0
	for _, c := range m.Received() {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// State geeft hoogte en of de motoren draaien.
func (m *Mock) State() (height float64, motors bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.height, m.motors
}

func (m *Mock) serve() {
	buf := make([]byte, 1500)
	for {
		n, peer, err := m.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(string(buf[:n]))
		m.mu.Lock()
		m.received = append(m.received, cmd)
		switch {
		case cmd == "takeoff":
			m.height, m.motors = 0.8, true
		case cmd == "land", cmd == "emergency":
			m.height, m.motors = 0, false
		}
		silent := m.silent
		m.mu.Unlock()
		if silent || strings.HasPrefix(cmd, "rc ") {
			continue
		}
		_, _ = m.conn.WriteToUDP([]byte("ok"), peer)
	}
}
