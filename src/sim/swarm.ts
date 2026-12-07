import { isAirborne, Mode, MODE_LABEL, Reason, REASON_LABEL, severity } from "./modes.ts";
import { Rng } from "./rng.ts";
import { SpatialHash } from "./spatialHash.ts";
import { DRAG_K, DRONE, G, MAX_TILT_ACCEL, RULES } from "./specs.ts";
import { EMERGENCY_ZONE, GEOFENCE, isSafeLandingSpot, LAUNCH, obstacleAlong, QUAY_HEIGHT, SHORELINE_Z, staticTop, World } from "./world.ts";

export type MissionKind = "hover" | "show" | "search" | "follow";
export type Scenario =
  | "storm"
  | "rain"
  | "clearWeather"
  | "rogueWave"
  | "linkOutage"
  | "vanish"
  | "motorFailure"
  | "gpsLoss"
  | "lowBattery";

export interface LogEntry {
  t: number;
  text: string;
  level: "info" | "warn" | "alarm";
}

export interface SwarmOptions {
  count: number;
  world: World;
  seed?: number;
  /** Drone 0 wordt door een mens bestuurd. */
  player?: boolean;
}

/** Waarschuwingsniveau voor golven: 0 = ok, 1 = te dicht, 2 = gevaarlijk dicht. */
export const WaveWarn = { None: 0, Near: 1, Critical: 2 } as const;

/** Golfafstand: waarschuwen onder 4,5 m, ingrijpen onder 3 m, alarm onder 2 m. */
export const WAVE = { warn: 4.5, floor: 3, critical: 2 } as const;

const TAKEOFF_WAVE = 50;
const HOVER_POWER_CRUISE = DRONE.hoverPowerW * 1.25;

/**
 * De zwerm. Alle toestand staat in getypeerde arrays (struct-of-arrays), zodat 1000
 * drones aan 50 Hz geen rommel voor de garbage collector maken.
 */
export class Swarm {
  readonly n: number;
  readonly world: World;
  readonly pos: Float32Array;
  readonly vel: Float32Array;
  readonly home: Float32Array;
  readonly target: Float32Array;
  readonly lastKnown: Float32Array;
  readonly batteryWh: Float32Array;
  readonly mode: Uint8Array;
  readonly reason: Uint8Array;
  readonly linkAge: Float32Array;
  readonly gpsOk: Uint8Array;
  readonly motorOk: Uint8Array;
  readonly telemetryOk: Uint8Array;
  readonly waveWarn: Uint8Array;
  /** Hoe lang de wind al boven de waarschuwingsgrens zit. */
  readonly windHigh: Float32Array;
  readonly launchAt: Float32Array;
  readonly rthAlt: Float32Array;
  /** Drone vliegt laag terug (minder wind dicht bij het water). */
  readonly lowRth: Uint8Array;
  /** Waar een terugkerende drone landt: zijn eigen platform of een noodlandingsplek. x,z per drone. */
  readonly dest: Float32Array;
  private emergencySlots = 0;

  readonly hasPlayer: boolean;
  /** Stuurinput van de speler: x/z horizontaal (-1..1, wereldassen), y = stijgen/dalen. */
  readonly playerInput = { x: 0, y: 0, z: 0 };

  mission: MissionKind = "hover";
  searchTeam = 8;
  followers = 6;
  time = 0;
  killed = false;
  killSwitchTested = false;
  landAll = false;
  /** Seconden dat de radioverbinding nog volledig weg is (scenario). */
  linkOutage = 0;
  /** Stemcommando "Howest": drones vluchten weg van dit punt. */
  scatter: { x: number; z: number; until: number } | null = null;

  readonly stats = {
    collisions: 0,
    ditched: 0,
    crashedOnLand: 0,
    personHits: 0,
    /** Seconden dat een drone laag boven een mens hing (moet 0 blijven). */
    overPeopleSeconds: 0,
    waveAlarms: 0,
    foundBy: null as null | "zwerm" | "speler",
    foundAt: 0,
    foundByDrone: -1,
    photos: 0,
  };
  readonly log: LogEntry[] = [];

  /** Externe drones (andere laptops), alleen als obstakel. x,y,z per drone. */
  remote = new Float32Array(0);

  private readonly rng: Rng;
  private readonly hash: SpatialHash;
  private readonly formation: Float32Array;
  private pending = new Map<string, { n: number; level: LogEntry["level"] }>();
  private flushAt = 0;
  private readonly tmp = new Float32Array(3);

  constructor(opts: SwarmOptions) {
    const n = opts.count;
    this.n = n;
    this.world = opts.world;
    this.hasPlayer = !!opts.player;
    this.rng = new Rng(opts.seed ?? 42);
    this.hash = new SpatialHash(4, n + 64);
    this.pos = new Float32Array(n * 3);
    this.vel = new Float32Array(n * 3);
    this.home = new Float32Array(n * 3);
    this.target = new Float32Array(n * 3);
    this.lastKnown = new Float32Array(n * 3);
    this.formation = new Float32Array(n * 3);
    this.batteryWh = new Float32Array(n).fill(DRONE.batteryWh);
    this.mode = new Uint8Array(n);
    this.reason = new Uint8Array(n);
    this.linkAge = new Float32Array(n);
    this.gpsOk = new Uint8Array(n).fill(1);
    this.motorOk = new Uint8Array(n).fill(1);
    this.telemetryOk = new Uint8Array(n).fill(1);
    this.waveWarn = new Uint8Array(n);
    this.windHigh = new Float32Array(n);
    this.launchAt = new Float32Array(n);
    this.rthAlt = new Float32Array(n);
    this.lowRth = new Uint8Array(n);
    this.dest = new Float32Array(n * 2);

    // Opstijgplatformen in een vierkant raster op de kade.
    const cols = Math.ceil(Math.sqrt(n));
    for (let i = 0; i < n; i++) {
      const x = LAUNCH.x + (i % cols - (cols - 1) / 2) * LAUNCH.spacing;
      const z = LAUNCH.z + (Math.floor(i / cols) - (cols - 1) / 2) * LAUNCH.spacing;
      const y = staticTop(x, z);
      this.home.set([x, y, z], i * 3);
      this.pos.set([x, y, z], i * 3);
      this.lastKnown.set([x, y, z], i * 3);
      this.dest.set([x, z], i * 2);
      // Transit- en terugkeerhoogtes in lagen boven de mensen, zodat drones elkaar niet kruisen.
      // 7 lagen, verder uit elkaar dan de minimale afstand: kruisende drones zitten nooit in dezelfde laag.
      this.rthAlt[i] = RULES.landTransitHeight + 2 + (i % 7) * 3.5;
    }
    this.computeFormation();
  }

  // ---------------------------------------------------------------- commando's

  /** Pre-flight check. Geeft de problemen terug als opstijgen niet veilig is. */
  preflight(): string[] {
    const problems: string[] = [];
    if (this.killed) problems.push("Noodstop is actief. Inspecteer de drones en zet de noodstop terug.");
    if (!this.killSwitchTested) problems.push("Test eerst de kill switch (verplicht voor de eerste vlucht).");
    const w = this.world.weather;
    if (w.gustAt10m() > RULES.takeoffMaxWind) problems.push(`Te veel wind: ${w.gustAt10m().toFixed(1)} m/s (max ${RULES.takeoffMaxWind}).`);
    if (w.rain >= RULES.rainRth) problems.push("Het regent. Deze drones zijn niet waterdicht.");
    let low = 0;
    for (let i = 0; i < this.n; i++) if (this.mode[i] === Mode.Landed && this.batteryPct(i) < RULES.takeoffMinPct) low++;
    if (low > 0) problems.push(`${low} drone(s) onder ${RULES.takeoffMinPct}% batterij.`);
    return problems;
  }

  /** Alle drones op de grond stijgen op, in golven van 50 zodat het luchtruim niet verstopt raakt. */
  takeoff(): { ok: boolean; problems: string[] } {
    const problems = this.preflight();
    if (problems.length > 0) return { ok: false, problems };
    this.landAll = false;
    let k = 0;
    for (let i = 0; i < this.n; i++) {
      if (this.mode[i] !== Mode.Landed || !this.motorOk[i] || !this.telemetryOk[i]) continue;
      this.mode[i] = Mode.TakingOff;
      this.reason[i] = Reason.None;
      this.launchAt[i] = this.time + Math.floor(k++ / TAKEOFF_WAVE) * 1.2;
    }
    this.note(`${k} drones stijgen op`, "info");
    return { ok: true, problems: [] };
  }

  /**
   * Kill switch-test: enkel als alles op de grond staat. Controleert dat elke drone het
   * noodstopsignaal binnen één tick verwerkt, zonder dat er iets kan vallen.
   */
  testKillSwitch(): { ok: boolean; message: string } {
    for (let i = 0; i < this.n; i++) {
      if (this.mode[i] !== Mode.Landed && this.mode[i] !== Mode.Crashed) {
        return { ok: false, message: "Test de kill switch enkel als alle drones op de grond staan." };
      }
    }
    let reached = 0;
    for (let i = 0; i < this.n; i++) if (this.telemetryOk[i]) reached++;
    this.killSwitchTested = true;
    const message = `Kill switch getest: ${reached}/${this.n} drones bevestigden "motoren uit" in 1 tick.`;
    this.note(message, "info");
    return { ok: true, message };
  }

  /** Noodstop: alle motoren meteen uit. Een drone in de lucht valt. Dit is de laatste redmiddel. */
  kill(): void {
    if (this.killed) return;
    this.killed = true;
    for (let i = 0; i < this.n; i++) this.escalate(i, Mode.MotorsOff, Reason.KillSwitch);
    this.flush(true);
    this.note("NOODSTOP: alle motoren uit.", "alarm");
  }

  /** Na een noodstop: pas na inspectie opnieuw vrijgeven. */
  resetKill(): void {
    this.killed = false;
    this.note("Noodstop opgeheven na inspectie.", "info");
  }

  /** Iedereen veilig landen: boven zee eerst terug naar de kade. */
  landEveryone(): void {
    this.landAll = true;
    this.note("Iedereen landen: drones boven zee keren eerst terug naar de kade.", "warn");
  }

  setMission(kind: MissionKind): void {
    this.mission = kind;
    this.landAll = false;
    if (kind === "search") {
      this.world.hideBottle();
      this.stats.foundBy = null;
      this.stats.foundByDrone = -1;
      this.note(`Zoekopdracht: ${this.searchTeam} drones zoeken een drijvende fles. Jij ook!`, "info");
    } else {
      this.note(`Missie: ${kind}`, "info");
    }
  }

  /** Stemcommando "Howest": drones in de buurt vliegen weg van de speler. */
  scatterFrom(x: number, z: number): void {
    this.scatter = { x, z, until: this.time + 5 };
    this.note('"Howest!" De zwerm wijkt uit.', "info");
  }

  /** Foto schieten met de spelerdrone. Vindt de fles als die in beeld is. */
  takePhoto(): boolean {
    if (!this.hasPlayer || !isAirborne(this.mode[0] as Mode)) return false;
    this.stats.photos++;
    const b = this.world.bottle;
    const [x, y, z] = [this.pos[0], this.pos[1], this.pos[2]];
    const h = y - this.world.surfaceAt(x, z);
    const footprint = Math.max(4, h * 0.84);
    if (!b.found && this.mission === "search" && Math.hypot(b.x - x, b.z - z) < footprint && h < 40) {
      this.markFound("speler", 0);
      return true;
    }
    return false;
  }

  inject(s: Scenario): string {
    const w = this.world.weather;
    switch (s) {
      case "storm":
        w.targetWind = 14;
        w.gustiness = 0.45;
        return "Storm steekt op: wind naar 14 m/s met stoten.";
      case "rain":
        w.targetRain = 0.8;
        return "Een regenbui trekt binnen.";
      case "clearWeather":
        w.targetWind = 2;
        w.targetRain = 0;
        w.gustiness = 0.25;
        return "Het weer klaart op.";
      case "rogueWave": {
        const d = w.windDir;
        this.world.ocean.spawnRogue(-Math.cos(d) * 140, 40 - Math.sin(d) * 140, d, 6);
        return "Monstergolf van 6 m rolt binnen.";
      }
      case "linkOutage":
        this.linkOutage = 8;
        return "Radioverbinding 8 s volledig weg.";
      case "vanish": {
        const i = this.pickAirborne();
        if (i < 0) return "Geen drone in de lucht.";
        this.telemetryOk[i] = 0;
        this.batteryWh[i] = 0;
        return `Drone ${i} verdwijnt: geen stroom, geen telemetrie.`;
      }
      case "motorFailure": {
        const i = this.pickAirborne();
        if (i < 0) return "Geen drone in de lucht.";
        this.motorOk[i] = 0;
        return `Drone ${i}: motor kapot.`;
      }
      case "gpsLoss": {
        let k = 0;
        for (let i = 0; i < this.n && k < Math.max(1, this.n / 10); i++) {
          if (isAirborne(this.mode[i] as Mode) && this.rng.next() < 0.3) {
            this.gpsOk[i] = 0;
            k++;
          }
        }
        return `${k} drones verliezen GPS.`;
      }
      case "lowBattery": {
        let k = 0;
        for (let i = 0; i < this.n; i++) {
          if (isAirborne(this.mode[i] as Mode) && this.rng.next() < 0.1) {
            this.batteryWh[i] = Math.min(this.batteryWh[i], DRONE.batteryWh * 0.14);
            k++;
          }
        }
        return `${k} drones hebben plots een bijna lege batterij.`;
      }
    }
  }

  // ---------------------------------------------------------------- lezen

  batteryPct(i: number): number {
    return (100 * this.batteryWh[i]) / DRONE.batteryWh;
  }

  /** Wat de vluchtleiding ziet: zonder telemetrie is een drone "vermist". */
  visibleMode(i: number): Mode {
    return this.telemetryOk[i] ? (this.mode[i] as Mode) : Mode.Lost;
  }

  counts(): Record<number, number> {
    const c: Record<number, number> = {};
    for (let i = 0; i < this.n; i++) {
      const m = this.visibleMode(i);
      c[m] = (c[m] ?? 0) + 1;
    }
    return c;
  }

  // ---------------------------------------------------------------- simulatie

  step(dt: number): void {
    this.time += dt;
    if (this.linkOutage > 0) this.linkOutage -= dt;
    if (this.scatter && this.time > this.scatter.until) this.scatter = null;

    const airborne = (i: number) => isAirborne(this.mode[i] as Mode) || this.mode[i] === Mode.MotorsOff;
    this.hash.build(this.pos, this.n, airborne);

    for (let i = 0; i < this.n; i++) {
      const m = this.mode[i] as Mode;
      if (m === Mode.Landed || m === Mode.Crashed) {
        this.waveWarn[i] = 0;
        continue;
      }
      if (m === Mode.TakingOff && this.time < this.launchAt[i]) continue;
      this.updateLink(i, dt);
      this.failsafes(i, dt);
      this.fly(i, dt);
    }

    if (this.mission === "search") this.detectBottle(dt);
    this.flush(false);
  }

  private updateLink(i: number, dt: number): void {
    this.linkAge[i] += dt;
    if (this.linkOutage > 0 || !this.telemetryOk[i]) return;
    // Pakketten aan 10 Hz. Regen dempt het 2,4 GHz-signaal een beetje.
    const loss = 0.01 + 0.05 * this.world.weather.rain;
    if (this.rng.next() < (dt / 0.1) * (1 - loss)) this.linkAge[i] = 0;
  }

  /** Failsafes in volgorde van prioriteit. Een drone gaat nooit naar een minder strenge toestand. */
  private failsafes(i: number, dt: number): void {
    const m = this.mode[i] as Mode;
    if (m === Mode.MotorsOff) return;
    const [x, y, z] = [this.pos[i * 3], this.pos[i * 3 + 1], this.pos[i * 3 + 2]];
    const overWater = this.world.isWater(x, z);

    if (this.killed) return this.escalate(i, Mode.MotorsOff, Reason.KillSwitch);
    if (!this.motorOk[i]) return this.escalate(i, Mode.MotorsOff, Reason.MotorFailure);
    if (this.batteryWh[i] <= 0) return this.escalate(i, Mode.MotorsOff, Reason.PowerLoss);

    // Landen mag enkel in een afgezette zone. Boven zee of boven publiek keert een drone eerst terug.
    // Uitzondering: met minder dan 5% batterij landt hij waar hij is (boven land), anders valt hij straks.
    // In de afgezette zone landt elke drone op zijn eigen plek, niet tussen de anderen in.
    const offPad = Math.hypot(x - this.dest[i * 2], z - this.dest[i * 2 + 1]);
    const safeHere = (isSafeLandingSpot(x, z) && offPad < 3) || (!overWater && this.batteryPct(i) < 5);
    const landOrReturn = (r: Reason) => this.escalate(i, safeHere ? Mode.Landing : Mode.ReturnHome, r);

    if (this.landAll) landOrReturn(Reason.LandAll);
    if (this.batteryPct(i) <= RULES.batteryCriticalPct) landOrReturn(Reason.BatteryCritical);

    const rain = this.world.weather.rain;
    if (rain >= RULES.rainLand) landOrReturn(Reason.Rain);
    else if (rain >= RULES.rainRth) this.escalate(i, Mode.ReturnHome, Reason.Rain);

    // Wind zoals de drone hem meet (uit zijn kanteling), op zijn eigen hoogte.
    this.world.weather.windAt(x, y - this.world.surfaceAt(x, z), z, this.tmp);
    const wind = Math.hypot(this.tmp[0], this.tmp[2]);
    if (wind > DRONE.maxWind) {
      if (overWater) this.divertToEmergencyZone(i);
      landOrReturn(Reason.Wind);
    } else if (wind > RULES.windWarnFraction * DRONE.maxWind) {
      this.windHigh[i] += dt;
      if (this.windHigh[i] > RULES.windWarnSeconds) {
        if (overWater) this.divertToEmergencyZone(i);
        this.escalate(i, Mode.ReturnHome, Reason.Wind);
      }
    } else this.windHigh[i] = 0;

    if (!this.gpsOk[i]) {
      // Coöperatieve positionering: een buur met GPS meet de afstand (UWB) en geeft een positie door.
      if (this.neighbourWithGps(i)) this.escalate(i, Mode.ReturnHome, Reason.Gps);
      else landOrReturn(Reason.Gps);
    }

    if (this.linkAge[i] > RULES.linkRthAfter) this.escalate(i, Mode.ReturnHome, Reason.LinkLost);
    else if (this.linkAge[i] > RULES.linkHoldAfter) this.escalate(i, Mode.Hold, Reason.LinkLost);
    else if (this.mode[i] === Mode.Hold && this.reason[i] === Reason.LinkLost) {
      // De enige toegelaten stap terug: verbinding is terug na stilhangen.
      this.mode[i] = Mode.Mission;
      this.reason[i] = Reason.None;
    }

    if (this.mode[i] === Mode.Mission && this.needsSmartRth(i)) this.escalate(i, Mode.ReturnHome, Reason.BatteryLow);
  }

  private escalate(i: number, mode: Mode, reason: Reason): void {
    const current = this.mode[i] as Mode;
    if (current === Mode.Landed && mode !== Mode.MotorsOff) return;
    if (current === Mode.Landed || current === Mode.Crashed) return;
    if (severity(mode) <= severity(current)) return;
    this.mode[i] = mode;
    this.reason[i] = reason;
    const level = mode === Mode.MotorsOff ? "alarm" : mode === Mode.Hold ? "info" : "warn";
    this.count(`${MODE_LABEL[mode]} (${REASON_LABEL[reason]})`, level);
  }

  /** Storm: kies een vrij plekje in de noodlandingszone en keer daar laag naartoe terug. */
  private divertToEmergencyZone(i: number): void {
    if (this.lowRth[i] || severity(this.mode[i] as Mode) >= severity(Mode.Landing)) return;
    const z = EMERGENCY_ZONE;
    const cols = Math.floor((z.maxX - z.minX) / z.spacing);
    const rows = Math.floor((z.maxZ - z.minZ) / z.spacing);
    const k = this.emergencySlots++ % (cols * rows);
    this.lowRth[i] = 1;
    this.dest[i * 2] = z.minX + z.spacing * (0.5 + (k % cols));
    this.dest[i * 2 + 1] = z.maxZ - z.spacing * (0.5 + Math.floor(k / cols));
  }

  private needsSmartRth(i: number): boolean {
    const b = i * 3;
    const dx = this.home[b] - this.pos[b];
    const dz = this.home[b + 2] - this.pos[b + 2];
    const dist = Math.hypot(dx, dz);
    if (dist < 5) return false;
    // Tegenwind op de terugweg vertraagt ons.
    this.world.weather.windAt(this.pos[b], 15, this.pos[b + 2], this.tmp);
    const headwind = -(this.tmp[0] * dx + this.tmp[2] * dz) / dist;
    const ground = Math.max(1, DRONE.maxSpeed * 0.8 - headwind);
    const seconds = dist / ground + Math.abs(this.pos[b + 1] - this.home[b + 1]) / 2 + 15;
    const needWh = (HOVER_POWER_CRUISE * seconds) / 3600;
    const reserveWh = (DRONE.batteryWh * RULES.batteryCriticalPct) / 100;
    return this.batteryWh[i] < needWh * RULES.rthEnergyMargin + reserveWh;
  }

  /**
   * Vliegt er een drone horizontaal door de kolom waar we in willen stijgen (dir 1) of zakken (dir -1)?
   * Dan wachten we even: verticaal verkeer geeft voorrang aan wie al in zijn laag vliegt.
   */
  private columnBusy(i: number, x: number, y: number, z: number, dir: 1 | -1): boolean {
    let busy = false;
    const check = (j: number) => {
      if (busy || j === i) return;
      const m = this.mode[j] as Mode;
      if (m !== Mode.ReturnHome && m !== Mode.Mission && m !== Mode.Hold) return;
      const jb = j * 3;
      const ahead = (this.pos[jb + 1] - y) * dir;
      if (ahead > -2 && ahead < 10 && Math.hypot(x - this.pos[jb], z - this.pos[jb + 2]) < 7) busy = true;
    };
    this.hash.query(x, y, z, check);
    this.hash.query(x, y + 8 * dir, z, check);
    return busy;
  }

  private onPadColumn(i: number): boolean {
    const m = this.mode[i];
    if (m !== Mode.Landing && m !== Mode.TakingOff) return false;
    return Math.hypot(this.pos[i * 3] - this.dest[i * 2], this.pos[i * 3 + 2] - this.dest[i * 2 + 1]) < 1.5;
  }

  private neighbourWithGps(i: number): boolean {
    const b = i * 3;
    let found = false;
    this.hash.query(this.pos[b], this.pos[b + 1], this.pos[b + 2], (j) => {
      if (j !== i && this.gpsOk[j] && this.telemetryOk[j]) found = true;
    });
    return found;
  }

  /** Gewenste snelheid volgens de modus, dan veiligheidslagen, dan fysica. */
  private fly(i: number, dt: number): void {
    const b = i * 3;
    const m = this.mode[i] as Mode;
    let x = this.pos[b], y = this.pos[b + 1], z = this.pos[b + 2];
    let vx = this.vel[b], vy = this.vel[b + 1], vz = this.vel[b + 2];
    const surface = this.world.surfaceAt(x, z);
    const height = y - surface;
    const overWater = this.world.isWater(x, z);

    // 1. Wat wil de drone?
    let dvx = 0, dvy = 0, dvz = 0;
    const isPlayer = this.hasPlayer && i === 0;
    if (m === Mode.TakingOff) {
      // Verticaal tot de eigen transitlaag, pas dan horizontaal.
      // Niet omhoog door een laag waar net een andere drone passeert.
      dvy = this.columnBusy(i, x, y, z, 1) ? 0 : 3;
      if (height > this.rthAlt[i]) this.mode[i] = Mode.Mission;
    } else if (m === Mode.Mission) {
      if (isPlayer) {
        dvx = this.playerInput.x * DRONE.maxSpeed;
        dvz = this.playerInput.z * DRONE.maxSpeed;
        dvy = this.playerInput.y * 3;
      } else {
        this.missionTarget(i);
        const tx = this.target[b] - x, ty = this.target[b + 1] - y, tz = this.target[b + 2] - z;
        const speed = Math.min(DRONE.missionSpeed, Math.hypot(tx, ty, tz) * 0.8);
        const d = Math.hypot(tx, ty, tz) || 1;
        dvx = (tx / d) * speed;
        dvy = (ty / d) * speed;
        dvz = (tz / d) * speed;
      }
    } else if (m === Mode.ReturnHome) {
      let gx = this.dest[i * 2], gz = this.dest[i * 2 + 1];
      // Storm: laag over het water tot voor de noodlandingszone, pas dan de kade op.
      if (this.lowRth[i] && x > EMERGENCY_ZONE.maxX) {
        gx = (EMERGENCY_ZONE.minX + EMERGENCY_ZONE.maxX) / 2;
        gz = SHORELINE_Z + 10;
      }
      const hx = gx - x, hz = gz - z;
      const dist = Math.hypot(hx, hz);
      const alt = this.lowRth[i] ? QUAY_HEIGHT + 8 : this.home[b + 1] + this.rthAlt[i];
      if (dist < 2.5 && gx === this.dest[i * 2]) {
        this.mode[i] = Mode.Landing;
      } else {
        dvy = Math.max(-2.5, Math.min(3, (alt - y) * 0.8));
        // Eerst op hoogte, dan pas vliegen (zoals DJI).
        const ready = Math.abs(alt - y) < 4 ? 1 : 0.2;
        // In een zwerm keren we trager terug dan het maximum: meer tijd om uit te wijken.
        const s = Math.min(DRONE.missionSpeed, dist * 0.6) * ready;
        dvx = (hx / dist) * s;
        dvz = (hz / dist) * s;
      }
    } else if (m === Mode.Landing) {
      if (overWater) {
        this.mode[i] = Mode.ReturnHome;
      } else {
        // Pas zakken als er onder ons niemand meer horizontaal passeert (terugkerende drones).
        dvy = this.columnBusy(i, x, y, z, -1) ? 0 : height > 5 ? -2.5 : -DRONE.slowDescent;
        // Boven het eigen plekje blijven hangen (zoals precisielanding met de onderste camera).
        const px = this.dest[i * 2] - x, pz = this.dest[i * 2 + 1] - z;
        if (Math.hypot(px, pz) < 4) {
          dvx = px * 0.8;
          dvz = pz * 0.8;
        }
      }
    }
    // Hold: alles 0 = remmen en stilhangen.

    // Waar zijn we binnen ~1,5 s? Gebruikt voor de landcorridor en obstakels.
    const lookX = x + vx * 1.5, lookZ = z + vz * 1.5;

    if (m !== Mode.MotorsOff) {
      // 1b. Landcorridor: boven de kade horizontaal enkel hoog genoeg, boven de mensen.
      // Uitzondering: bij storm naar de afgezette noodlandingszone (geen publiek, laag = minder wind).
      const transit = (m === Mode.Mission || m === Mode.ReturnHome || m === Mode.Hold) && !this.lowRth[i];
      if (transit && (!overWater || !this.world.isWater(lookX, lookZ))) {
        const floor = staticTop(lookX, lookZ) > -Infinity ? Math.max(surface, staticTop(lookX, lookZ)) : surface;
        if (y - floor < RULES.landTransitHeight) {
          dvy = Math.max(dvy, 2.5);
          const k = y - floor < RULES.landTransitHeight - 4 ? 0.05 : 0.5;
          dvx *= k;
          dvz *= k;
        }
      }

      // 2. Afstand tot andere drones (ook de speler en drones van andere laptops).
      // We kijken 0,6 s vooruit: twee drones die naar elkaar toe vliegen, wijken al op tijd uit.
      // Platformen liggen 2 m uit elkaar: bij verticaal opstijgen/landen mag het dichter.
      const vertical = this.onPadColumn(i);
      const baseSep = this.mission === "show" && m === Mode.Mission ? RULES.showSeparation : RULES.separation;
      this.hash.query(x, y, z, (j) => {
        if (j === i) return;
        const jb = j * 3;
        const ex = x - this.pos[jb], ey = y - this.pos[jb + 1], ez = z - this.pos[jb + 2];
        const d = Math.hypot(ex, ey, ez);
        if (d < DRONE.collisionRadius && j > i && this.mode[j] !== Mode.Crashed) {
          this.collide(i, j);
          return;
        }
        // Twee drones die allebei recht boven hun eigen platform stijgen/zakken mogen dichter (platformen 2 m).
        const sep = vertical && this.onPadColumn(j) ? 1.2 : baseSep;
        const tau = 1;
        const px = ex + (vx - this.vel[jb]) * tau, py = ey + (vy - this.vel[jb + 1]) * tau, pz = ez + (vz - this.vel[jb + 2]) * tau;
        const dp = Math.hypot(px, py, pz);
        const [ux, uy, uz, dd] = dp < d ? [px, py, pz, dp] : [ex, ey, ez, d];
        if (dd < sep && dd > 1e-6) {
          const push = ((sep - dd) / sep) * 8;
          dvx += (ux / dd) * push;
          dvy += (uy / dd) * push;
          dvz += (uz / dd) * push;
          // Naderingssnelheid wegwerken: twee drones die naar elkaar toe drijven, remmen samen af.
          const closing = -((vx - this.vel[jb]) * ex + (vy - this.vel[jb + 1]) * ey + (vz - this.vel[jb + 2]) * ez) / d;
          if (closing > 0) {
            dvx += (ex / d) * closing;
            dvy += (ey / d) * closing;
            dvz += (ez / d) * closing;
          }
        }
      });
      for (let r = 0; r < this.remote.length; r += 3) {
        const ex = x - this.remote[r], ey = y - this.remote[r + 1], ez = z - this.remote[r + 2];
        const d = Math.hypot(ex, ey, ez);
        if (d < RULES.separation && d > 1e-6) {
          const push = ((RULES.separation - d) / RULES.separation) * 5;
          dvx += (ex / d) * push;
          dvz += (ez / d) * push;
        }
      }

      // 3. Mensen: nooit laag boven iemand hangen.
      for (const p of this.world.people) {
        const ex = x - p.x, ez = z - p.z;
        const d = Math.hypot(ex, ez);
        const above = y - (surface + 1.8);
        if (d < RULES.personBuffer && above < RULES.personBufferCeiling) {
          const away = ((RULES.personBuffer - d) / RULES.personBuffer) * 3;
          dvx += (ex / (d || 1)) * away;
          dvz += (ez / (d || 1)) * away;
          if (m !== Mode.Landing) dvy = Math.max(dvy, 2);
          else dvy = Math.max(dvy, 0);
          if (d < 3 && above < 10) this.stats.overPeopleSeconds += dt;
        }
      }

      // 4. Vaste obstakels (vuurtoren, kraan, mast): vooruitkijken en erover klimmen.
      const obstacle = m === Mode.Landing ? staticTop(lookX, lookZ) : obstacleAlong(x, z, vx, vz);
      if (obstacle > -Infinity && y < obstacle + RULES.obstacleClearance && m !== Mode.Landing) {
        dvy = Math.max(dvy, (obstacle + RULES.obstacleClearance - y) * 1.5 + 1);
        if (y < obstacle + 1) {
          dvx *= 0.2;
          dvz *= 0.2;
        }
      }

      // 5. Golven: vooruitkijken naar de hoogste top en nooit te laag komen.
      if (overWater || this.world.isWater(lookX, lookZ)) {
        const crest = this.world.ocean.crestAhead(x, z, vx, vz, this.world.time);
        const clearance = y - crest;
        const level = clearance < WAVE.critical ? WaveWarn.Critical : clearance < WAVE.warn ? WaveWarn.Near : WaveWarn.None;
        if (level === WaveWarn.Critical && this.waveWarn[i] !== WaveWarn.Critical) {
          this.stats.waveAlarms++;
          this.count("golf te dichtbij: noodklim", "alarm");
        }
        this.waveWarn[i] = level;
        if (clearance < WAVE.floor) dvy = Math.max(dvy, (WAVE.floor - clearance) * 2 + 1.5);
      } else this.waveWarn[i] = WaveWarn.None;

      // 6. Geofence: horizontaal en in hoogte.
      const fx = x - GEOFENCE.x, fz = z - GEOFENCE.z;
      const fd = Math.hypot(fx, fz);
      // We remmen op tijd: de snelheid naar buiten is nooit groter dan wat we nog kunnen afremmen.
      const brake = 4;
      if (fd > GEOFENCE.radius - 40) {
        const room = Math.max(0, GEOFENCE.radius - 2 - fd);
        const maxOut = Math.sqrt(2 * brake * room);
        const out = (dvx * fx + dvz * fz) / fd;
        if (out > maxOut) {
          dvx -= (fx / fd) * (out - maxOut);
          dvz -= (fz / fd) * (out - maxOut);
        }
        if (fd > GEOFENCE.radius - 2) {
          dvx -= (fx / fd) * 1.5;
          dvz -= (fz / fd) * 1.5;
        }
      }
      const headroom = Math.max(0, RULES.geofenceAltitude - 1 - y);
      dvy = Math.min(dvy, Math.sqrt(2 * brake * headroom));
      if (y > RULES.geofenceAltitude) dvy = Math.min(dvy, -1);

      // Speedlimieten.
      const hs = Math.hypot(dvx, dvz);
      if (hs > DRONE.maxSpeed) {
        dvx *= DRONE.maxSpeed / hs;
        dvz *= DRONE.maxSpeed / hs;
      }
      dvy = Math.max(-DRONE.maxDescent, Math.min(DRONE.maxAscent, dvy));
    }

    // 7. Fysica: luchtweerstand t.o.v. de wind, beperkte kanteling, turbulentie.
    this.world.weather.windAt(x, Math.max(0, height), z, this.tmp);
    const wx = this.tmp[0], wz = this.tmp[2];
    const rx = vx - wx, ry = vy, rz = vz - wz;
    const air = Math.hypot(rx, ry, rz);
    const ax0 = -DRAG_K * rx * air, ay0 = -DRAG_K * ry * air, az0 = -DRAG_K * rz * air;

    let ax: number, ay: number, az: number, tiltFrac = 0;
    if (m === Mode.MotorsOff) {
      ax = ax0;
      ay = ay0 - G;
      az = az0;
    } else {
      let cx: number, cz: number;
      const hasPosition = this.gpsOk[i] || this.neighbourWithGps(i);
      if (hasPosition) {
        // Snelheidsregelaar met feedforward tegen de luchtweerstand.
        cx = 2.5 * (dvx - vx) - ax0;
        cz = 2.5 * (dvz - vz) - az0;
      } else {
        // ATTI-modus: zonder positie houdt de drone enkel zijn stand vast en drijft hij mee met de wind.
        cx = 0;
        cz = 0;
      }
      const ch = Math.hypot(cx, cz);
      if (ch > MAX_TILT_ACCEL) {
        cx *= MAX_TILT_ACCEL / ch;
        cz *= MAX_TILT_ACCEL / ch;
      }
      tiltFrac = Math.min(1, ch / MAX_TILT_ACCEL);
      const cy = Math.max(-6, Math.min(6, 3 * (dvy - vy) - ay0));
      const turb = 0.35 * this.world.weather.gustiness * Math.hypot(wx, wz);
      ax = cx + ax0 + turb * this.rng.gauss();
      ay = cy + ay0 + 0.3 * turb * this.rng.gauss();
      az = cz + az0 + turb * this.rng.gauss();
    }

    vx += ax * dt;
    vy += ay * dt;
    vz += az * dt;
    x += vx * dt;
    y += vy * dt;
    z += vz * dt;

    // 8. Batterij: zweven + kantelen + luchtsnelheid + stijgen. Regen kost wat extra.
    if (m !== Mode.MotorsOff) {
      const climb = Math.max(0, vy) * DRONE.massKg * G / 0.5;
      const power = DRONE.hoverPowerW * (1 + 0.5 * tiltFrac * tiltFrac + 0.004 * air * air) + climb;
      this.batteryWh[i] = Math.max(0, this.batteryWh[i] - (power * (1 + 0.05 * this.world.weather.rain) * dt) / 3600);
    }

    this.pos[b] = x;
    this.pos[b + 1] = y;
    this.pos[b + 2] = z;
    this.vel[b] = vx;
    this.vel[b + 1] = vy;
    this.vel[b + 2] = vz;

    // 9. Contact met grond, water of obstakel.
    const below = this.world.surfaceAt(x, z);
    if (y <= below) this.touchdown(i, below);
    else if (this.mode[i] !== Mode.MotorsOff && this.mode[i] !== Mode.Landing && y < staticTop(x, z)) this.crash(i, false);

    if (this.telemetryOk[i] && this.linkAge[i] < 1) {
      this.lastKnown[b] = this.pos[b];
      this.lastKnown[b + 1] = this.pos[b + 1];
      this.lastKnown[b + 2] = this.pos[b + 2];
    }
  }

  private touchdown(i: number, surface: number): void {
    const b = i * 3;
    const impact = -this.vel[b + 1];
    const water = this.world.isWater(this.pos[b], this.pos[b + 2]);
    const m = this.mode[i] as Mode;
    if (!water && (m === Mode.Landing || (m === Mode.MotorsOff && impact < 3))) {
      this.mode[i] = Mode.Landed;
      this.pos[b + 1] = surface;
      this.vel.fill(0, b, b + 3);
      if (m === Mode.Landing) this.count("veilig geland", "info");
      return;
    }
    this.pos[b + 1] = surface;
    this.crash(i, water);
  }

  private crash(i: number, water: boolean): void {
    const b = i * 3;
    if (water) this.stats.ditched++;
    else this.stats.crashedOnLand++;
    if (this.mode[i] !== Mode.MotorsOff) this.stats.collisions++;
    for (const p of this.world.people) {
      if (Math.hypot(p.x - this.pos[b], p.z - this.pos[b + 2]) < 1.2) this.stats.personHits++;
    }
    this.mode[i] = Mode.Crashed;
    this.vel.fill(0, b, b + 3);
    this.count(water ? "in zee beland" : "neergestort", "alarm");
  }

  private collide(i: number, j: number): void {
    const b = i * 3;
    const where = `${this.pos[b].toFixed(0)}, ${this.pos[b + 1].toFixed(0)}, ${this.pos[b + 2].toFixed(0)}`;
    this.note(`Botsing tussen drone ${i} (${MODE_LABEL[this.mode[i] as Mode]}) en ${j} (${MODE_LABEL[this.mode[j] as Mode]}) op ${where}.`, "alarm");
    this.mode[i] = Mode.MotorsOff;
    this.mode[j] = Mode.MotorsOff;
    this.reason[i] = Reason.MotorFailure;
    this.reason[j] = Reason.MotorFailure;
    this.stats.collisions++;
  }

  // ---------------------------------------------------------------- missies

  private missionTarget(i: number): void {
    const b = i * 3;
    const t = this.target;
    const searchIndex = i - (this.hasPlayer ? 1 : 0);
    if (this.mission === "show") {
      t[b] = this.formation[b];
      t[b + 1] = this.formation[b + 1];
      t[b + 2] = this.formation[b + 2];
    } else if (this.mission === "search" && searchIndex >= 0 && searchIndex < this.searchTeam) {
      this.searchTarget(searchIndex, b);
    } else if (this.mission === "follow" && this.hasPlayer && searchIndex >= 0 && searchIndex < this.followers) {
      // V-formatie achter de speler, met minstens 6 m tussenruimte.
      const side = searchIndex % 2 === 0 ? 1 : -1;
      const rank = Math.floor(searchIndex / 2) + 1;
      const px = this.pos[0], py = this.pos[1], pz = this.pos[2];
      let hx = this.vel[0], hz = this.vel[2];
      const hl = Math.hypot(hx, hz);
      if (hl < 0.5) {
        hx = 0;
        hz = 1;
      } else {
        hx /= hl;
        hz /= hl;
      }
      t[b] = px - hx * 6 * rank + -hz * side * 6 * rank;
      t[b + 1] = py + 1 + rank;
      t[b + 2] = pz - hz * 6 * rank + hx * side * 6 * rank;
    } else {
      // Parkeren: een raster in lagen boven het water vlak voor de kade, niet boven de steiger (vissers).
      const cols = 24;
      const k = i % (cols * 10);
      const layer = Math.floor(i / (cols * 10));
      const c = k % cols;
      t[b] = c < cols / 2 ? -(10 + c * 4.5) : 10 + (c - cols / 2) * 4.5;
      t[b + 1] = 14 + layer * 4;
      t[b + 2] = -45 + Math.floor(k / cols) * 4.5;
    }
    if (this.scatter && this.hasPlayer) {
      const ex = this.pos[b] - this.scatter.x, ez = this.pos[b + 2] - this.scatter.z;
      const d = Math.hypot(ex, ez);
      if (d < 70 && d > 0.1) {
        t[b] = this.pos[b] + (ex / d) * 30;
        t[b + 2] = this.pos[b + 2] + (ez / d) * 30;
      }
    }
  }

  private searchTarget(k: number, b: number): void {
    const t = this.target;
    const bottle = this.world.bottle;
    if (bottle.found) {
      // Rond de fles cirkelen op veilige afstand, de vinder er recht boven.
      if (this.stats.foundByDrone === k + (this.hasPlayer ? 1 : 0)) {
        t[b] = bottle.x;
        t[b + 2] = bottle.z;
      } else {
        const a = (k / this.searchTeam) * Math.PI * 2 + this.time * 0.2;
        t[b] = bottle.x + Math.cos(a) * 16;
        t[b + 2] = bottle.z + Math.sin(a) * 16;
      }
      t[b + 1] = 12;
      return;
    }
    // Elke drone krijgt een strook van de zee en maakt er een grasmaaierpatroon in.
    const minX = -120, maxX = 120, minZ = -40, maxZ = 125;
    const width = (maxX - minX) / this.searchTeam;
    const x0 = minX + k * width;
    const legs = Math.max(2, Math.floor(width / 10));
    const period = 300;
    const phase = ((this.time / period) % 1) * legs;
    const leg = Math.floor(phase);
    const f = phase - leg;
    t[b] = x0 + (leg + 0.5) * (width / legs);
    t[b + 2] = leg % 2 === 0 ? minZ + f * (maxZ - minZ) : maxZ - f * (maxZ - minZ);
    t[b + 1] = 10;
  }

  /** Gesimuleerde "AI-camera": hoe dichter en hoe lager, hoe groter de kans dat de fles herkend wordt. */
  private detectBottle(dt: number): void {
    const bottle = this.world.bottle;
    if (bottle.found) return;
    const start = this.hasPlayer ? 1 : 0;
    for (let i = start; i < Math.min(this.n, start + this.searchTeam); i++) {
      if (this.visibleMode(i) !== Mode.Mission) continue;
      const b = i * 3;
      const h = this.pos[b + 1] - this.world.surfaceAt(this.pos[b], this.pos[b + 2]);
      const footprint = h * 0.84;
      const d = Math.hypot(bottle.x - this.pos[b], bottle.z - this.pos[b + 2]);
      if (d > footprint) continue;
      const confidence = (1 - d / footprint) * (1 - 0.7 * this.world.weather.rain) * Math.max(0.2, 1 - this.world.ocean.hs / 6);
      if (this.rng.next() < confidence * 1.5 * dt) {
        this.markFound("zwerm", i);
        return;
      }
    }
  }

  private markFound(by: "zwerm" | "speler", drone: number): void {
    this.world.bottle.found = true;
    this.stats.foundBy = by;
    this.stats.foundAt = this.time;
    this.stats.foundByDrone = drone;
    this.note(by === "speler" ? "Jij vond de fles! 📸" : `Drone ${drone} vond de fles (AI-camera).`, "info");
  }

  /** HOWEST in lichtpunten boven de zee, gericht naar de kade. */
  private computeFormation(): void {
    const font: Record<string, string[]> = {
      H: ["10001", "10001", "10001", "11111", "10001", "10001", "10001"],
      O: ["01110", "10001", "10001", "10001", "10001", "10001", "01110"],
      W: ["10001", "10001", "10001", "10101", "10101", "11011", "10001"],
      E: ["11111", "10000", "10000", "11110", "10000", "10000", "11111"],
      S: ["01111", "10000", "10000", "01110", "00001", "00001", "11110"],
      T: ["11111", "00100", "00100", "00100", "00100", "00100", "00100"],
    };
    const pixels: [number, number][] = [];
    [..."HOWEST"].forEach((ch, li) =>
      font[ch].forEach((row, r) =>
        [...row].forEach((bit, c) => {
          if (bit === "1") pixels.push([li * 6 + c, 6 - r]);
        }),
      ),
    );
    const slots = this.n - (this.hasPlayer ? 1 : 0);
    const gap = 1.8;
    // Twee lagen diep; de tekst mag niet breder worden dan ~190 m.
    const depth = slots >= pixels.length * 2 ? 2 : 1;
    const maxSub = Math.floor(190 / (36 * gap));
    const sub = Math.max(1, Math.min(maxSub, Math.floor(Math.sqrt(slots / (pixels.length * depth)))));
    const pts: number[][] = [];
    for (let layer = 0; layer < depth; layer++)
      for (const [px, py] of pixels)
        for (let a = 0; a < sub; a++) for (let c = 0; c < sub; c++) pts.push([px * sub + a, py * sub + c, layer]);
    const width = 6 * 6 * sub;
    const coords = pts.slice(0, slots).map(([u, v, l]) => [(u - width / 2) * gap, 14 + v * gap, 45 + l * 2.5]);
    // Overschot: een ring onder de letters.
    for (let k = coords.length; k < slots; k++) {
      const a = (k / Math.max(1, slots - pts.length)) * Math.PI * 2;
      coords.push([Math.cos(a) * 60, 10, 45 + Math.sin(a) * 25]);
    }
    // Wie links staat op de kade, vliegt naar links in de formatie: minder kruisende banen.
    const ids = [...Array(this.n).keys()].filter((i) => !(this.hasPlayer && i === 0));
    ids.sort((p, q) => this.home[p * 3] - this.home[q * 3]);
    const sorted = coords.slice(0, ids.length).sort((p, q) => p[0] - q[0]);
    ids.forEach((id, k) => this.formation.set(sorted[k], id * 3));
  }

  // ---------------------------------------------------------------- logboek

  private pickAirborne(): number {
    const start = this.hasPlayer ? 1 : 0;
    const candidates: number[] = [];
    for (let i = start; i < this.n; i++) if (isAirborne(this.mode[i] as Mode) && this.telemetryOk[i]) candidates.push(i);
    return candidates.length ? candidates[this.rng.int(candidates.length)] : -1;
  }

  private count(key: string, level: LogEntry["level"]): void {
    const p = this.pending.get(key);
    if (p) p.n++;
    else this.pending.set(key, { n: 1, level });
  }

  private flush(force: boolean): void {
    if (!force && this.time < this.flushAt) return;
    this.flushAt = this.time + 0.5;
    for (const [key, { n, level }] of this.pending) this.note(`${n} drone${n === 1 ? "" : "s"}: ${key}`, level);
    this.pending.clear();
  }

  note(text: string, level: LogEntry["level"]): void {
    this.log.push({ t: this.time, text, level });
    if (this.log.length > 200) this.log.splice(0, this.log.length - 200);
  }
}
