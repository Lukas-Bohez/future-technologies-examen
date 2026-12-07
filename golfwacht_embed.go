//go:build golfwacht

package main

// Release-build met de Golfwacht-brug erin: bouw eerst de brug naar
// golfwacht-brug.exe in deze map (cd hardware && go build -o ../golfwacht-brug.exe ./brug),
// daarna go build -tags golfwacht. Zie golfwacht_module.go.

import _ "embed"

//go:embed golfwacht-brug.exe
var brugBestand []byte

func init() { ingebouwdeBrug = brugBestand }
