package telemetry

import (
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestTelemetrie(t *testing.T) {
	m, err := ParseState("pitch:0;tof:20;h:120;bat:0;baro:123.9;\r\n")
	if err != nil || *m.Height != 1.2 || *m.Battery != 0 {
		t.Fatalf("%+v %v", m, err)
	}
	for _, bad := range []string{"h:4;", "h:4;bat:102;", "h:4;bat:10;bat:9;", "h:NaN;bat:20;"} {
		if _, err := ParseState(bad); err == nil {
			t.Fatalf("geaccepteerd: %s", bad)
		}
	}
}

func TestUDPVerliesVerbergtOudeMeting(t *testing.T) {
	receiver, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	sender, err := net.DialUDP("udp4", nil, receiver.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	oversized := "bat:99;h:0;" + strings.Repeat("x", 2000)
	if _, err := sender.Write([]byte(oversized)); err != nil {
		t.Fatal(err)
	}
	if _, err := sender.Write([]byte("bat:65;h:12;")); err != nil {
		t.Fatal(err)
	}
	if _, err := sender.Write([]byte("bat:ongeldig;h:0;")); err != nil {
		t.Fatal(err)
	}
	done := errors.New("proef klaar")
	var results []Measurement
	err = Monitor(receiver, netip.MustParseAddr("127.0.0.1"), 30*time.Millisecond, func(m Measurement) error {
		results = append(results, m)
		if len(results) == 2 {
			return done
		}
		return nil
	})
	if !errors.Is(err, done) || len(results) != 2 || results[0].Status != "ontvangen" ||
		results[0].Battery == nil || *results[0].Battery != 65 || results[1].Status != "onbekend" ||
		results[1].Battery != nil || results[1].Height != nil {
		t.Fatalf("%+v %v", results, err)
	}
}
