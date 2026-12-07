package main

import (
	"fmt"
	"io"
	"net"
	"net/netip"
	"time"
)

// De demo stuurt alleen synthetische meetpakketten naar deze computer.
func runDemo(target string, status io.Writer, wait func(time.Duration)) error {
	address, err := netip.ParseAddrPort(target)
	if err != nil || address.Addr() != netip.MustParseAddr("127.0.0.1") || address.Port() == 0 {
		return fmt.Errorf("gebruik een loopback-adres zoals 127.0.0.1:8890")
	}
	conn, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(address))
	if err != nil {
		return err
	}
	defer conn.Close()

	const interval = 250 * time.Millisecond
	phases := []struct {
		label   string
		packet  string
		samples int
	}{
		{"Normale batterij", "h:0;bat:74;", 12},
		{"Lage batterij", "h:0;bat:15;", 12},
		{"Signaal valt weg", "", 16},
		{"Signaal keert terug", "h:0;bat:14;", 12},
	}
	for _, phase := range phases {
		fmt.Fprintln(status, phase.label)
		for i := 0; i < phase.samples; i++ {
			if phase.packet != "" {
				if _, err := conn.Write([]byte(phase.packet)); err != nil {
					return err
				}
			}
			wait(interval)
		}
	}
	return nil
}
