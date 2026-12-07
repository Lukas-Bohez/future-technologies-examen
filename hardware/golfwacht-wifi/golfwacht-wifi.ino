// Golfwacht via Wi-Fi: firmware voor Arduino-ESP32 (core 3.x) op dezelfde
// module als de TinyGo-firmware (ESP32 DevKit, CP2102, ESP32-WROOM-32).
//
// Deze firmware meet en schakelt enkel. Elke 10 ms stuurt ze de ruwe metingen
// per UDP naar de brug op de pc; daar beslist het Go-pakket golfwacht, met al
// zijn tests, net zoals bij de TinyGo-firmware. De brug antwoordt met de kleur
// van de led en de toon van de buzzer. Zie hardware/README.md, "Via Wi-Fi".
//
// Instellen: kopieer geheim.voorbeeld.h naar geheim.h en vul je netwerk in.
// geheim.h staat in .gitignore: een wachtwoord hoort niet in git.
#include <WiFi.h>
#include <WiFiUdp.h>
#include <Wire.h>
#include "driver/gpio.h"
#include "geheim.h"  // WIFI_NAAM, WIFI_WACHTWOORD, BRUG_IP, BRUG_POORT

// Bedrading: dezelfde als firmware/main.go.
const int PIN_SDA = 21, PIN_SCL = 22;
const int PIN_ROOD = 25, PIN_GROEN = 26, PIN_BLAUW = 27;
const int PIN_BUZZER = 33;
const int PIN_KNOP = 4;  // naar GND, interne pull-up
const int PIN_TRIG = 18, PIN_ECHO = 19;
const bool GEMEENSCHAPPELIJKE_ANODE = true;  // lange poot aan 3V3: laag = aan

// LEDC-kanalen: de buzzer krijgt een eigen timer (kanaal 0), zodat een toon
// de led niet verstoort. De leds delen timers op 5 kHz.
const int KANAAL_BUZZER = 0, KANAAL_ROOD = 2, KANAAL_GROEN = 3, KANAAL_BLAUW = 4;

// MPU6050: dezelfde registers als golfwacht/mpu6050.go (MPUStart).
const uint8_t MPU_ADRES = 0x68, MPU_WHOAMI = 0x75, MPU_DATA = 0x3B;
const uint8_t MPU_START[][2] = {
    {0x6B, 0x01},  // PWR_MGMT_1: wakker, klok van de X-gyroscoop
    {0x1A, 0x03},  // CONFIG: laagdoorlaat ~44 Hz
    {0x19, 0x04},  // SMPLRT_DIV: 200 metingen per seconde
    {0x1B, 0x08},  // GYRO_CONFIG: ±500 °/s
    {0x1C, 0x10},  // ACCEL_CONFIG: ±8 g
};

const uint32_t LUS_MS = 10;             // zelfde lus als de TinyGo-firmware
const uint32_t ZOEK_MS = 200;           // zolang de brug onbekend is: 5 pakketten/s
const uint32_t ECHO_CYCLUS_MS = 60;     // golfwacht.EchoCyclus
const uint32_t ECHO_TIMEOUT_US = 30000; // golfwacht.EchoTimeout
const uint32_t BRUG_STIL_MS = 1000;     // zo lang geen antwoord: eigen alarm
const uint32_t OPNIEUW_ZOEKEN_MS = 5000;

WiFiUDP udp;
IPAddress brug;
bool brugGekend = false;    // weten we naar wie we sturen?
bool ooitAntwoord = false;  // heeft de brug ooit geantwoord?
uint32_t laatsteAntwoord = 0, laatstVerstuurd = 0, volgendeEcho = 0;
bool imuOK = false;
uint32_t toonNu = 0;

bool startIMU() {
  if (!Wire.begin(PIN_SDA, PIN_SCL, 400000)) return false;
  Wire.beginTransmission(MPU_ADRES);
  Wire.write(MPU_WHOAMI);
  if (Wire.endTransmission(false) != 0 || Wire.requestFrom((int)MPU_ADRES, 1) != 1 || Wire.read() != MPU_ADRES) {
    return false;
  }
  for (auto &s : MPU_START) {
    Wire.beginTransmission(MPU_ADRES);
    Wire.write(s[0]);
    Wire.write(s[1]);
    if (Wire.endTransmission() != 0) return false;
  }
  return true;
}

bool leesIMU(uint8_t *ruw) {
  Wire.beginTransmission(MPU_ADRES);
  Wire.write(MPU_DATA);
  if (Wire.endTransmission(false) != 0 || Wire.requestFrom((int)MPU_ADRES, 14) != 14) return false;
  for (int i = 0; i < 14; i++) ruw[i] = Wire.read();
  return true;
}

// meetEcho: zoals meetEcho in firmware/main.go. 0 = ECHO werd nooit hoog
// (geen of defecte sensor).
uint32_t meetEcho() {
  digitalWrite(PIN_TRIG, HIGH);
  delayMicroseconds(12);  // datasheet: minstens 10 µs
  digitalWrite(PIN_TRIG, LOW);
  uint32_t start = micros();
  while (!digitalRead(PIN_ECHO)) {
    if (micros() - start > 10000) return 0;
  }
  uint32_t op = micros();
  while (digitalRead(PIN_ECHO) && micros() - op < ECHO_TIMEOUT_US) {
  }
  return micros() - op;
}

void zetLED(uint8_t r, uint8_t g, uint8_t b) {
  if (GEMEENSCHAPPELIJKE_ANODE) r = 255 - r, g = 255 - g, b = 255 - b;
  ledcWrite(PIN_ROOD, r);
  ledcWrite(PIN_GROEN, g);
  ledcWrite(PIN_BLAUW, b);
}

// zetToon: blokgolf van 50 % (luidst) op de passieve buzzer; 0 = stil.
void zetToon(uint32_t hz) {
  if (hz == toonNu) return;
  toonNu = hz;
  ledcWriteTone(PIN_BUZZER, hz);
  // Hoogste stroomsterkte (~40 mA): op de module duidelijk luider.
  gpio_set_drive_capability((gpio_num_t)PIN_BUZZER, GPIO_DRIVE_CAP_3);
}

// Eigen signaal als de brug zwijgt. De echte beveiliging zit in de brug: die
// zet de zee stil als de module 2 s niets meer stuurt.
void zonderBrug(uint32_t nu) {
  if (!ooitAntwoord) {  // nog aan het verbinden: blauw knipperen, stil
    zetLED(0, 0, (nu / 500) % 2 ? 255 : 0);
    zetToon(0);
    return;
  }
  bool aan = (nu / 250) % 2;  // rood knipperen, korte piep elke seconde
  zetLED(aan ? 255 : 0, 0, 0);
  zetToon(nu % 1000 < 100 ? 2000 : 0);
}

void ontvang(uint32_t nu) {
  char buf[64];
  for (int n = udp.parsePacket(); n > 0; n = udp.parsePacket()) {
    int len = udp.read(buf, sizeof(buf) - 1);
    if (len <= 0) continue;
    buf[len] = 0;
    if (brugGekend && !(udp.remoteIP() == brug)) continue;  // niet onze brug
    unsigned r, g, b, hz;
    if (sscanf(buf, "UIT %u %u %u %u", &r, &g, &b, &hz) != 4 || r > 255 || g > 255 || b > 255 || hz > 8000) continue;
    if (!brugGekend) {
      brug = udp.remoteIP();
      brugGekend = true;
      Serial.printf("brug gevonden: %s\n", brug.toString().c_str());
    }
    ooitAntwoord = true;
    laatsteAntwoord = nu;
    zetLED(r, g, b);
    zetToon(hz);
  }
}

void setup() {
  Serial.begin(115200);
  pinMode(PIN_KNOP, INPUT_PULLUP);
  pinMode(PIN_TRIG, OUTPUT);
  digitalWrite(PIN_TRIG, LOW);
  pinMode(PIN_ECHO, INPUT_PULLDOWN);  // zonder sensor blijft ECHO laag

  ledcAttachChannel(PIN_BUZZER, 2000, 10, KANAAL_BUZZER);
  ledcWriteTone(PIN_BUZZER, 0);
  ledcAttachChannel(PIN_ROOD, 5000, 8, KANAAL_ROOD);
  ledcAttachChannel(PIN_GROEN, 5000, 8, KANAAL_GROEN);
  ledcAttachChannel(PIN_BLAUW, 5000, 8, KANAAL_BLAUW);
  zetLED(0, 0, 0);

  imuOK = startIMU();
  Serial.printf("MPU6050 %s\n", imuOK ? "ok" : "niet gevonden");

  WiFi.mode(WIFI_STA);
  WiFi.setSleep(false);  // zonder slaapstand: geen extra vertraging per pakket
  WiFi.setAutoReconnect(true);
  WiFi.begin(WIFI_NAAM, WIFI_WACHTWOORD);
  if (strlen(BRUG_IP) > 0 && brug.fromString(BRUG_IP)) brugGekend = true;
  udp.begin(BRUG_POORT);
}

void loop() {
  uint32_t nu = millis();
  bool verbonden = WiFi.status() == WL_CONNECTED;
  static bool wasVerbonden = false;
  if (verbonden != wasVerbonden) {
    wasVerbonden = verbonden;
    if (verbonden) Serial.printf("Wi-Fi verbonden, IP %s\n", WiFi.localIP().toString().c_str());
    else Serial.println("Wi-Fi weg");
  }

  if (verbonden) ontvang(nu);
  if (!ooitAntwoord || nu - laatsteAntwoord > BRUG_STIL_MS) {
    zonderBrug(nu);
    // Zoeken via broadcast: na lange stilte kan de pc een ander IP hebben.
    if (strlen(BRUG_IP) == 0 && brugGekend && nu - laatsteAntwoord > OPNIEUW_ZOEKEN_MS) brugGekend = false;
  }

  if (verbonden && (brugGekend || nu - laatstVerstuurd >= ZOEK_MS)) {
    char hexruw[29] = "-";
    uint8_t ruw[14];
    if (imuOK && leesIMU(ruw)) {
      for (int i = 0; i < 14; i++) sprintf(hexruw + 2 * i, "%02x", ruw[i]);
    }
    char echo[12] = "-";
    if ((int32_t)(nu - volgendeEcho) >= 0) {
      volgendeEcho = nu + ECHO_CYCLUS_MS;
      snprintf(echo, sizeof(echo), "%lu", (unsigned long)meetEcho());
    }
    char pakket[80];
    int len = snprintf(pakket, sizeof(pakket), "G %lu %s %d %s", (unsigned long)nu, hexruw,
                       digitalRead(PIN_KNOP) == LOW ? 1 : 0, echo);
    udp.beginPacket(brugGekend ? brug : WiFi.broadcastIP(), BRUG_POORT);
    udp.write((const uint8_t *)pakket, len);
    udp.endPacket();
    laatstVerstuurd = nu;
  }

  uint32_t verstreken = millis() - nu;
  if (verstreken < LUS_MS) delay(LUS_MS - verstreken);
}
