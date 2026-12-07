// Kopieer dit bestand naar geheim.h en vul je eigen netwerk in.
// geheim.h staat in .gitignore: zo komt je wachtwoord nooit in git.
#pragma once

// De ESP32 kan enkel 2,4 GHz. Een schoolnetwerk met login (eduroam) werkt
// niet; een gsm-hotspot wel.
#define WIFI_NAAM "naam-van-je-netwerk"
#define WIFI_WACHTWOORD "wachtwoord"

// Leeg: de module zoekt de brug zelf via broadcast. Blokkeert het netwerk
// broadcast, vul dan het IP van de pc met de brug in, bv. "192.168.43.20".
#define BRUG_IP ""

// Dezelfde poort als bij de brug: go run ./brug -wifi :4210
// Elke module een eigen poort (4210, 4211 ...) als jullie samen spelen.
#define BRUG_POORT 4210
