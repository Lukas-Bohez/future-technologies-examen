package main

// De Golfwacht-module (ESP32) praat met Getij via een aparte brug:
// hardware/brug, met een eigen Go-module voor de seriële poort. Zo blijft de
// server zelf zonder externe pakketten.
//
// Getij start die brug zelf, in hetzelfde venster:
//   - staat golfwacht-brug(.exe) naast Getij, dan die;
//   - anders de brug die een release-build met -tags golfwacht meebrengt
//     (golfwacht_embed.go). Die komt eenmalig in de gebruikerscache.
//
// Zonder module stopt de brug met een melding en speelt Getij gewoon verder.
// Sluit je het venster, dan stopt de brug mee.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// ingebouwdeBrug is de brug uit een release-build; leeg in een gewone build.
var ingebouwdeBrug []byte

// brugServer is het adres waarop de brug deze server bereikt: altijd lokaal.
func brugServer(listenAddr string) string {
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		port = "4175"
	}
	return "http://127.0.0.1:" + port
}

// brugArgs zijn de opties voor de brug. module: usb (standaard) of wifi.
func brugArgs(listenAddr, module string) []string {
	args := []string{"-server", brugServer(listenAddr)}
	if module == "wifi" {
		args = append(args, "-wifi", ":4210")
	}
	return args
}

func brugNaam() string {
	if runtime.GOOS == "windows" {
		return "golfwacht-brug.exe"
	}
	return "golfwacht-brug"
}

// vindBrug geeft het pad van de brug, of "" als deze build er geen heeft.
func vindBrug() (string, error) {
	if exe, err := os.Executable(); err == nil {
		naast := filepath.Join(filepath.Dir(exe), brugNaam())
		if _, err := os.Stat(naast); err == nil {
			return naast, nil
		}
	}
	if len(ingebouwdeBrug) == 0 {
		return "", nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	som := sha256.Sum256(ingebouwdeBrug)
	pad := filepath.Join(cache, "Getij", "golfwacht-brug-"+hex.EncodeToString(som[:6])+filepath.Ext(brugNaam()))
	if info, err := os.Stat(pad); err == nil && info.Size() == int64(len(ingebouwdeBrug)) {
		return pad, nil
	}
	if err := os.MkdirAll(filepath.Dir(pad), 0o755); err != nil {
		return "", err
	}
	tijdelijk := pad + ".tmp"
	if err := os.WriteFile(tijdelijk, ingebouwdeBrug, 0o755); err != nil {
		return "", err
	}
	return pad, os.Rename(tijdelijk, pad)
}

// startGolfwacht start de brug naar de module. module "uit" doet niets.
func startGolfwacht(listenAddr, module string) {
	if module == "uit" {
		return
	}
	if module != "usb" && module != "wifi" {
		log.Printf("golfwacht: onbekende -module %q (usb, wifi of uit); de module blijft uit", module)
		return
	}
	pad, err := vindBrug()
	if err != nil {
		log.Printf("golfwacht: brug klaarzetten lukte niet: %v", err)
		return
	}
	if pad == "" {
		return // gewone build zonder brug: start.cmd start hem apart
	}
	cmd := exec.Command(pad, brugArgs(listenAddr, module)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		log.Printf("golfwacht: brug starten lukte niet: %v", err)
		return
	}
	log.Printf("golfwacht: brug gestart (%s)", module)
	go func() {
		err := cmd.Wait()
		log.Print(fmt.Sprintf("golfwacht: brug gestopt (%v). Getij speelt verder zonder module; steek de module in en herstart Getij.", err))
	}()
}
