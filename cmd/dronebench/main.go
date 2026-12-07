// Dronebench ontvangt Tello EDU-telemetrie en schrijft metingen als JSON.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"
	"time"

	"boswacht/internal/telemetry"
)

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
		value, err := telemetry.ParseState(string(packet))
		if err != nil {
			log.Fatal(err)
		}
		if err := out.Encode(value); err != nil {
			log.Fatal(err)
		}
		return
	}
	conn, peer, err := telemetry.Listen(*listen, *source)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	log.Printf("Ontvangt Tello State op %s van %s", conn.LocalAddr(), peer)
	if err := telemetry.Monitor(conn, peer, 2*time.Second, func(m telemetry.Measurement) error { return out.Encode(m) }); err != nil {
		log.Fatal(err)
	}
}
