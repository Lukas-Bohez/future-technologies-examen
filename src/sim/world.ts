import { Ocean } from "./ocean.ts";
import { Rng } from "./rng.ts";
import { Weather } from "./weather.ts";

/** Kade-hoogte boven gemiddeld zeeniveau. */
export const QUAY_HEIGHT = 3;
/** Alles met z kleiner dan dit is kade (land). */
export const SHORELINE_Z = -60;
export const WORLD_HALF = 150;

/** Een vast obstakel als doos (kraan, vuurtoren, mast, steiger). */
export interface Box {
  name: string;
  minX: number;
  maxX: number;
  minZ: number;
  maxZ: number;
  top: number;
  color: string;
}

export interface Person {
  x: number;
  z: number;
  tx: number;
  tz: number;
  speed: number;
  /** Op de steiger (visser) of op de promenade. */
  onPier: boolean;
}

export const OBSTACLES: readonly Box[] = [
  { name: "steiger", minX: -4, maxX: 4, minZ: SHORELINE_Z, maxZ: 22, top: QUAY_HEIGHT, color: "#9b7b55" },
  { name: "vuurtoren", minX: -3, maxX: 3, minZ: 22, maxZ: 28, top: 24, color: "#e8e2d6" },
  { name: "kraan", minX: 58, maxX: 64, minZ: -78, maxZ: -72, top: 26, color: "#e0a526" },
  { name: "kraanarm", minX: 40, maxX: 64, minZ: -76, maxZ: -74, top: 26, color: "#e0a526" },
  { name: "zeilboot", minX: 44, maxX: 52, minZ: -48, maxZ: -44, top: 4.5, color: "#f4f1ea" },
  { name: "mast", minX: 47.6, maxX: 48.4, minZ: -46.4, maxZ: -45.6, top: 16, color: "#6b5a49" },
];

/** Waar de drones opstijgen: een afgezette zone op de kade. */
export const LAUNCH = { x: 0, z: -110, spacing: 2 } as const;

/** Waar het geofence-gebied ligt: een cilinder boven haven en zee. */
export const GEOFENCE = { x: 0, z: -20, radius: 160 } as const;

/**
 * Afgezette noodlandingszone op de kade, aan de waterkant en zonder publiek. Bij storm
 * vliegen drones laag over het water hiernaartoe: hoger op, boven de kade, waait het te hard.
 */
export const EMERGENCY_ZONE = { minX: -140, maxX: -100, minZ: -140, maxZ: -64, spacing: 1.6 } as const;

/** De afgezette opstijgzone rond de platformen (tot 1024 drones). */
export const LAUNCH_ZONE = { minX: -36, maxX: 36, minZ: -147, maxZ: -74 } as const;

/** Mag een drone hier landen? Enkel in afgezette zones zonder publiek. */
export function isSafeLandingSpot(x: number, z: number): boolean {
  const inBox = (b: { minX: number; maxX: number; minZ: number; maxZ: number }) =>
    x >= b.minX && x <= b.maxX && z >= b.minZ && z <= b.maxZ;
  return inBox(LAUNCH_ZONE) || inBox(EMERGENCY_ZONE);
}

/** Waar de promenade loopt (mensen). De noodlandingszone ligt erbuiten. */
export const PROMENADE = { minX: -92, maxX: 140, minZ: SHORELINE_Z - 12, maxZ: SHORELINE_Z - 2 } as const;

export function isLand(_x: number, z: number): boolean {
  return z < SHORELINE_Z;
}

/** Hoogste vaste obstakel op (x, z), of -Infinity als er niets staat. */
export function staticTop(x: number, z: number): number {
  let top = isLand(x, z) ? QUAY_HEIGHT : -Infinity;
  for (const b of OBSTACLES) {
    if (x >= b.minX && x <= b.maxX && z >= b.minZ && z <= b.maxZ && b.top > top) top = b.top;
  }
  return top;
}

/**
 * Hoogste obstakel langs de baan van (x, z) over de komende `seconds`, met een veiligheidsmarge
 * rond elk obstakel. Zo vliegt een snelle drone niet "over" een dunne mast heen tussen twee metingen.
 */
export function obstacleAlong(x: number, z: number, vx: number, vz: number, seconds = 1.5, margin = 1.5): number {
  let top = -Infinity;
  for (let k = 0; k <= 6; k++) {
    const px = x + (vx * seconds * k) / 6, pz = z + (vz * seconds * k) / 6;
    if (isLand(px, pz) && QUAY_HEIGHT > top) top = QUAY_HEIGHT;
    for (const o of OBSTACLES) {
      if (px >= o.minX - margin && px <= o.maxX + margin && pz >= o.minZ - margin && pz <= o.maxZ + margin && o.top > top) top = o.top;
    }
  }
  return top;
}

/** De haven: kade, steiger, zee, mensen en een drijvende fles om te zoeken. */
export class World {
  readonly ocean = new Ocean();
  readonly weather: Weather;
  readonly people: Person[] = [];
  time = 0;
  /** De drijvende fles (zoekspel). */
  bottle = { x: 60, z: 60, found: false };
  private readonly rng: Rng;

  constructor(seed = 1, peopleCount = 18) {
    this.rng = new Rng(seed);
    this.weather = new Weather(seed + 11);
    for (let i = 0; i < peopleCount; i++) this.people.push(this.newPerson(i % 4 === 0));
    this.hideBottle();
  }

  /** Grond of water onder een punt: wat een drone zou raken als hij zakt. */
  surfaceAt(x: number, z: number, t = this.time): number {
    const s = staticTop(x, z);
    return s > -Infinity ? s : this.ocean.heightAt(x, z, t);
  }

  /** Zit er water (en geen kade/steiger) onder dit punt? */
  isWater(x: number, z: number): boolean {
    return staticTop(x, z) === -Infinity;
  }

  step(dt: number): void {
    this.time += dt;
    this.weather.step(dt);
    this.ocean.step(dt, this.weather.windSpeed, this.weather.windDir);
    for (const p of this.people) this.walk(p, dt);
    // De fles drijft mee met wind en stroming (~3% van de windsnelheid).
    if (!this.bottle.found) {
      const drift = 0.03 * this.weather.windSpeed;
      this.bottle.x += Math.cos(this.weather.windDir) * drift * dt;
      this.bottle.z += Math.sin(this.weather.windDir) * drift * dt;
      const lim = WORLD_HALF - 15;
      this.bottle.x = Math.max(-lim, Math.min(lim, this.bottle.x));
      this.bottle.z = Math.max(SHORELINE_Z + 15, Math.min(lim, this.bottle.z));
    }
  }

  hideBottle(): void {
    this.bottle = { x: this.rng.range(-110, 110), z: this.rng.range(-10, 120), found: false };
  }

  private newPerson(onPier: boolean): Person {
    const p: Person = { x: 0, z: 0, tx: 0, tz: 0, speed: this.rng.range(0.9, 1.5), onPier };
    this.pickTarget(p);
    p.x = p.tx;
    p.z = p.tz;
    this.pickTarget(p);
    return p;
  }

  private pickTarget(p: Person): void {
    if (p.onPier) {
      p.tx = this.rng.range(-3, 3);
      p.tz = this.rng.range(SHORELINE_Z, 20);
    } else {
      // Promenade langs het water, buiten de afgezette zones.
      p.tx = this.rng.range(PROMENADE.minX, PROMENADE.maxX);
      p.tz = this.rng.range(PROMENADE.minZ, PROMENADE.maxZ);
    }
  }

  private walk(p: Person, dt: number): void {
    const dx = p.tx - p.x;
    const dz = p.tz - p.z;
    const d = Math.hypot(dx, dz);
    if (d < 0.5) {
      this.pickTarget(p);
      return;
    }
    const step = Math.min(d, p.speed * dt);
    p.x += (dx / d) * step;
    p.z += (dz / d) * step;
  }
}
