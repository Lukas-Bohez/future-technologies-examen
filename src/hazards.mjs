// Bewegende obstakels in de lucht: ballonnen die strandgasten loslaten en zwermen meeuwen.
// Alles volgt uit de spelklok t, zonder toeval of toestand. Zo ziet elk scherm en de server
// (sea_hazards.go) op hetzelfde moment dezelfde ballon op dezelfde plek, en kan de server
// je drone er in een gedeelde vlucht omheen sturen. Spelmeters en spelwaarden.
//
// Verander je hier iets, draai dan `npm run hazards:data` (src/hazards-proef.json):
// de Go-test vergelijkt sea_hazards.go met die proefwaarden.
import {SHORE_Z,COAST_CEILING,coastHeight,currentWorldSeed} from './coast.mjs';
import {proceduralBiome,proceduralCellHeight} from './procedural-world.mjs';

export const BALLOON = Object.freeze({every:6, radius:.42, string:1.1, pop:COAST_CEILING+6});
export const BIRD = Object.freeze({radius:.38, perFlock:7});
// Hoeveel ruimte de stuurhulp rond een obstakel vrijhoudt, bovenop beide stralen.
export const HAZARD_MARGIN = .7;
export const DRONE_RADIUS = .55;

// Gehele hash (geen sinus): JS en Go geven exact dezelfde bits.
export function mix(k, salt) {
  let h = (Math.imul(k | 0, 0x9e3779b1) ^ Math.imul(salt | 0, 0x85ebca77)) >>> 0;
  h = Math.imul(h ^ (h >>> 15), 0x2c1b3c6d) >>> 0;
  h = Math.imul(h ^ (h >>> 12), 0x297a2d39) >>> 0;
  return ((h ^ (h >>> 15)) >>> 0) / 4294967296;
}

/** Ballon nummer k: waar en wanneer hij wordt losgelaten en hoe hij wegdrijft. */
export function balloonLaunch(k) {
  const x = -30 + 60 * mix(k, 1);
  const z = SHORE_Z + 2.5 + 6 * mix(k, 2);
  const ground = coastHeight(x, z);
  return {
    k, x, z, y: (Number.isFinite(ground) ? ground : .6) + 2.1, at: k * BALLOON.every,
    rise: .55 + .45 * mix(k, 3),
    // Landwind: de ballonnen drijven naar zee, waar de drones vliegen.
    wx: (mix(k, 4) - .5) * .9, wz: -(.55 + .5 * mix(k, 5)),
    color: Math.floor(mix(k, 6) * 4),
  };
}

/** Plaats van ballon k op tijd t, of null als hij nog niet los is of al gesprongen is. */
export function balloonAt(k, t) {
  const b = balloonLaunch(k);
  const age = t - b.at;
  if (age < 0) return null;
  // Eerst trekt het touwtje nog even, daarna stijgt hij gelijkmatig.
  const lift = b.rise * (age - .8 * (1 - Math.exp(-age / .8)));
  const y = b.y + lift;
  if (y > BALLOON.pop) return null;
  const sway = Math.sin(.9 * age + k) * .35;
  return {k, x: b.x + b.wx * age + sway, y, z: b.z + b.wz * age + .5 * sway, color: b.color, age};
}

/** Alle ballonnen die op tijd t in de lucht hangen. */
export function balloonsAt(t, out = []) {
  out.length = 0;
  if (t < 0) return out;
  const newest = Math.floor(t / BALLOON.every);
  for (let k = newest; k >= 0; k--) {
    const b = balloonAt(k, t);
    if (!b) {
      // Oudere ballonnen zijn zeker al gesprongen zodra deze ruim boven de grens is.
      if (t - k * BALLOON.every > 120) break;
      continue;
    }
    out.push(b);
  }
  return out;
}

// Drie zwermen meeuwen met elk een eigen lus: boven zee, langs het strand en boven het bos.
export const FLOCKS = Object.freeze([
  {cx: -4, cz: 6, rx: 24, rz: 15, y: 8.5, period: 46, phase: 0},
  {cx: 2, cz: 41, rx: 29, rz: 5, y: 10.5, period: 38, phase: 2.1},
  {cx: 8, cz: 60, rx: 19, rz: 9, y: 18.5, period: 52, phase: 4.2},
]);

/** Middelpunt en vliegrichting van zwerm f op tijd t. */
export function flockAt(f, t, c = FLOCKS[f]) {
  const a = 2 * Math.PI * t / c.period + c.phase;
  // Een lus met een lichte achtvorm en zwevende hoogte, zoals meeuwen op de wind.
  const x = c.cx + c.rx * Math.sin(a);
  const z = c.cz + c.rz * Math.sin(2 * a) * .5 + c.rz * .5 * Math.cos(a);
  const y = c.y + 1.4 * Math.sin(.31 * t + c.phase) + .6 * Math.sin(1.7 * a);
  const w = 2 * Math.PI / c.period;
  const vx = c.rx * Math.cos(a) * w;
  const vz = (c.rz * Math.cos(2 * a) - c.rz * .5 * Math.sin(a)) * w;
  return {x, y, z, heading: Math.atan2(vx, vz)};
}

/** Meeuw j van zwerm f op tijd t, in V-formatie achter de leider, met vleugelslag. */
export function birdAt(f, j, t, c = flockAt(f, t)) {
  const sin = Math.sin(c.heading), cos = Math.cos(c.heading);
  const rank = Math.ceil(j / 2), side = j === 0 ? 0 : (j % 2 ? 1 : -1) * rank * 1.05;
  const back = rank * .95 + .3 * Math.sin(.8 * t + j);
  const flap = Math.sin(7.5 * t + j * 1.3);
  return {f, j,
    x: c.x + side * cos - back * sin,
    y: c.y + .12 * flap - rank * .15,
    z: c.z - side * sin - back * cos,
    heading: c.heading, flap};
}

/** Alle meeuwen op tijd t. */
export function birdsAt(t, out = []) {
  out.length = 0;
  for (let f = 0; f < FLOCKS.length; f++) {
    const c = flockAt(f, t);
    for (let j = 0; j < BIRD.perFlock; j++) out.push(birdAt(f, j, t, c));
  }
  return out;
}

// ---- Kustleven op de procedurele stranden ----
// De wereld buiten het startvak is verdeeld in vakken van COAST_REGION meter. Een vak met
// een procedureel strand aan zee krijgt een vaste strandplek: daar cirkelt een zwerm
// meeuwen boven de branding en laten kinderen om de REGIONAL.every seconden een ballon
// los die met de landwind naar zee drijft. Alles volgt uit vak, wereldseed en klok, dus
// browser en server (sea_hazards.go) zien dezelfde plekken zonder iets uit te wisselen.
export const COAST_REGION = 96;
export const REGIONAL = Object.freeze({every: 9, launchSpread: 10, home: 12});
const STARTER = {minX: -64, maxX: 64, minZ: -60, maxZ: 124};
// Acht vaste richtingen zonder sinus: JS en Go rekenen bit voor bit hetzelfde.
const D = Math.SQRT1_2;
const DIRECTIONS = [[0, -1], [D, -D], [1, 0], [D, D], [0, 1], [-D, D], [-1, 0], [-D, -D]];
const siteCache = new Map();

/** Strandplek van vak (rx, rz) voor deze wereldseed, of null als het vak geen kust heeft. */
export function beachSite(rx, rz, seed = currentWorldSeed()) {
  const key = rx + ',' + rz + ',' + seed;
  if (siteCache.has(key)) return siteCache.get(key);
  let site = null;
  const id = (Math.imul(rx, 73856093) ^ Math.imul(rz, 19349663) ^ seed) | 0;
  for (let i = 0; i < 8 && !site; i++) {
    const x = rx * COAST_REGION + 8 + (COAST_REGION - 16) * mix(id, 10 + i);
    const z = rz * COAST_REGION + 8 + (COAST_REGION - 16) * mix(id, 30 + i);
    if (x > STARTER.minX && x < STARTER.maxX && z > STARTER.minZ && z < STARTER.maxZ) continue;
    if (proceduralBiome(x, z, seed) !== 'strand') continue;
    const ground = proceduralCellHeight(x, z, seed);
    if (!Number.isFinite(ground)) continue;
    const first = Math.floor(mix(id, 50) * 8);
    for (let d = 0; d < 8; d++) {
      const [sx, sz] = DIRECTIONS[(first + d) % 8];
      if (proceduralBiome(x + sx * 24, z + sz * 24, seed) !== 'zee') continue;
      site = {id, rx, rz, x, z, sx, sz, ground, offset: REGIONAL.every * mix(id, 51)};
      break;
    }
  }
  if (siteCache.size > 2048) siteCache.clear();
  siteCache.set(key, site);
  return site;
}

/** Strandplekken in de 3×3 vakken rond (x, z). */
export function beachSitesNear(x, z, seed = currentWorldSeed(), out = []) {
  out.length = 0;
  const cx = Math.floor(x / COAST_REGION), cz = Math.floor(z / COAST_REGION);
  for (let dz = -1; dz <= 1; dz++) for (let dx = -1; dx <= 1; dx++) {
    const site = beachSite(cx + dx, cz + dz, seed);
    if (site) out.push(site);
  }
  return out;
}

/** Ballon k van een strandplek: start naast de plek, drijft met de landwind naar zee. */
export function siteBalloonLaunch(site, k) {
  const salt = site.id ^ Math.imul(k, 0x27d4eb2d);
  const along = (mix(salt, 1) - .5) * REGIONAL.launchSpread, inland = 2 + 4 * mix(salt, 2);
  const x = site.x - site.sz * along - site.sx * inland, z = site.z + site.sx * along - site.sz * inland;
  const out = .55 + .5 * mix(salt, 5), cross = (mix(salt, 4) - .5) * .9;
  return {k, site, x, z, y: site.ground + 2.1, at: site.offset + k * REGIONAL.every,
    rise: .55 + .45 * mix(salt, 3),
    wx: site.sx * out - site.sz * cross, wz: site.sz * out + site.sx * cross,
    color: Math.floor(mix(salt, 6) * 4)};
}

/** Plaats van ballon k van een strandplek op tijd t, of null. */
export function siteBalloonAt(site, k, t) {
  const b = siteBalloonLaunch(site, k);
  const age = t - b.at;
  if (age < 0) return null;
  const y = b.y + b.rise * (age - .8 * (1 - Math.exp(-age / .8)));
  if (y > site.ground + BALLOON.pop) return null;
  const sway = Math.sin(.9 * age + k) * .35;
  return {k, site, x: b.x + b.wx * age + sway, y, z: b.z + b.wz * age + .5 * sway, color: b.color, age};
}

/** De meeuwenzwerm van een strandplek: een lus boven de branding. */
export function siteFlock(site) {
  return {cx: site.x + site.sx * 12, cz: site.z + site.sz * 12, rx: 18, rz: 7,
    y: site.ground + 8.5, period: 40 + 12 * mix(site.id, 61), phase: 6 * mix(site.id, 62)};
}

/** Ballonnen boven het startstrand én boven de procedurele stranden rond (x, z). */
export function balloonsNear(t, x, z, seed = currentWorldSeed(), out = []) {
  balloonsAt(t, out);
  if (t < 0) return out;
  for (const site of beachSitesNear(x, z, seed)) {
    const newest = Math.floor((t - site.offset) / REGIONAL.every);
    for (let k = newest; k >= 0; k--) {
      const b = siteBalloonAt(site, k, t);
      if (b) out.push(b);
      else if (t - site.offset - k * REGIONAL.every > 120) break;
    }
  }
  return out;
}

/** Meeuwen boven het startstrand én boven de procedurele stranden rond (x, z). */
export function birdsNear(t, x, z, seed = currentWorldSeed(), out = []) {
  birdsAt(t, out);
  for (const site of beachSitesNear(x, z, seed)) {
    const def = siteFlock(site), c = flockAt(-1, t, def);
    for (let j = 0; j < BIRD.perFlock; j++) out.push({...birdAt(-1, j, t, c), def, site});
  }
  return out;
}

/**
 * Uitwijkrichting voor een drone die naar een obstakel vliegt: vooral opzij, wat remmen.
 * Kop op kop wijkt hij naar rechts uit, zoals schepen en vliegtuigen dat ook doen.
 */
export function dodgeDirection(p, dx, dy, dz, distance) {
  const speed = Math.hypot(p.vx, p.vz);
  let nx, nz;
  if (speed > .3) {
    const ux = p.vx / speed, uz = p.vz / speed, along = dx * ux + dz * uz;
    let px = dx - along * ux, pz = dz - along * uz;
    const side = Math.hypot(px, pz);
    if (side < .35) { px = uz; pz = -ux; } else { px /= side; pz /= side; }
    nx = px + .35 * Math.sign(along) * ux;
    nz = pz + .35 * Math.sign(along) * uz;
  } else {
    const flat = Math.hypot(dx, dz);
    nx = flat > .05 ? dx / flat : 1; nz = flat > .05 ? dz / flat : 0;
  }
  const n = Math.hypot(nx, nz) || 1;
  return [nx / n, distance > .05 ? .5 * dy / distance : 0, nz / n];
}

/**
 * Stuurhulp: duw de snelheid van een drone weg van ballonnen en meeuwen die binnen 1,2 s
 * te dicht komen. Geeft de soort terug ('ballon' of 'meeuwen') of '' als de baan vrij is.
 * Verandert enkel vx, vy en vz: de hoogtebeveiliging en het plafond gelden daarna nog altijd.
 */
export function avoidHazards(p, t, weight, balloons = balloonsNear(t, p.x, p.z), birds = birdsNear(t, p.x, p.z)) {
  let kind = '', strongest = 0;
  const consider = (hx, hy, hz, radius, type, future) => {
    if (Math.abs(hx - p.x) > 14 || Math.abs(hz - p.z) > 14 || Math.abs(hy - p.y) > 8) return;
    const reach = radius + DRONE_RADIUS + HAZARD_MARGIN;
    for (const tau of [0, .3, .6, .9, 1.2]) {
      const h = tau === 0 ? {x: hx, y: hy, z: hz} : future(tau);
      if (!h) continue;
      const dx = p.x + p.vx * tau - h.x, dy = p.y + (p.vy || 0) * tau - h.y, dz = p.z + p.vz * tau - h.z;
      const distance = Math.hypot(dx, dy, dz);
      if (distance >= reach) continue;
      // Hoe dichter en hoe sneller het contact, hoe harder de duw.
      const urgency = (reach - distance) / reach / (tau + .35);
      const [nx, ny, nz] = dodgeDirection(p, dx, dy, dz, distance);
      // Liever opzij dan omhoog of omlaag: zo blijft de hoogte voorspelbaar boven de golven.
      p.vx += nx * 9 * urgency * weight;
      p.vz += nz * 9 * urgency * weight;
      p.vy = (p.vy || 0) + ny * 4 * urgency * weight;
      if (urgency > strongest) { strongest = urgency; kind = type; }
      return;
    }
  };
  for (const b of balloons) consider(b.x, b.y, b.z, BALLOON.radius, 'ballon', tau => b.site ? siteBalloonAt(b.site, b.k, t + tau) : balloonAt(b.k, t + tau));
  for (const b of birds) consider(b.x, b.y, b.z, BIRD.radius, 'meeuwen', tau => birdAt(b.f, b.j, t + tau, flockAt(b.f, t + tau, b.def)));
  return kind;
}

const round6 = n => Math.round(n * 1e6) / 1e6;
/** Proefwaarden voor de Go-test: posities op vaste tijden en een ontwijkmanoeuvre. */
export function hazardSamples() {
  const times = [0, 3.3, 17, 61.7, 240.5];
  const samples = times.map(t => ({
    t,
    balloons: balloonsAt(t).map(b => ({k: b.k, x: round6(b.x), y: round6(b.y), z: round6(b.z)})),
    birds: birdsAt(t).map(b => ({x: round6(b.x), y: round6(b.y), z: round6(b.z)})),
  }));
  // Een drone vliegt recht op ballon 2 af, 1,5 m ervoor.
  const t = 14, b = balloonAt(2, t);
  const pilot = {x: b.x, y: b.y, z: b.z + 1.5, vx: 0, vy: 0, vz: -4};
  const kind = avoidHazards(pilot, t, .2);
  const dodge = {t, start: {x: b.x, y: b.y, z: b.z + 1.5, vx: 0, vy: 0, vz: -4}, weight: .2, kind,
    after: {vx: round6(pilot.vx), vy: round6(pilot.vy), vz: round6(pilot.vz)}};
  // Procedurele stranden: welke plekken er zijn en waar hun ballonnen en meeuwen hangen.
  const seed = 0x6a09e667;
  const coast = [[-723, 528], [-406, -56], [-414, 67], [-150, 40]].map(([x, z]) => ({x, z,
    sites: beachSitesNear(x, z, seed).map(s => ({rx: s.rx, rz: s.rz, x: round6(s.x), z: round6(s.z), sx: round6(s.sx), sz: round6(s.sz)})),
    samples: [5, 47.3, 200].map(t => ({t,
      balloons: balloonsNear(t, x, z, seed).filter(b => b.site).map(b => ({k: b.k, x: round6(b.x), y: round6(b.y), z: round6(b.z)})),
      birds: birdsNear(t, x, z, seed).filter(b => b.site).map(b => ({x: round6(b.x), y: round6(b.y), z: round6(b.z)})),
    })),
  }));
  return {samples, dodge, coast};
}
