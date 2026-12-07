import { G } from "./specs.ts";

/** Eén sinusgolf. Diepwater-dispersie: omega = sqrt(g * k). */
interface Wave {
  dirX: number;
  dirZ: number;
  k: number;
  omega: number;
  /** Aandeel in de totale golfhoogte. */
  share: number;
  phase: number;
}

/** Golflengtes (m) en hoeken t.o.v. de wind, samen een realistische deining. */
const SPECTRUM: ReadonlyArray<[wavelength: number, angle: number, share: number]> = [
  [42, 0, 0.42],
  [26, 0.45, 0.26],
  [15, -0.55, 0.18],
  [8, 0.9, 0.14],
];

/**
 * Zee met golven. De significante golfhoogte volgt de wind (Pierson-Moskowitz voor
 * een volgroeide zee: Hs ~ 0,021 * U^2), maar groeit geleidelijk, zoals in het echt.
 */
export class Ocean {
  /** Significante golfhoogte (top tot dal), m. */
  hs = 0.3;
  private waves: Wave[] = [];
  private windDir = Number.NaN;

  /** Een "monstergolf": een golfpakket dat over het gebied rolt (scenario). */
  rogue: { x: number; z: number; dirX: number; dirZ: number; height: number; age: number } | null = null;

  /** Golfhoogte die de wind op termijn zou geven. */
  static equilibriumHs(windAt10m: number): number {
    return Math.max(0.2, 0.021 * windAt10m * windAt10m);
  }

  step(dt: number, windAt10m: number, windDir: number): void {
    // Golven groeien traag (minuten in het echt, hier versneld tot ~15 s).
    const target = Ocean.equilibriumHs(windAt10m);
    this.hs += (target - this.hs) * (1 - Math.exp(-dt / 15));
    if (Math.abs(windDir - this.windDir) > 0.2 || this.waves.length === 0) this.rebuild(windDir);
    if (this.rogue) {
      this.rogue.age += dt;
      // Een golfpakket reist met de groepssnelheid (~ helft van de fasesnelheid, ~6 m/s).
      this.rogue.x += this.rogue.dirX * 6 * dt;
      this.rogue.z += this.rogue.dirZ * 6 * dt;
      if (this.rogue.age > 40) this.rogue = null;
    }
  }

  /** Start een monstergolf die vanaf `fromX, fromZ` in richting `dir` over de zee rolt. */
  spawnRogue(fromX: number, fromZ: number, dir: number, height: number): void {
    this.rogue = { x: fromX, z: fromZ, dirX: Math.cos(dir), dirZ: Math.sin(dir), height, age: 0 };
  }

  private rebuild(windDir: number): void {
    this.windDir = windDir;
    const old = this.waves;
    this.waves = SPECTRUM.map(([wavelength, angle, share], i) => {
      const k = (2 * Math.PI) / wavelength;
      const a = windDir + angle;
      return { dirX: Math.cos(a), dirZ: Math.sin(a), k, omega: Math.sqrt(G * k), share, phase: old[i]?.phase ?? i * 1.7 };
    });
  }

  /** Hoogte van het wateroppervlak t.o.v. het gemiddelde zeeniveau (y = 0). */
  heightAt(x: number, z: number, t: number): number {
    // Amplitude per golf: samen ongeveer Hs/2 als hoogste top.
    const amp = this.hs * 0.5;
    let h = 0;
    for (const w of this.waves) {
      h += amp * w.share * Math.sin(w.k * (w.dirX * x + w.dirZ * z) - w.omega * t + w.phase);
    }
    if (this.rogue) {
      const r = this.rogue;
      const along = (x - r.x) * r.dirX + (z - r.z) * r.dirZ;
      const across = (x - r.x) * -r.dirZ + (z - r.z) * r.dirX;
      // Gaussisch pakket: ~25 m lang, ~120 m breed, met een korte golf erin.
      const envelope = Math.exp(-(along * along) / (2 * 12 * 12) - (across * across) / (2 * 60 * 60));
      const fade = Math.min(1, r.age / 3) * Math.min(1, (40 - r.age) / 5);
      h += r.height * fade * envelope * Math.max(0, Math.cos(along * 0.2));
    }
    return h;
  }

  /**
   * Hoogste golftop die een drone de komende `horizon` seconden onder zich kan krijgen.
   * Een drone mag niet pas reageren als de golf er al is: hij kijkt vooruit.
   */
  crestAhead(x: number, z: number, vx: number, vz: number, t: number, horizon = 1.5): number {
    let max = -Infinity;
    for (let s = 0; s <= 3; s++) {
      const dt = (horizon * s) / 3;
      max = Math.max(max, this.heightAt(x + vx * dt, z + vz * dt, t + dt));
    }
    // Veiligheidsmarge voor golven die tussen de meetpunten vallen.
    return max + this.hs * 0.1;
  }
}
