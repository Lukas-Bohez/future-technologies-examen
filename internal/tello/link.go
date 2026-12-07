// Package tello stuurt een Ryze Tello EDU via de Tello SDK 2.0 (UDP-tekstcommando's).
//
// Commando's gaan naar poort 8889 van de drone (standaard 192.168.10.1). De drone
// antwoordt "ok", "error" of een waarde, zonder volgnummer. Daarom staat er maar
// één commando met antwoord tegelijk uit. De noodstop wacht nergens op.
package tello

import (
	"errors"
	"net"
	"strings"
	"sync"
	"time"
)

// DefaultAddr is het adres van een Tello in zijn eigen wifi-netwerk.
const DefaultAddr = "192.168.10.1:8889"

// Link is wat de piloot van de verbinding nodig heeft. In tests is dat een nep-Tello.
type Link interface {
	// Command wacht op het antwoord. Een optionele guard controleert en
	// verstuurt het pakket onder het slot van de piloot, vrij vóór het wachten.
	Command(cmd string, timeout time.Duration, guard func(send func() error) error) (string, error)
	// Fire stuurt zonder te wachten (rc, emergency).
	Fire(cmd string) error
	Close() error
}

// ErrNoReply betekent: geen antwoord binnen de tijd. Voor de piloot telt dat als "mislukt".
var ErrNoReply = errors.New("geen antwoord van de drone")

// UDPLink is de echte verbinding.
type UDPLink struct {
	conn    *net.UDPConn
	replies chan string
	mu      sync.Mutex // één commando met antwoord tegelijk
}

// Dial opent een UDP-socket naar de drone. local mag leeg zijn (willekeurige poort).
func Dial(local, drone string) (*UDPLink, error) {
	raddr, err := net.ResolveUDPAddr("udp4", drone)
	if err != nil {
		return nil, err
	}
	var laddr *net.UDPAddr
	if local != "" {
		if laddr, err = net.ResolveUDPAddr("udp4", local); err != nil {
			return nil, err
		}
	}
	conn, err := net.DialUDP("udp4", laddr, raddr)
	if err != nil {
		return nil, err
	}
	l := &UDPLink{conn: conn, replies: make(chan string, 8)}
	go l.read()
	return l, nil
}

func (l *UDPLink) read() {
	buf := make([]byte, 1500)
	for {
		n, err := l.conn.Read(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				close(l.replies)
				return
			}
			continue
		}
		select {
		case l.replies <- strings.TrimSpace(string(buf[:n])):
		default: // niemand wacht: oud antwoord weggooien
		}
	}
}

func (l *UDPLink) Command(cmd string, timeout time.Duration, guard func(send func() error) error) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// Verouderde antwoorden (bv. van een rc of noodstop) eerst wegwerken.
	for drained := false; !drained; {
		select {
		case _, ok := <-l.replies:
			if !ok {
				return "", net.ErrClosed
			}
		default:
			drained = true
		}
	}
	send := func() error { return l.Fire(cmd) }
	var err error
	if guard == nil {
		err = send()
	} else {
		err = guard(send)
	}
	if err != nil {
		return "", err
	}
	select {
	case r, ok := <-l.replies:
		if !ok {
			return "", net.ErrClosed
		}
		return r, nil
	case <-time.After(timeout):
		return "", ErrNoReply
	}
}

func (l *UDPLink) Fire(cmd string) error {
	_, err := l.conn.Write([]byte(cmd))
	return err
}

func (l *UDPLink) Close() error { return l.conn.Close() }
