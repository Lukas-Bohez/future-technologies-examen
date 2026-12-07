package golfwacht

import "time"

// Registers en schalen uit de MPU-6000/6050 Register Map (InvenSense RM-MPU-6000A, rev. 4.2).
const (
	MPUAdres      = 0x68
	MPUWhoAmI     = 0x75
	MPUData       = 0x3B // ACCEL_XOUT_H; 14 bytes: versnelling, temperatuur, gyroscoop
	MPUDataLengte = 14

	lsbPerG      = 4096.0 // ACCEL_CONFIG AFS_SEL=2: ±8 g, zodat een klap niet afkapt
	lsbPerGraadS = 65.5   // GYRO_CONFIG FS_SEL=1: ±500 °/s
)

// MPUStart zijn de registerschrijfacties bij het opstarten, in deze volgorde.
var MPUStart = [][2]byte{
	{0x6B, 0x01}, // PWR_MGMT_1: wakker, klok van de X-gyroscoop (stabieler dan intern)
	{0x1A, 0x03}, // CONFIG: digitale laagdoorlaat ~44 Hz tegen motortrillingen
	{0x19, 0x04}, // SMPLRT_DIV: 1 kHz / 5 = 200 metingen per seconde
	{0x1B, 0x08}, // GYRO_CONFIG: ±500 °/s
	{0x1C, 0x10}, // ACCEL_CONFIG: ±8 g
}

// Meting is één uitgelezen blok van de MPU6050, in g, °/s en °C.
type Meting struct {
	A     [3]float64
	Gyro  [3]float64
	TempC float64
}

// DecodeerMPU6050 zet de 14 ruwe bytes vanaf ACCEL_XOUT_H om.
func DecodeerMPU6050(b []byte) Meting {
	woord := func(i int) float64 { return float64(int16(uint16(b[i])<<8 | uint16(b[i+1]))) }
	var m Meting
	for i := 0; i < 3; i++ {
		m.A[i] = woord(2*i) / lsbPerG
		m.Gyro[i] = woord(8+2*i) / lsbPerGraadS
	}
	// Formule uit de registermap. Dit is de chiptemperatuur, een paar graden
	// boven de lucht rond het toestel.
	m.TempC = woord(6)/340 + 36.53
	return m
}

// BevrorenNa: zoveel keer na elkaar exact dezelfde 14 bytes = de sensor meet
// niet meer (0,5 s bij de lus van 10 ms). Een werkende MPU6050 ruist altijd:
// bij ±8 g is dat enkele LSB per lezing, en elke lezing is een nieuw sample
// (200 Hz, zie MPUStart).
const BevrorenNa = 50

// IMURuw verwerkt de 14 ruwe bytes van de MPU6050. Antwoordt de sensor nog
// op I²C maar meet hij niet meer (na een spanningsdip staat hij in slaap en
// geeft hij nullen of een oude waarde), dan is dat een IMU-fout.
func (w *Wacht) IMURuw(nu time.Duration, ruw []byte, dt float64) {
	if len(ruw) != len(w.vorigeRuw) {
		w.IMUFout(nu)
		return
	}
	if [14]byte(ruw) == w.vorigeRuw {
		if w.zelfdeRuw++; w.zelfdeRuw >= BevrorenNa {
			w.IMUFout(nu)
			return
		}
	} else {
		w.vorigeRuw, w.zelfdeRuw = [14]byte(ruw), 0
	}
	w.IMU(nu, DecodeerMPU6050(ruw), dt)
}
