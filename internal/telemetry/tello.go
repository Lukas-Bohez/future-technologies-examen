// Package telemetry leest het Tello State-formaat.
package telemetry

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

type Measurement struct {
	Status  string   `json:"status"`
	Battery *int     `json:"battery_percent,omitempty"`
	Height  *float64 `json:"height_m,omitempty"`
	Reason  string   `json:"reason,omitempty"`
}

func ParseState(packet string) (Measurement, error) {
	values := make(map[string]int, 2)
	for _, field := range strings.Split(strings.TrimSpace(packet), ";") {
		key, value, ok := strings.Cut(field, ":")
		if !ok || (key != "bat" && key != "h") {
			continue
		}
		if _, duplicate := values[key]; duplicate {
			return Measurement{}, fmt.Errorf("dubbel veld %s", key)
		}
		number, err := strconv.Atoi(value)
		if err != nil {
			return Measurement{}, fmt.Errorf("ongeldig veld %s", key)
		}
		values[key] = number
	}
	battery, hasBattery := values["bat"]
	heightCM, hasHeight := values["h"]
	if !hasBattery || !hasHeight || battery < 0 || battery > 100 {
		return Measurement{}, errors.New("hoogte of batterij ontbreekt of valt buiten bereik")
	}
	heightM := float64(heightCM) / 100
	return Measurement{Status: "ontvangen", Battery: &battery, Height: &heightM}, nil
}

// Monitor leest Tello State-pakketten van source en geeft elke meting door aan
// publish. Blijft de telemetrie langer dan timeout weg, dan meldt Monitor één
// keer "onbekend". Monitor stopt enkel bij een fout, en geeft die altijd terug
// (nooit nil).
func Monitor(conn *net.UDPConn, source netip.Addr, timeout time.Duration, publish func(Measurement) error) error {
	// Lees een volledig IPv4-datagram. Een te kleine buffer kan op Windows
	// een leesfout geven voordat we het pakket op lengte kunnen afkeuren.
	var packet [65536]byte
	const maxStateBytes = 1500
	deadline := time.Now().Add(timeout)
	reported := false
	for {
		if err := conn.SetReadDeadline(deadline); err != nil {
			return err
		}
		n, peer, err := conn.ReadFromUDPAddrPort(packet[:])
		if err != nil {
			if !errors.Is(err, os.ErrDeadlineExceeded) {
				return err
			}
			if !reported {
				if err := publish(Measurement{Status: "onbekend", Reason: "geen recente telemetrie"}); err != nil {
					return err
				}
				reported = true
			}
			deadline = time.Now().Add(timeout)
			continue
		}
		if peer.Addr().Unmap() != source || n >= maxStateBytes {
			continue
		}
		value, err := ParseState(string(packet[:n]))
		if err != nil {
			continue
		}
		deadline, reported = time.Now().Add(timeout), false
		if err := publish(value); err != nil {
			return err
		}
	}
}

func Listen(address string, source string) (*net.UDPConn, netip.Addr, error) {
	peer, err := netip.ParseAddr(source)
	if err != nil || !peer.Unmap().Is4() {
		return nil, netip.Addr{}, errors.New("geef een geldig IPv4-adres voor de telemetriezender")
	}
	local, err := net.ResolveUDPAddr("udp4", address)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	conn, err := net.ListenUDP("udp4", local)
	return conn, peer.Unmap(), err
}
