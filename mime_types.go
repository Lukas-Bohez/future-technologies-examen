package main

import "mime"

// Windows haalt MIME-types uit het register, en dat overschrijft de ingebouwde lijst van Go.
// Op sommige laptops staat .mjs daar als text/plain. Dan weigert de browser elke
// JavaScript-module en blijven zee, kaart en Hardwaretafel leeg. Daarom leggen we de
// types voor onze eigen bestanden hier vast, los van het besturingssysteem.
func init() {
	for ext, typ := range map[string]string{
		".mjs":  "text/javascript; charset=utf-8",
		".js":   "text/javascript; charset=utf-8",
		".css":  "text/css; charset=utf-8",
		".html": "text/html; charset=utf-8",
	} {
		if err := mime.AddExtensionType(ext, typ); err != nil {
			panic(err)
		}
	}
}
