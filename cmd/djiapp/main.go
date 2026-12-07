// Djiapp speelt de Android-app aan de DJI-zender, met een gesimuleerde Mini.
// Repetitie van de volledige DJI-route zonder telefoon of drone:
//
//	DJI_TOKEN=<token> go run . -dji-token "$DJI_TOKEN"
//	DJI_TOKEN=<token> go run ./cmd/djiapp
//
// Het token komt uit de omgeving, zodat het niet in de shellgeschiedenis belandt.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"

	"boswacht/internal/djiapp"
)

func main() {
	server := flag.String("server", "http://127.0.0.1:4175", "adres van de Go-server")
	battery := flag.Int("battery", 74, "batterij van de gesimuleerde Mini in procent")
	refuse := flag.Bool("refuse-motorstop", false, "bootst een DJI na die een motorstop in de lucht weigert")
	flag.Parse()
	token := os.Getenv("DJI_TOKEN")
	if len(token) < 16 {
		log.Fatal("zet DJI_TOKEN (minstens 16 tekens), hetzelfde als -dji-token van de server")
	}
	craft := djiapp.NewSimCraft(*battery, nil)
	craft.RefuseMotorStop = *refuse
	app := &djiapp.App{Server: *server, Token: token, Craft: craft, Log: func(s string) { log.Print(s) }}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	log.Printf("Gesimuleerde DJI Mini verbonden met %s (Ctrl+C om te stoppen)", *server)
	if err := app.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
