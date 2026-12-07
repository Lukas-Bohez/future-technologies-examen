import { Rng } from "./rng.ts";

/** Ruwheid van een bos/campus voor het logaritmische windprofiel. */
const Z0 = 0.5;
const LOG_REF = Math.log(10 / Z0);

/**
 * Wind en regen. Wind wordt opgegeven op 10 m hoogte (zoals een weerbericht) en
 * neemt toe met de hoogte. Windstoten volgen een Ornstein-Uhlenbeck-proces, dus ze
 * komen en gaan geleidelijk, met af en toe een plotse piek.
 */
export class Weather {
  /** Gemiddelde wind op 10 m, m/s. */
  windSpeed = 2;
  /** Richting waar de wind NAARTOE waait, radialen in het xz-vlak. */
  windDir = 0.6;
  /** Sterkte van de windstoten, als fractie van de gemiddelde wind. */
  gustiness = 0.25;
  /** Regen van 0 (droog) tot 1 (wolkbreuk). */
  rain = 0;

  /** Doelen waar het weer geleidelijk naartoe gaat (scenario's zoals "storm steekt op"). */
  targetWind = 2;
  targetRain = 0;
  /** Hoe snel het weer naar het doel gaat: 0,15 = ongeveer 7 s. */
  changeRate = 0.15;

  private gust = 0;
  private time = 0;
  private readonly rng: Rng;

  constructor(seed = 7) {
    this.rng = new Rng(seed);
  }

  step(dt: number): void {
    this.time += dt;
    const k = 1 - Math.exp(-this.changeRate * dt);
    this.windSpeed += (this.targetWind - this.windSpeed) * k;
    this.rain += (this.targetRain - this.rain) * k;
    // Ornstein-Uhlenbeck: trekt terug naar 0, met ruis. Tijdconstante ~4 s.
    const theta = 0.25;
    this.gust += -theta * this.gust * dt + Math.sqrt(2 * theta * dt) * this.rng.gauss();
    // Langzaam draaiende windrichting.
    this.windDir += 0.01 * this.rng.gauss() * Math.sqrt(dt);
  }

  /** Hoogtefactor van het logaritmische windprofiel (1 op 10 m). */
  static heightFactor(heightAboveGround: number): number {
    return Math.max(0, Math.log(Math.max(heightAboveGround, Z0 * 1.2) / Z0) / LOG_REF);
  }

  /** Windvector op een plek. `out` = [x, y, z] in m/s. */
  windAt(x: number, heightAboveGround: number, z: number, out: Float32Array | number[]): void {
    // Ruimtelijke variatie: windvlagen trekken als golven over het terrein.
    const spatial = 0.15 * Math.sin(x * 0.045 + this.time * 0.7) * Math.cos(z * 0.05 - this.time * 0.5);
    const speed = this.windSpeed * Weather.heightFactor(heightAboveGround) * (1 + this.gustiness * this.gust + spatial);
    out[0] = Math.cos(this.windDir) * speed;
    out[1] = 0;
    out[2] = Math.sin(this.windDir) * speed;
  }

  /** Wind op 10 m, inclusief huidige windstoot: wat een windmeter zou tonen. */
  gustAt10m(): number {
    return Math.max(0, this.windSpeed * (1 + this.gustiness * this.gust));
  }
}
