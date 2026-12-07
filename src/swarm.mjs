// De grote zwerm (tot 1.000 civiele drones). Elke drone vliegt zelf: hij kiest een
// bestemming in zijn sector, versnelt en remt zoals een echte quadcopter, houdt afstand van
// andere drones, vliegt over bomen, de grot en de vuurtoren heen, ontwijkt ballonnen en
// meeuwen en maakt plaats voor spelers. Spelmeters en spelwaarden, geen fabrieksgegevens.
//
// Rekentijd: een ruimterooster voor de buren en een vooraf berekende hoogtekaart van alle
// obstakels, zodat 1.000 drones per beeld maar enkele duizenden afstanden kosten.
import {COAST_CEILING,SHORE_Z,currentWorldSeed,landUnderDrone,limitFlight} from './coast.mjs';
import {BALLOON,BIRD,DRONE_RADIUS,HAZARD_MARGIN,mix} from './hazards.mjs';

export const SWARM = Object.freeze({
  maxSpeed: 5.2, accel: 3.4, climb: 2.6, sink: 2, separation: 2.6, clearance: 3, deckRadius: 12,
  pilotRoom: 6, lookahead: [1.2, 2.6, 4.4],
});

// Hoogste obstakel per vierkante meter boven land, met de straal van een drone erbij.
const GRID = {minX: -40, maxX: 40, minZ: SHORE_Z - 2, maxZ: 78, step: 1};
let tops = null;
let terrainSeed;
const extraTops = new Map();
function obstacleGrid() {
  if (tops) return tops;
  const w = (GRID.maxX - GRID.minX) / GRID.step + 1, h = (GRID.maxZ - GRID.minZ) / GRID.step + 1;
  tops = new Float32Array(w * h);
  for (let j = 0; j < h; j++) for (let i = 0; i < w; i++) {
    tops[j * w + i] = landUnderDrone(GRID.minX + i * GRID.step, GRID.minZ + j * GRID.step, 1.24);
  }
  tops.w = w;
  return tops;
}
/** Hoogste vaste obstakel onder een drone op (x, z); -Infinity boven open zee. */
export function obstacleBelow(x, z) {
  const seed = currentWorldSeed();
  if (seed !== terrainSeed) {
    terrainSeed = seed;
    tops = null;
    extraTops.clear();
  }
  if (z < GRID.minZ || z > GRID.maxZ || x < GRID.minX || x > GRID.maxX) {
    const u = Math.round(x), v = Math.round(z);
    const key = u + ',' + v;
    if (!extraTops.has(key)) {
      if (extraTops.size >= 16000) extraTops.clear();
      extraTops.set(key, landUnderDrone(u, v, 1.24));
    }
    return extraTops.get(key);
  }
  const g = obstacleGrid();
  return g[Math.round((z - GRID.minZ) / GRID.step) * g.w + Math.round((x - GRID.minX) / GRID.step)];
}

// Sectoren: zee, branding, strand, duinen en bos. Elke drone hoort bij één sector en
// kiest daar steeds een nieuwe bestemming, met een eigen vlieghoogte binnen een band.
const SECTORS = [
  {name: 'open zee', minX: -36, maxX: 36, minZ: -34, maxZ: 12, low: 7, high: 18},
  {name: 'branding', minX: -36, maxX: 36, minZ: 10, maxZ: 34, low: 6, high: 14},
  {name: 'strand', minX: -34, maxX: 34, minZ: 36, maxZ: 48, low: 8, high: 15},
  {name: 'bos', minX: -34, maxX: 34, minZ: 50, maxZ: 74, low: 16, high: 24},
];

function pickGoal(d, salt) {
  const s = SECTORS[d.sector];
  for (let attempt = 0; attempt < 6; attempt++) {
    const x = s.minX + (s.maxX - s.minX) * mix(d.i * 31 + salt, 11 + attempt);
    const z = s.minZ + (s.maxZ - s.minZ) * mix(d.i * 31 + salt, 23 + attempt);
    const limited = limitFlight(x, z);
    if (Math.hypot(limited.x, limited.z) < SWARM.deckRadius + 2) continue;
    d.gx = limited.x; d.gz = limited.z;
    return;
  }
  d.gx = s.minX + 3; d.gz = (s.minZ + s.maxZ) / 2;
}

/** Maakt n drones verspreid over de sectoren, elk met een eigen hoogte en tempo. */
export function createSwarm(n) {
  const drones = [];
  for (let i = 0; i < n; i++) {
    const sector = Math.floor(mix(i, 3) * SECTORS.length);
    const s = SECTORS[sector];
    const d = {i, sector, x: 0, y: 0, z: 0, vx: 0, vy: 0, vz: 0, yaw: mix(i, 5) * 6.283, pitch: 0, roll: 0,
      cruise: s.low + (s.high - s.low) * mix(i, 7), pace: .62 + .38 * mix(i, 9), legs: 0, gx: 0, gz: 0,
      task: 'vliegt naar ' + s.name, hold: 0};
    pickGoal(d, 0);
    // Start halfweg een reis, zodat de zwerm meteen verspreid en in beweging is.
    const from = limitFlight(s.minX + (s.maxX - s.minX) * mix(i, 13), s.minZ + (s.maxZ - s.minZ) * mix(i, 17));
    d.x = from.x; d.z = from.z;
    if (Math.hypot(d.x, d.z) < SWARM.deckRadius) { d.x += SWARM.deckRadius * Math.sign(d.x || 1); }
    d.y = Math.max(d.cruise, obstacleBelow(d.x, d.z) + SWARM.clearance);
    drones.push(d);
  }
  return drones;
}

// Ruimterooster voor de buren: cellen van 4 m.
const CELL = 4;
const key = (x, z) => ((Math.floor(x / CELL) + 512) << 10) | (Math.floor(z / CELL) + 512);

/**
 * Eén stap voor de hele zwerm.
 * pilots: spelers {x,y,z,vx,vz}. hazards: ballonnen en meeuwen {x,y,z,kind}. wave(x,z): golfhoogte.
 */
export function stepSwarm(drones, t, dt, pilots = [], hazards = [], wave = () => 0, badWeather = false) {
  if (dt <= 0) return;
  const grid = new Map();
  for (const d of drones) {
    const k = key(d.x, d.z);
    let cell = grid.get(k);
    if (!cell) grid.set(k, cell = []);
    cell.push(d);
  }
  const hazardGrid = new Map();
  for (const h of hazards) {
    const k = key(h.x, h.z);
    let cell = hazardGrid.get(k);
    if (!cell) hazardGrid.set(k, cell = []);
    cell.push(h);
  }
  const maxSpeed = SWARM.maxSpeed * (badWeather ? .55 : 1);
  for (const d of drones) {
    // 1. Bestemming: aangekomen? Even filmen en dan een nieuwe kiezen.
    let toX = d.gx - d.x, toZ = d.gz - d.z;
    const far = Math.hypot(toX, toZ);
    if (far < 2.5) {
      if (d.hold <= 0) d.hold = 1.5 + 3 * mix(d.i, 40 + d.legs);
      d.hold -= dt;
      d.task = 'filmt ' + SECTORS[d.sector].name;
      if (d.hold <= 0) {
        d.legs++;
        // Af en toe verhuist een drone naar een buursector: de zwerm blijft door elkaar vliegen.
        if (mix(d.i, 60 + d.legs) < .25) d.sector = Math.max(0, Math.min(SECTORS.length - 1, d.sector + (mix(d.i, 70 + d.legs) < .5 ? -1 : 1)));
        const s = SECTORS[d.sector];
        d.cruise = s.low + (s.high - s.low) * mix(d.i, 80 + d.legs);
        pickGoal(d, d.legs);
        d.task = 'vliegt naar ' + s.name;
      }
      toX = d.gx - d.x; toZ = d.gz - d.z;
    }
    // Aankomen zonder doorschieten: remafstand v²/2a.
    const dist = Math.max(.001, Math.hypot(toX, toZ));
    const cruise = maxSpeed * d.pace;
    const want = Math.min(cruise, Math.sqrt(2 * SWARM.accel * .8 * Math.max(0, dist - 1.5)));
    let ax = (toX / dist * want - d.vx) * 1.6, az = (toZ / dist * want - d.vz) * 1.6;
    const seek = Math.hypot(ax, az);
    if (seek > SWARM.accel) { ax *= SWARM.accel / seek; az *= SWARM.accel / seek; }
    // Uitwijken telt apart en mag harder: veiligheid gaat voor de bestemming.
    let ox = 0, oz = 0, oy = 0;

    // 2. Afstand houden van buren (ruimterooster, 3x3 cellen).
    let crowd = 0;
    const cx = Math.floor(d.x / CELL), cz = Math.floor(d.z / CELL);
    for (let i = -1; i <= 1; i++) for (let j = -1; j <= 1; j++) {
      const cell = grid.get(((cx + i + 512) << 10) | (cz + j + 512));
      if (!cell) continue;
      for (const o of cell) {
        if (o === d) continue;
        const dy = d.y - o.y;
        if (Math.abs(dy) > 2.2) continue;
        // Kijk ook waar beide over een halve seconde zijn: zo wijken ze vóór het kruispunt uit.
        let dx = d.x - o.x, dz = d.z - o.z;
        const fx = dx + (d.vx - o.vx) * .5, fz = dz + (d.vz - o.vz) * .5;
        if (fx * fx + fz * fz < dx * dx + dz * dz) { dx = fx; dz = fz; }
        const r2 = dx * dx + dz * dz;
        if (r2 > SWARM.separation * SWARM.separation) continue;
        const r = Math.max(.05, Math.sqrt(r2)), push = (SWARM.separation - r) / SWARM.separation;
        const ux = r2 > 1e-6 ? dx / r : (d.i < o.i ? 1 : -1), uz = r2 > 1e-6 ? dz / r : 0;
        ox += ux * 12 * push * push * 2; oz += uz * 12 * push * push * 2;
        // Heel dichtbij op dezelfde hoogte: ook in de hoogte uit elkaar.
        if (push > .45 && Math.abs(dy) < 1.2) oy += (dy > 0 || (dy === 0 && d.i < o.i) ? 1 : -1) * 2.2 * push;
        crowd++;
      }
    }

    // 3. Ballonnen en meeuwen ontwijken, met een blik vooruit (ook die bewegen).
    let dodge = '';
    for (let i = -1; i <= 1; i++) for (let j = -1; j <= 1; j++) {
      const cell = hazardGrid.get(((cx + i + 512) << 10) | (cz + j + 512));
      if (!cell) continue;
      for (const h of cell) {
        const reach = (h.kind === 'ballon' ? BALLOON.radius : BIRD.radius) + DRONE_RADIUS + HAZARD_MARGIN + .4;
        const lead = .6;
        const dx = d.x + d.vx * lead - h.x, dy = d.y + d.vy * lead - h.y, dz = d.z + d.vz * lead - h.z;
        const r = Math.hypot(dx, dy, dz);
        if (r > reach + 1.2 || r < 1e-4) continue;
        const push = 14 * (reach + 1.2 - r) / (reach + 1.2);
        ox += dx / r * push; oz += dz / r * push;
        oy += dy / r * push * .35;
        dodge = h.kind;
      }
    }

    // 4. Voorrang voor spelers: ruim opzij en een laag hoger.
    let yielding = false;
    for (const p of pilots) {
      if (p.priority === false || !Number.isFinite(p.x + p.y + p.z)) continue;
      const dx = d.x - p.x, dz = d.z - p.z;
      const r = Math.hypot(dx, dz);
      if (r > SWARM.pilotRoom + 2 || Math.abs(d.y - p.y) > 4) continue;
      const push = 10 * (SWARM.pilotRoom + 2 - r) / (SWARM.pilotRoom + 2);
      const n = Math.max(.001, r);
      ox += dx / n * push; oz += dz / n * push;
      yielding = true;
    }

    // 5. Versnelling begrenzen: zo vliegt hij als een echte quadcopter, zonder knikken.
    const o = Math.hypot(ox, oz), limitO = SWARM.accel * 3;
    if (o > limitO) { ox *= limitO / o; oz *= limitO / o; }
    ax += ox; az += oz;
    d.vx += ax * dt; d.vz += az * dt;
    const v = Math.hypot(d.vx, d.vz), vmax = maxSpeed * (yielding ? 1.15 : 1);
    if (v > vmax) { d.vx *= vmax / v; d.vz *= vmax / v; }

    // 6. Hoogte: kruishoogte, maar altijd ruim over wat er vóór hem staat (bomen, grot, vuurtoren).
    let floor = Math.max(obstacleBelow(d.x, d.z), wave(d.x, d.z));
    for (const ahead of SWARM.lookahead) {
      floor = Math.max(floor, obstacleBelow(d.x + d.vx * ahead, d.z + d.vz * ahead));
    }
    let wantY = Math.max(d.cruise + (yielding ? 3 : 0), floor + SWARM.clearance);
    wantY = Math.min(COAST_CEILING - .5, wantY);
    const vyTarget = Math.max(-SWARM.sink, Math.min(SWARM.climb, (wantY - d.y) * 1.2));
    d.vy += (vyTarget - d.vy) * Math.min(1, 3 * dt) + Math.max(-4, Math.min(4, oy)) * dt;
    // Te laag boven een obstakel: horizontaal remmen tot hij hoog genoeg zit.
    const below = obstacleBelow(d.x + d.vx * .8, d.z + d.vz * .8);
    if (d.y < below + 1.4) { d.vx *= Math.exp(-6 * dt); d.vz *= Math.exp(-6 * dt); }

    // 7. Bewegen, binnen het zenderbereik en weg van de dekken van de spelers.
    let nx = d.x + d.vx * dt, nz = d.z + d.vz * dt;
    const lim = limitFlight(nx, nz);
    if (lim.limited) { nx = lim.x; nz = lim.z; d.vx *= .5; d.vz *= .5; pickGoal(d, ++d.legs); }
    const deck = Math.hypot(nx, nz);
    if (deck < SWARM.deckRadius) { const s = SWARM.deckRadius / Math.max(.001, deck); nx *= s; nz *= s; }
    d.x = nx; d.z = nz;
    d.y = Math.max(d.y + d.vy * dt, Math.max(obstacleBelow(d.x, d.z), wave(d.x, d.z)) + 1.4);

    // 8. Houding: neus in de vliegrichting, kantelen met de versnelling.
    const speed = Math.hypot(d.vx, d.vz);
    if (speed > .3) {
      const target = Math.atan2(d.vx, d.vz);
      let turn = target - d.yaw;
      turn -= 2 * Math.PI * Math.round(turn / (2 * Math.PI));
      d.yaw += turn * Math.min(1, 4 * dt);
    }
    const sin = Math.sin(d.yaw), cos = Math.cos(d.yaw);
    const forwardA = ax * sin + az * cos, sideA = ax * cos - az * sin;
    d.pitch += (Math.max(-.32, Math.min(.32, .045 * forwardA + .035 * speed)) - d.pitch) * Math.min(1, 6 * dt);
    d.roll += (Math.max(-.32, Math.min(.32, -.06 * sideA)) - d.roll) * Math.min(1, 6 * dt);

    if (dodge) d.task = dodge === 'ballon' ? 'ontwijkt een ballon' : 'ontwijkt meeuwen';
    else if (yielding) d.task = 'maakt plaats voor een speler';
    else if (crowd > 4) d.task = 'houdt afstand in de drukte';
    else if (far >= 2.5) d.task = (wantY > d.y + 1 ? 'klimt over ' : 'vliegt naar ') + SECTORS[d.sector].name;
  }
}

/** Hoeveel drones doen wat, voor het verslag onder de kaart. */
export function swarmReport(drones) {
  const tasks = new Map();
  for (const d of drones) {
    const task = d.task.replace(/ (naar|over) .*/, ' $1 een sector').replace(/^filmt .*/, 'filmt de kust');
    tasks.set(task, (tasks.get(task) || 0) + 1);
  }
  return [...tasks].sort((a, b) => b[1] - a[1]).slice(0, 5).map(([task, count]) => count + '× ' + task).join(' · ');
}

