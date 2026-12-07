//go:build tinygo

// Firmware voor de golfwacht-module op een ESP32 DevKit (CP2102, ESP32-WROOM-32).
// Bouwen en flashen:
//
//	tinygo flash -target ./esp32-golfwacht.json ./firmware   (vanuit de map hardware)
//
// Deze laag leest enkel pinnen en zet ze. Alle beslissingen zitten in het
// pakket golfwacht, dat met gewone `go test` getest wordt.
package main

import (
	"device/esp"
	"machine"
	"time"

	"boswacht/hardware/golfwacht"
)

// Bedrading, nagemeten op de module van Elias (7 december 2026) met een
// meet-firmware die elke pin met pull-up en pull-down uitleest. Geen van deze
// pinnen is een strapping-pin, dus flashen blijft werken met alles aangesloten.
const (
	pinSDA    = machine.GPIO21 // MPU6050 SDA
	pinSCL    = machine.GPIO22 // MPU6050 SCL
	pinRood   = machine.GPIO25 // RGB-led, kathode rood via weerstand
	pinGroen  = machine.GPIO26 // RGB-led, kathode groen via weerstand
	pinBlauw  = machine.GPIO27 // RGB-led, kathode blauw via weerstand
	pinBuzzer = machine.GPIO33 // passieve buzzer, andere poot naar GND
	pinKnop   = machine.GPIO4  // knop naar GND, interne pull-up

	// Ultrasone afstandssensor (HC-SR04 of een 3,3 V-variant). Optioneel: zonder
	// sensor werkt alles zoals voordien. Een gewone HC-SR04 geeft 5 V op ECHO,
	// en de ESP32 verdraagt maar 3,3 V: altijd via een spanningsdeler (1 kΩ / 2 kΩ).
	pinTrig = machine.GPIO18
	pinEcho = machine.GPIO19

	// De led heeft een gemeenschappelijke anode (lange poot aan 3V3): laag = aan.
	// Voor een led met gemeenschappelijke kathode zet je dit op false.
	gemeenschappelijkeAnode = true
)

var (
	i2c       = machine.I2C0
	ledPWM    = machine.PWM0 // timer 0: de drie kleuren op 5 kHz
	buzzerPWM = machine.PWM1 // timer 1: eigen frequentie voor de toon
	kanalen   [3]uint8
	buzzerKan uint8
	toonNu    uint32
)

func main() {
	time.Sleep(200 * time.Millisecond) // geef de USB-brug de tijd na een reset
	start := time.Now()
	w := golfwacht.Nieuw()

	pinKnop.Configure(machine.PinConfig{Mode: machine.PinInputPullup})
	pinTrig.Configure(machine.PinConfig{Mode: machine.PinOutput})
	pinTrig.Low()
	// Pull-down: zonder sensor blijft ECHO laag en meldt meetEcho "geen echo".
	pinEcho.Configure(machine.PinConfig{Mode: machine.PinInputPulldown})
	startLED()
	startBuzzer()
	imuOK := startIMU()
	if !imuOK {
		w.IMUFout(time.Since(start))
	}

	var (
		lijn     = make([]byte, 0, 64)
		teLang   bool
		ruw      = make([]byte, golfwacht.MPUDataLengte)
		fouten   int
		vorige   = time.Now()
		schrijf  = machine.Serial
		register = []byte{golfwacht.MPUData}
		volgende time.Duration // volgende afstandsmeting
	)
	for {
		nu := time.Since(start)

		// Opdrachten van de brug, regel per regel.
		for schrijf.Buffered() > 0 {
			c, _ := schrijf.ReadByte()
			switch {
			case c == '\n':
				if !teLang {
					w.Regel(nu, string(lijn))
				}
				lijn, teLang = lijn[:0], false
			case c == '\r':
			case len(lijn) < cap(lijn):
				lijn = append(lijn, c)
			default:
				teLang = true
			}
		}

		// Bewegingssensor. Vijf mislukte lezingen na elkaar = sensor weg.
		if imuOK {
			if err := i2c.Tx(golfwacht.MPUAdres, register, ruw); err == nil {
				fouten = 0
				t := time.Now()
				w.IMURuw(nu, ruw, t.Sub(vorige).Seconds()) // herkent ook een bevroren sensor
				vorige = t
			} else if fouten++; fouten >= 5 {
				imuOK = false
				w.IMUFout(nu)
			}
		}

		// Afstand tot het water, niet vaker dan de datasheet toelaat.
		if nu >= volgende {
			volgende = nu + golfwacht.EchoCyclus
			w.Echo(nu, meetEcho())
		}

		w.Knop(nu, !pinKnop.Get()) // pull-up: ingedrukt = laag
		u := w.Stap(nu)
		zetLED(u.R, u.G, u.B)
		zetToon(u.ToonHz)
		for _, r := range u.Regels {
			schrijf.Write([]byte(r))
			schrijf.Write([]byte("\r\n"))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func startIMU() bool {
	if err := i2c.Configure(machine.I2CConfig{SDA: pinSDA, SCL: pinSCL, Frequency: 400 * machine.KHz}); err != nil {
		return false
	}
	id := []byte{0}
	if err := i2c.Tx(golfwacht.MPUAdres, []byte{golfwacht.MPUWhoAmI}, id); err != nil || id[0] != golfwacht.MPUAdres {
		return false
	}
	for _, s := range golfwacht.MPUStart {
		if i2c.Tx(golfwacht.MPUAdres, s[:], nil) != nil {
			return false
		}
	}
	return true
}

// meetEcho stuurt een triggerpuls en geeft terug hoe lang ECHO hoog was.
// 0 betekent dat ECHO nooit hoog werd: geen sensor of een defecte sensor.
// Blokkeert tot ~30 ms; de UART buffert ondertussen in een interrupt.
func meetEcho() time.Duration {
	pinTrig.High()
	wachtTot(time.Now().Add(12 * time.Microsecond)) // datasheet: minstens 10 µs
	pinTrig.Low()
	start := time.Now()
	for !pinEcho.Get() {
		if time.Since(start) > 10*time.Millisecond {
			return 0
		}
	}
	op := time.Now()
	for pinEcho.Get() && time.Since(op) < golfwacht.EchoTimeout {
	}
	return time.Since(op)
}

func wachtTot(t time.Time) {
	for time.Now().Before(t) {
	}
}

func startLED() {
	ledPWM.Configure(machine.PWMConfig{Period: 1e9 / 5000})
	for i, p := range [3]machine.Pin{pinRood, pinGroen, pinBlauw} {
		kanalen[i], _ = ledPWM.Channel(p)
		ledPWM.SetInverting(kanalen[i], gemeenschappelijkeAnode)
		ledPWM.Set(kanalen[i], 0)
	}
}

func zetLED(r, g, b uint8) {
	top := ledPWM.Top()
	for i, v := range [3]uint8{r, g, b} {
		ledPWM.Set(kanalen[i], uint32(v)*top/255)
	}
}

func startBuzzer() {
	buzzerPWM.Configure(machine.PWMConfig{Period: 1e9 / 2000})
	buzzerKan, _ = buzzerPWM.Channel(pinBuzzer)
	maxStroom()
	buzzerPWM.Set(buzzerKan, 0)
}

// zetToon speelt hz op de passieve buzzer (blokgolf, 50 % = luidst); 0 is stil.
// De timer wordt enkel herprogrammeerd als de toonhoogte echt verandert.
func zetToon(hz uint32) {
	if hz == toonNu {
		return
	}
	toonNu = hz
	if hz == 0 {
		buzzerPWM.Set(buzzerKan, 0)
		return
	}
	buzzerPWM.Configure(machine.PWMConfig{Period: uint64(1e9 / hz)})
	buzzerKan, _ = buzzerPWM.Channel(pinBuzzer)
	maxStroom()
	buzzerPWM.Set(buzzerKan, buzzerPWM.Top()/2)
}

// maxStroom zet de buzzerpin op de hoogste stroomsterkte (FUN_DRV = 3, ~40 mA).
// Channel() zet ze telkens terug op 2; op de module klonk 3 duidelijk luider.
func maxStroom() {
	r := &esp.IO_MUX.GPIO33 // = pinBuzzer
	r.Set(r.Get()&^esp.IO_MUX_GPIO0_FUN_DRV_Msk | 3<<esp.IO_MUX_GPIO0_FUN_DRV_Pos)
}
