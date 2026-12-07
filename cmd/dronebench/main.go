// Dronebench ontvangt Tello EDU-telemetrie en schrijft metingen als JSON.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

type measurement struct {
	Status  string   `json:"status"`
	Battery *int     `json:"battery_percent,omitempty"`
	Height  *float64 `json:"height_m,omitempty"`
	Reason  string   `json:"reason,omitempty"`
}

func parseState(packet string) (measurement, error) {
	values := make(map[string]int, 2)
	for _, field := range strings.Split(strings.TrimSpace(packet), ";") {
		key, value, ok := strings.Cut(field, ":")
		if !ok || (key != "bat" && key != "h") {
			continue
		}
		if _, duplicate := values[key]; duplicate {
			return measurement{}, fmt.Errorf("dubbel veld %s", key)
		}
		number, err := strconv.Atoi(value)
		if err != nil {
			return measurement{}, fmt.Errorf("ongeldig veld %s", key)
		}
		values[key] = number
	}
	battery, hasBattery := values["bat"]
	heightCM, hasHeight := values["h"]
	if !hasBattery || !hasHeight || battery < 0 || battery > 100 {
		return measurement{}, errors.New("hoogte of batterij ontbreekt of valt buiten bereik")
	}
	heightM := float64(heightCM) / 100
	return measurement{Status: "ontvangen", Battery: &battery, Height: &heightM}, nil
}

func monitor(conn *net.UDPConn, source netip.Addr, timeout time.Duration, publish func(measurement) error) error {
	var packet [1500]byte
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
				if err := publish(measurement{Status: "onbekend", Reason: "geen recente telemetrie"}); err != nil {
					return err
				}
				reported = true
			}
			deadline = time.Now().Add(timeout)
			continue
		}
		if peer.Addr().Unmap() != source || n == len(packet) {
			continue
		}
		value, err := parseState(string(packet[:n]))
		if err != nil {
			continue
		}
		deadline, reported = time.Now().Add(timeout), false
		if err := publish(value); err != nil {
			return err
		}
	}
}

func main() {
	listen := flag.String("listen", "127.0.0.1:8890", "lokaal UDP-adres voor Tello State")
	source := flag.String("source", "127.0.0.1", "IP-adres van de toegestane telemetriezender")
	replay := flag.String("sample", "", "lees één opgeslagen Tello State-pakket van schijf")
	flag.Parse()
	out := json.NewEncoder(os.Stdout)
	if *replay != "" {
		packet, err := os.ReadFile(*replay)
		if err != nil {
			log.Fatal(err)
		}
		value, err := parseState(string(packet))
		if err != nil {
			log.Fatal(err)
		}
		if err := out.Encode(value); err != nil {
			log.Fatal(err)
		}
		return
	}
	peer, err := netip.ParseAddr(*source)
	if err != nil {
		log.Fatal(err)
	}
	address, err := net.ResolveUDPAddr("udp4", *listen)
	if err != nil {
		log.Fatal(err)
	}
	conn, err := net.ListenUDP("udp4", address)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	log.Printf("Ontvangt Tello State op %s van %s", conn.LocalAddr(), peer)
	if err := monitor(conn, peer.Unmap(), 2*time.Second, func(m measurement) error { return out.Encode(m) }); err != nil {
		log.Fatal(err)
	}
}
