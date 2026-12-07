// Tekent de ballonnen, de kinderen die ze loslaten en de meeuwen (rekenregels: hazards.mjs).
// De kinderen en de vrije ballonnen volgen enkel uit de klok, dus elk scherm ziet hetzelfde.
// Meeuwen schrikken van drones die dichtbij komen: die uitwijking is enkel beeld, de zwerm
// zelf (en dus wat de server ontwijkt) blijft op zijn vaste baan.
import {BALLOON,BIRD,FLOCKS,REGIONAL,balloonLaunch,balloonsAt,balloonsNear,beachSitesNear,birdAt,flockAt,siteBalloonLaunch,siteFlock} from './hazards.mjs';
import {SHORE_Z,coastHeight} from './coast.mjs';

const PALETTE = [[.95,.3,.26,1],[.98,.78,.25,1],[.33,.62,.97,1],[.74,.42,.92,1]];
const KID_COLORS = [[.95,.55,.3,1],[.3,.7,.6,1],[.85,.75,.35,1],[.5,.55,.9,1]];
const WALK = 8, HOLD = 2, WATCH = 4;

/** Waar het kind van ballon k staat op tijd t, of null als het niet op het strand is. */
export function balloonKid(k, t, site = null) {
  const b = site ? siteBalloonLaunch(site, k) : balloonLaunch(k), age = t - b.at;
  if (age < -(WALK + HOLD) || age > WATCH + WALK) return null;
  // Op een procedureel strand komt het kind van landinwaarts, weg van de zee.
  const spot = {x: b.x + .45, z: b.z + .3};
  const home = site ? {x: b.x - site.sx * REGIONAL.home, z: b.z - site.sz * REGIONAL.home} : {x: b.x + 1.5, z: SHORE_Z + 13};
  let f, task;
  if (age < -HOLD) { f = 1 - (-HOLD - age) / WALK; task = 'brengt een ballon naar het strand'; }
  else if (age < 0) { f = 1; task = 'laat zo een ballon los'; }
  else if (age < WATCH) { f = 1; task = 'kijkt de ballon na'; }
  else { f = 1 - (age - WATCH) / WALK; task = 'loopt terug naar de duinen'; }
  const e = f * f * (3 - 2 * f);
  const x = home.x + (spot.x - home.x) * e, z = home.z + (spot.z - home.z) * e;
  const toward = age < WATCH ? 1 : -1;
  const ground = coastHeight(x, z);
  return {k, site, x, z, y: Number.isFinite(ground) ? ground : 0, task, yaw: Math.atan2((spot.x - home.x) * toward, (spot.z - home.z) * toward),
    holding: age < 0, looking: age >= 0 && age < WATCH, walking: age < -HOLD || age >= WATCH, color: b.color};
}

/** Alle kinderen met een ballon rond tijd t, ook op de procedurele stranden in sites. */
export function balloonKids(t, out = [], sites = []) {
  out.length = 0;
  for (const site of [null, ...sites]) {
    const every = site ? REGIONAL.every : BALLOON.every, offset = site ? site.offset : 0;
    const first = Math.max(0, Math.floor((t - offset - WATCH - WALK) / every));
    const last = Math.floor((t - offset + WALK + HOLD) / every);
    for (let k = first; k <= last; k++) {
      const kid = balloonKid(k, t, site);
      if (kid) out.push(kid);
    }
  }
  return out;
}

export function buildHazards(B, scene) {
  const mat = (name, specular = .05) => {
    const m = new B.StandardMaterial(name, scene);
    m.diffuseColor = B.Color3.White();
    m.specularColor = new B.Color3(specular, specular, specular);
    return m;
  };
  const instanced = (mesh, count, colors) => {
    mesh.alwaysSelectAsActiveMesh = true;
    mesh.isPickable = false;
    const matrix = new Float32Array(count * 16);
    mesh.thinInstanceSetBuffer('matrix', matrix, 16, false);
    if (colors) mesh.thinInstanceSetBuffer('color', colors, 4, false);
    return matrix;
  };

  // Ballon: lage-poly bol met knoopje en touwtje, het anker (0,0,0) is het midden van de bol.
  const ball = B.MeshBuilder.CreateSphere('Ballon', {segments: 5, diameterX: .84, diameterY: .98, diameterZ: .84}, scene);
  const knot = B.MeshBuilder.CreateBox('Ballonknoop', {width: .12, height: .12, depth: .12}, scene);
  knot.position.y = -.52;
  const string = B.MeshBuilder.CreateBox('Ballontouw', {width: .025, height: BALLOON.string, depth: .025}, scene);
  string.position.y = -.58 - BALLOON.string / 2;
  const balloon = B.Mesh.MergeMeshes([ball, knot, string], true);
  balloon.material = mat('Ballonnen', .35);
  const MAX_BALLOONS = 64;
  const balloonColors = new Float32Array(MAX_BALLOONS * 4);
  const balloonMatrix = instanced(balloon, MAX_BALLOONS, balloonColors);

  // Kinderen: een kleinere versie van de strandgasten.
  const body = B.MeshBuilder.CreateBox('Kind', {width: .32, height: .72, depth: .26}, scene);
  body.position.y = .4;
  const head = B.MeshBuilder.CreateBox('Hoofd kind', {size: .26}, scene);
  head.position.y = .9;
  const arm = B.MeshBuilder.CreateBox('Arm kind', {width: .08, height: .42, depth: .08}, scene);
  arm.position.set(-.2, .92, 0);
  const kid = B.Mesh.MergeMeshes([body, head, arm], true);
  kid.material = mat('Kinderen');
  const MAX_KIDS = 24;
  const kidColors = new Float32Array(MAX_KIDS * 4);
  const kidMatrix = instanced(kid, MAX_KIDS, kidColors);

  // Meeuwen: romp met kop en twee vleugels die apart scharnieren.
  const gullBody = B.Mesh.MergeMeshes([
    B.MeshBuilder.CreateBox('Meeuw', {width: .2, height: .17, depth: .62}, scene),
    Object.assign(B.MeshBuilder.CreateBox('Meeuwenkop', {size: .16}, scene), {position: new B.Vector3(0, .07, .33)}),
    Object.assign(B.MeshBuilder.CreateBox('Meeuwensnavel', {width: .05, height: .05, depth: .12}, scene), {position: new B.Vector3(0, .05, .46)}),
    Object.assign(B.MeshBuilder.CreateBox('Meeuwenstaart', {width: .18, height: .04, depth: .2}, scene), {position: new B.Vector3(0, .03, -.38)}),
  ], true);
  gullBody.material = mat('Meeuwen');
  const wing = side => {
    const w = B.MeshBuilder.CreateBox('Vleugel', {width: .72, height: .035, depth: .26}, scene);
    w.position.x = side * .45;
    w.bakeCurrentTransformIntoVertices();
    w.material = mat('Vleugels');
    return w;
  };
  const wings = [wing(-1), wing(1)];
  // De vaste zwermen van het startstrand plus één per procedureel strand in de 3×3 vakken.
  const MAX_FLOCKS = FLOCKS.length + 9, BIRDS = MAX_FLOCKS * BIRD.perFlock;
  const birdColors = new Float32Array(BIRDS * 4);
  for (let i = 0; i < BIRDS; i++) birdColors.set(i % 5 === 0 ? [.62, .66, .7, 1] : [.96, .97, .98, 1], i * 4);
  const bodyMatrix = instanced(gullBody, BIRDS, birdColors);
  const wingMatrix = wings.map(w => instanced(w, BIRDS, birdColors.slice()));
  // Schrikstand per meeuw, bewaard per zwerm zodat hij meegaat als er zwermen bijkomen.
  const scatterOf = new Map();
  const scatter = (key) => {
    let s = scatterOf.get(key);
    if (!s) { s = {x: 0, y: 0, z: 0, vx: 0, vy: 0, vz: 0, fright: 0}; scatterOf.set(key, s); }
    return s;
  };

  const scale = new B.Vector3(1, 1, 1), rot = new B.Quaternion(), pos = new B.Vector3(), m = new B.Matrix();
  const local = new B.Matrix(), world = new B.Matrix();
  const put = (array, i, x, y, z, yaw, pitch = 0, roll = 0, s = 1) => {
    scale.set(s, s, s);
    B.Quaternion.FromEulerAnglesToRef(pitch, yaw, roll, rot);
    pos.set(x, y, z);
    B.Matrix.ComposeToRef(scale, rot, pos, m);
    m.copyToArray(array, i * 16);
  };
  const hide = (array, from, to) => { for (let i = from; i < to; i++) array.fill(0, i * 16, i * 16 + 16); };
  const free = [], kids = [], sites = [], flocks = [];

  /**
   * t: spelklok. drones: posities {x,y,z} van alle drones waar meeuwen van schrikken.
   * dt: seconden sinds het vorige beeld. focus: waar de speler is ({x,z}); rond die plek
   * worden ook de procedurele stranden met hun kinderen, ballonnen en meeuwen getekend.
   */
  function update(t, drones, dt, focus = null) {
    if (focus && Number.isFinite(focus.x) && Number.isFinite(focus.z)) {
      beachSitesNear(focus.x, focus.z, undefined, sites);
      balloonsNear(t, focus.x, focus.z, undefined, free);
    } else {
      sites.length = 0;
      balloonsAt(t, free);
    }
    let n = 0;
    for (const b of free) {
      if (n === MAX_BALLOONS) break;
      put(balloonMatrix, n, b.x, b.y, b.z, 0, .08 * Math.sin(t + b.k), .08 * Math.cos(.7 * t + b.k));
      balloonColors.set(PALETTE[b.color], n * 4);
      n++;
    }
    let c = 0;
    for (const k of balloonKids(t, kids, sites)) {
      if (c === MAX_KIDS) break;
      const bob = k.walking ? Math.abs(Math.sin(t * 7 + k.k)) * .05 : 0;
      put(kidMatrix, c, k.x, k.y + bob, k.z, k.yaw, k.looking ? -.35 : 0, 0, 1);
      kidColors.set(KID_COLORS[k.k % KID_COLORS.length], c * 4);
      c++;
      if (k.holding && n < MAX_BALLOONS) {
        // De ballon hangt aan de hand van het kind tot het hem loslaat.
        const sway = Math.sin(t * 2.3 + k.k) * .08;
        put(balloonMatrix, n, k.x - .45 + sway, k.y + 2.1, k.z - .3, 0, sway, 0);
        balloonColors.set(PALETTE[k.color], n * 4);
        n++;
      }
    }
    hide(balloonMatrix, n, MAX_BALLOONS);
    hide(kidMatrix, c, MAX_KIDS);
    balloon.thinInstanceCount = n;
    kid.thinInstanceCount = c;

    const step = Math.min(.1, Math.max(0, dt));
    flocks.length = 0;
    for (let f = 0; f < FLOCKS.length; f++) flocks.push({key: 'f' + f, f, def: FLOCKS[f]});
    for (const site of sites) if (flocks.length < MAX_FLOCKS) flocks.push({key: 's' + site.id, f: -1, def: siteFlock(site)});
    let i = 0;
    for (const flock of flocks) {
      const center = flockAt(flock.f, t, flock.def);
      for (let j = 0; j < BIRD.perFlock; j++, i++) {
        const bird = birdAt(flock.f, j, t, center), s = scatter(flock.key + ':' + j);
        // Schrikreactie: weg van elke drone binnen 5 m, daarna terug naar de formatie.
        let ax = -s.x * 2.4, ay = -s.y * 2.4, az = -s.z * 2.4;
        for (const d of drones) {
          const dx = bird.x + s.x - d.x, dy = bird.y + s.y - d.y, dz = bird.z + s.z - d.z;
          if (Math.abs(dx) > 5 || Math.abs(dz) > 5 || Math.abs(dy) > 5) continue;
          const dist = Math.hypot(dx, dy, dz);
          if (dist >= 5 || dist < 1e-3) continue;
          const push = 26 * (5 - dist) / 5 / dist;
          ax += dx * push; ay += Math.abs(dy) * push * .6 + 3; az += dz * push;
          s.fright = 1;
        }
        const damp = Math.exp(-2.4 * step);
        s.vx = (s.vx + ax * step) * damp; s.vy = (s.vy + ay * step) * damp; s.vz = (s.vz + az * step) * damp;
        s.x += s.vx * step; s.y += s.vy * step; s.z += s.vz * step;
        s.fright = Math.max(0, s.fright - step * .6);
        const x = bird.x + s.x, y = bird.y + s.y, z = bird.z + s.z;
        const yaw = Math.atan2(Math.sin(bird.heading) * 2 + s.vx * .3, Math.cos(bird.heading) * 2 + s.vz * .3);
        const bank = -Math.max(-.5, Math.min(.5, (s.vx * Math.cos(yaw) - s.vz * Math.sin(yaw)) * .08));
        put(bodyMatrix, i, x, y, z, yaw, -.08 - s.vy * .04, bank);
        // Vleugelslag: rustig zweven, sneller klapperen als de meeuw schrikt.
        const flap = (.22 + .55 * s.fright) * Math.sin(t * (6 + 9 * s.fright) + i * 1.3) + .12;
        for (const [w, side] of [[0, -1], [1, 1]]) {
          B.Quaternion.FromEulerAnglesToRef(0, 0, -side * flap, rot);
          B.Matrix.ComposeToRef(scale.set(1, 1, 1), rot, pos.set(0, .05, -.02), local);
          B.Quaternion.FromEulerAnglesToRef(-.08 - s.vy * .04, yaw, bank, rot);
          B.Matrix.ComposeToRef(scale, rot, pos.set(x, y, z), world);
          local.multiplyToRef(world, m);
          m.copyToArray(wingMatrix[w], i * 16);
        }
      }
    }
    gullBody.thinInstanceCount = i;
    for (const w of wings) w.thinInstanceCount = i;
    for (const mesh of [balloon, kid, gullBody, ...wings]) {
      mesh.thinInstanceBufferUpdated('matrix');
    }
    balloon.thinInstanceBufferUpdated('color');
    kid.thinInstanceBufferUpdated('color');
    return {balloons: free.length, kids: kids.map(k => k.task)};
  }
  return {update};
}
