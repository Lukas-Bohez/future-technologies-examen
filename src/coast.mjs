// De kust van Getij: strand, duinen, bos, een vuurtoren op de rotsen en mensen die
// gered moeten worden door ze te fotograferen. Spelmeters, net als sea-physics.mjs.
//
// Eén wereld: de zee ligt rond (0, 0) en loopt tot |x|, |z| ≈ 37. Aan de noordkant (z ≥ 38)
// liggen strand, duinen, het bos en de vuurtoren op de rotsen.
// Alles hier is deterministisch, zodat elk scherm in een gedeelde vlucht dezelfde wereld ziet.
//
// sea.mjs tekent de kust. sea-camera.mjs controleert wat de cockpit ziet.
// sea-physics.mjs bewaakt de ruimte rond het toestel.
import {DEFAULT_WORLD_SEED,TREE_REACH,isStarterFeature,proceduralCellHeight,proceduralFeature,proceduralSolids,proceduralTreesIn} from './procedural-world.mjs';
import {PERSON_HEIGHT,SWIMMER_HEIGHT,voxelPerson} from './people-mesh.mjs';

export const SHORE_Z = 38;
const LAND_TILE = 2;
const LAND = { minX: -38, maxX: 38, minZ: SHORE_Z, maxZ: 76 };
export const COAST_BOUNDS = { minX: LAND.minX, maxX: LAND.maxX, minZ: -36, maxZ: LAND.maxZ };
export const COAST_CEILING = 26;
export const RADIO = Object.freeze({x:0,z:20,range:320});
let worldSeed=DEFAULT_WORLD_SEED;
const generatedSolids=new Map();

export function setWorldSeed(seed){
  worldSeed=seed>>>0;
  generatedSolids.clear();
}

export function currentWorldSeed(){
  return worldSeed;
}

export function defaultRadios(){
  return {water:{x:RADIO.x,z:RADIO.z},land:{x:RADIO.x,z:SHORE_Z+4}};
}

export function limitFlight(x,z,radios){
  let radio=radios?.water??RADIO;
  let distance=Math.hypot(x-radio.x,z-radio.z);
  if(radios){
    const landDistance=Math.hypot(x-radios.land.x,z-radios.land.z);
    if(landDistance<distance){radio=radios.land;distance=landDistance;}
  }
  const scale=Math.min(1,RADIO.range/Math.max(distance,.001));
  return {x:radio.x+(x-radio.x)*scale,z:radio.z+(z-radio.z)*scale,limited:scale<1};
}
export const LIGHTHOUSE = { x: -30, z: 42, height: 15 };
/** Open plek in het bos waar een wandelaar verdwaald is. */
export const CLEARING = { x: 14, z: 64, radius: 5 };
export const FOREST_RINGS = Object.freeze([
  {x:0,y:6.7,z:50,radius:2.1}, {x:1,y:6.8,z:57,radius:2.1},
  {x:0,y:6.7,z:63,radius:1.75}, {x:0,y:6.8,z:68,radius:1.75},
  {x:-1,y:7.3,z:74,radius:2.1},
]);

export function forestCourse(round=1){
  if(round===1)return FOREST_RINGS;
  return FOREST_RINGS.map((gate,i)=>({ ...gate,
    x:gate.x+(((round+2*i)%5)-2)*(i===2||i===3?.26:.75),
    z:gate.z+(((Math.floor(round/5)+2*i)%3)-1)*.65,
  }));
}
export const SEARCH_SITES = Object.freeze([
  {x:-19,z:43,sector:'Weststrand'}, {x:-12,z:47,sector:'Westelijke duinen'},
  {x:-5,z:41,sector:'Strandpad'}, {x:4,z:46,sector:'Middenduin'},
  {x:12,z:43,sector:'Ooststrand'}, {x:22,z:47,sector:'Oostelijke duinen'},
]);

/** Nooit lager dan dit boven een hoofd, binnen deze horizontale straal (niemand raken). */
export const PERSON_SAFETY = { radius: 3, margin: 3 };

// Een vaste "ruis" zonder RNG-toestand: dezelfde (x, z) geeft overal hetzelfde getal in [0, 1).
function hash(x, z) {
  const s = Math.sin(x * 127.1 + z * 311.7) * 43758.5453;
  return s - Math.floor(s);
}

const ROCKS = { minX: -38, maxX: -22, minZ: SHORE_Z, maxZ: 48 };
const inBox = (b, x, z) => x >= b.minX && x <= b.maxX && z >= b.minZ && z <= b.maxZ;

/** Bovenkant van de grond (zand, gras, rots) op (x, z), of -Infinity boven zee. */
export function isStarterTile(x,z){
  return x>=COAST_BOUNDS.minX-1&&x<COAST_BOUNDS.maxX+1&&z>=COAST_BOUNDS.minZ-1&&z<COAST_BOUNDS.maxZ+1;
}

// De naad rond het startgebied: over SEAM meter vloeit het handgemaakte land
// over in de procedurele wereld. Zee telt daarbij als SEAM_SEA, zodat land dat
// uit de startzee oprijst een glooiende oever krijgt. Zelfde rekenwerk als
// seaCoastLayout.ground in sea_coast.go.
const SEAM = 16, SEAM_SEA = -1.5;

/** Hoe ver (0..1) cel (x, z) al in de procedurele wereld ligt, en wat er op de rand van het startgebied ligt. */
export function starterSeam(x, z) {
  const u = Math.round(x / LAND_TILE) * LAND_TILE, v = Math.round(z / LAND_TILE) * LAND_TILE;
  const ex = Math.max(COAST_BOUNDS.minX, Math.min(COAST_BOUNDS.maxX, u));
  const ez = Math.max(COAST_BOUNDS.minZ, Math.min(COAST_BOUNDS.maxZ, v));
  const d = Math.sqrt((u - ex) * (u - ex) + (v - ez) * (v - ez));
  const t = Math.max(0, Math.min(1, (d - LAND_TILE) / SEAM));
  return {u, v, ex, ez, weight: t * t * (3 - 2 * t)};
}

export function coastHeight(x, z) {
  if(!isStarterTile(x,z)){
    const {u, v, ex, ez, weight} = starterSeam(x, z);
    const far = proceduralCellHeight(u, v, worldSeed);
    if (weight >= 1) return far;
    const near = starterEdge(u, v, ex, ez);
    if (!Number.isFinite(far) && !Number.isFinite(near)) return -Infinity;
    const a = Number.isFinite(near) ? near : SEAM_SEA, b = Number.isFinite(far) ? far : SEAM_SEA;
    const h = a + (b - a) * weight;
    return h < .35 ? -Infinity : Math.round(h * 10) / 10;
  }
  return starterHeight(x, z);
}

// Gemiddelde rand over 6 m, zodat een rotswand of de vloedlijn op de rand niet
// als trede de procedurele wereld in loopt. Alles zee: -Infinity.
function starterEdge(u, v, ex, ez) {
  const alongZ = u !== ex && v === ez, alongX = v !== ez && u === ex;
  let sum = 0, land = 0;
  for (let i = -1; i <= 1; i++) {
    const x = alongX ? Math.max(COAST_BOUNDS.minX, Math.min(COAST_BOUNDS.maxX, ex + i * LAND_TILE)) : ex;
    const z = alongZ ? Math.max(COAST_BOUNDS.minZ, Math.min(COAST_BOUNDS.maxZ, ez + i * LAND_TILE)) : ez;
    const h = starterHeight(x, z);
    if (Number.isFinite(h)) { sum += h; land++; } else sum += SEAM_SEA;
  }
  return land ? sum / 3 : -Infinity;
}

function starterHeight(x, z) {
  if(z<SHORE_Z-LAND_TILE/2)return -Infinity;
  const u = Math.round(x / LAND_TILE) * LAND_TILE, v = Math.round(z / LAND_TILE) * LAND_TILE;
  const d = v - SHORE_Z;
  let h;
  if (d < 10) h = 0.6 + d * 0.12; // strand
  else if (d < 16) h = 1.8 + (d - 10) * 0.25; // duinen
  else h = 3.3 + Math.round(hash(u, v) * 2) * 0.25; // grasland en bos
  if (inBox(ROCKS, u, v)) h = Math.max(h, 2.6 + Math.round(hash(v, u) * 3) * 0.4);
  return Math.round(h * 10) / 10;
}

/** Soort ondergrond op de rand van het startgebied, of 'zee'. */
export function starterSurface(x, z) {
  return Number.isFinite(starterHeight(x, z)) ? surfaceKind(x, z) : 'zee';
}

function surfaceKind(x, z) {
  const d = Math.round(z / LAND_TILE) * LAND_TILE - SHORE_Z;
  if (inBox(ROCKS, x, z)) return 'rots';
  if (d < 10) return 'zand';
  if (d < 16) return 'duin';
  return 'gras';
}

// Alles wat in vak (x, z) van 32 m een drone kan raken: de cactussen en rotsen
// uit de 3x3 vakken eromheen en de bomen tot TREE_REACH buiten het vak.
function generatedFeaturesNear(x,z){
  const kx=Math.floor(x/32),kz=Math.floor(z/32),key=kx+','+kz;
  let solids=generatedSolids.get(key);
  if(!solids){
    const features=[];
    for(let dx=-1;dx<=1;dx++)for(let dz=-1;dz<=1;dz++){
      const feature=proceduralFeature(kx+dx,kz+dz,worldSeed);
      if(feature)features.push(feature);
    }
    features.push(...proceduralTreesIn(kx*32-TREE_REACH,kx*32+32+TREE_REACH,kz*32-TREE_REACH,kz*32+32+TREE_REACH,worldSeed));
    solids=features.flatMap(feature=>{
      if(isStarterFeature(feature))return [];
      const ground=coastHeight(feature.x,feature.z);
      return Number.isFinite(ground)?proceduralSolids(feature,ground):[];
    });
    if(generatedSolids.size>=512)generatedSolids.clear();
    generatedSolids.set(key,solids);
  }
  return solids;
}

// Bomen op een vast raster met wat verschuiving, niet bij de vuurtoren of het pad naar het strand.
const TREES = [];
for (let z = SHORE_Z + 18; z <= LAND.maxZ - 2; z += 6) {
  for (let x = LAND.minX + 2; x <= LAND.maxX - 2; x += 6) {
    const jx = (hash(x, z) - 0.5) * 3, jz = (hash(z, x) - 0.5) * 3;
    const tx = Math.round(x + jx), tz = Math.round(z + jz);
    if (Math.abs(tx) < 4) continue; // pad
    if (Math.hypot(tx - LIGHTHOUSE.x, tz - LIGHTHOUSE.z) < 9) continue;
    if (Math.hypot(tx - CLEARING.x, tz - CLEARING.z) < CLEARING.radius) continue;
    if (hash(tx, tz) < 0.18) continue; // open plekken
    TREES.push({ x: tx, z: tz, trunk: 4.5 + Math.round(hash(tz, tx) * 3), crown: 3.4 });
  }
}
export { TREES };

const caveSolids=[
  {x:-4.65,z:66,bottom:2.3,top:11.2,hx:1.65,hz:5.1},
  {x:4.65,z:66,bottom:2.3,top:11.2,hx:1.65,hz:5.1},
  {x:0,z:66,bottom:9.55,top:11.8,hx:4.85,hz:5.1},
  {x:0,z:66,bottom:11.8,top:13.05,hx:3.35,hz:3.5},
];

export const FLIGHT_SOLIDS=[...caveSolids,...TREES.flatMap(tree=>{
  const ground=coastHeight(tree.x,tree.z), crown=ground+tree.trunk;
  return [
    {x:tree.x,z:tree.z,bottom:ground,top:crown,hx:.46,hz:.46},
    {x:tree.x,z:tree.z,bottom:crown,top:crown+2.35,hx:2.1,hz:2.1},
    {x:tree.x,z:tree.z,bottom:crown+2.35,top:crown+tree.crown,hx:1.3,hz:1.3},
  ];
}),{x:LIGHTHOUSE.x,z:LIGHTHOUSE.z,bottom:coastHeight(LIGHTHOUSE.x,LIGHTHOUSE.z),
  top:coastHeight(LIGHTHOUSE.x,LIGHTHOUSE.z)+LIGHTHOUSE.height+2.6,hx:2.2,hz:2.2}];

export function flightBlocked(x,y,z){
  if(terrainGround(x,z,.85)>y-.48)return true;
  if(z>=SHORE_Z-3&&FLIGHT_SOLIDS.some(s=>Math.abs(x-s.x)<s.hx+.85&&Math.abs(z-s.z)<s.hz+.85&&y>s.bottom-.48&&y<s.top+.55))return true;
  return generatedFeaturesNear(x,z).some(s=>Math.abs(x-s.x)<s.hx+.85&&Math.abs(z-s.z)<s.hz+.85&&y>s.bottom-.48&&y<s.top+.55);
}

function terrainGround(x,z,radius){
  let height=-Infinity;
  const offsets=[-radius,0,radius];
  for(const dx of offsets)for(const dz of offsets)height=Math.max(height,coastHeight(x+dx,z+dz));
  return height;
}

export function flightGround(x,z,y,radius=1.24){
  let height=terrainGround(x,z,radius);
  for(const s of FLIGHT_SOLIDS){
    if(s.top<=y+.15&&Math.abs(x-s.x)<=s.hx+radius&&Math.abs(z-s.z)<=s.hz+radius)height=Math.max(height,s.top);
  }
  for(const s of generatedFeaturesNear(x,z)){
    if(s.top<=y+.15&&Math.abs(x-s.x)<=s.hx+radius&&Math.abs(z-s.z)<=s.hz+radius)height=Math.max(height,s.top);
  }
  return height;
}

/** Hoogste vast obstakel (grond, boom, vuurtoren) op (x, z). -Infinity boven open zee. */
export function obstacleTop(x, z) {
  let top = coastHeight(x, z);
  for (const t of TREES) {
    if (Math.abs(x - t.x) <= 2.1 && Math.abs(z - t.z) <= 2.1) top = Math.max(top, coastHeight(t.x, t.z) + t.trunk + t.crown);
  }
  for(const solid of caveSolids)if(Math.abs(x-solid.x)<=solid.hx&&Math.abs(z-solid.z)<=solid.hz)top=Math.max(top,solid.top);
  for(const s of generatedFeaturesNear(x,z)){
    if(Math.abs(x-s.x)<=s.hx&&Math.abs(z-s.z)<=s.hz)top=Math.max(top,s.top);
  }
  if (Math.abs(x - LIGHTHOUSE.x) <= 2.6 && Math.abs(z - LIGHTHOUSE.z) <= 2.6) {
    top = Math.max(top, coastHeight(LIGHTHOUSE.x, LIGHTHOUSE.z) + LIGHTHOUSE.height + 2);
  }
  return top;
}

/** Hoogste obstakel onder de hele quad (zelfde straal als waterUnderDrone in sea-physics). */
export function landUnderDrone(x, z, radius = 1.24) {
  return flightGround(x,z,Infinity,radius);
}

/**
 * Wie moet er gered worden? Vaste plekken: zwemmers in nood op zee, iemand op het strand
 * en iemand die vastzit op de rotsen bij de vuurtoren.
 */
export const PEOPLE = Object.freeze([
  { id: 1, kind: 'zwemmer', x: 3, z: 8 },
  { id: 2, kind: 'zwemmer', x: -18, z: 8 },
  { id: 3, kind: 'zwemmer', x: 22, z: 18 },
  { id: 4, kind: 'zwemmer', x: -8, z: -24 },
  { id: 5, kind: 'zwemmer', x: 28, z: -26 },
  { id: 6, kind: 'strand', x: 6, z: 42 },
  { id: 7, kind: 'zand', x: -14, z: 44 },
  { id: 8, kind: 'rots', x: -26, z: 40 },
  { id: 9, kind: 'bos', x: CLEARING.x, z: CLEARING.z },
].map((p) => Object.freeze(p)));

export const LABEL = { zwemmer: 'zwemmer in nood', strand: 'gewonde op het strand', zand: 'bezoeker onder het zand', rots: 'vastgelopen op de rotsen', bos: 'verdwaalde wandelaar in het bos' };

export function peopleForRound(round) {
  if (round === 1) return PEOPLE;
  return PEOPLE.map(p => ({ ...p, x: p.x + (round + 3*p.id)%5 - 2,
    z: p.z + ((Math.floor(round/5) + 2*p.id)%7 - 3)*.65 }));
}

/** Bovenkant van het hoofd. Een zwemmer deint mee met de golf. */
export function personTop(p, t, wave) {
  if(p.kind==='zwemmer')return wave(p.x,p.z,t)+.5;
  return coastHeight(p.x,p.z)+(p.kind==='zand'?.4:1.8);
}

export function needsHelp(p, t, roundAt) {
  if(Number.isFinite(p.availableAt))return t>=p.availableAt;
  return t-roundAt >= (p.id-1)*3;
}

/** Hetzelfde kustprofiel en dezelfde obstakels voor de Go-simulatie. */
export function coastLayout() {
  const heights = [];
  for (let z = LAND.minZ; z <= LAND.maxZ; z += LAND_TILE) {
    for (let x = LAND.minX; x <= LAND.maxX; x += LAND_TILE) heights.push(coastHeight(x, z));
  }
  const people = PEOPLE.map(p => ({ ...p, swimmer: p.kind === 'zwemmer', top: personTop(p, 0, () => 0) }));
  return { bounds: COAST_BOUNDS, ceiling: COAST_CEILING, shore: SHORE_Z, tile: LAND_TILE,
    heights, solids: FLIGHT_SOLIDS, people, rings: FOREST_RINGS, searchSites: SEARCH_SITES, radio:RADIO, safety: PERSON_SAFETY };
}

/**
 * Laagst toegelaten hoogte voor een drone op (x, z) vanwege mensen: nooit binnen
 * PERSON_SAFETY.radius horizontaal én minder dan PERSON_SAFETY.margin boven een hoofd.
 * Ook al geredde mensen tellen: die zijn er nog.
 */
export function personFloor(x, z, t, wave, people = PEOPLE) {
  let floor = -Infinity;
  for (const p of people) {
    if (Math.hypot(x - p.x, z - p.z) < PERSON_SAFETY.radius) floor = Math.max(floor, personTop(p, t, wave) + PERSON_SAFETY.margin);
  }
  return floor;
}

/** Alle vaste voxels van de kust als {x, y, z, sx, sy, sz, color}. Eén thin-instance-mesh. */
export function coastVoxels() {
  const out = [];
  const colors = { zand: [0.93, 0.84, 0.6], duin: [0.83, 0.8, 0.52], gras: [0.42, 0.66, 0.33], rots: [0.52, 0.55, 0.58] };
  for (let z = LAND.minZ; z <= LAND.maxZ; z += LAND_TILE) {
    for (let x = LAND.minX; x <= LAND.maxX; x += LAND_TILE) {
      const top = coastHeight(x, z);
      const base = -3; // tot onder de laagste golf, zodat er geen gat is aan de waterlijn
      const c = colors[surfaceKind(x, z)];
      const shade = 0.94 + hash(x + 1, z) * 0.1;
      out.push({ x, y: (top + base) / 2, z, sx: LAND_TILE, sy: top - base, sz: LAND_TILE, color: c.map((v) => Math.min(1, v * shade)) });
    }
  }
  for (const t of TREES) {
    const g = coastHeight(t.x, t.z);
    out.push({ x: t.x, y: g + t.trunk / 2, z: t.z, sx: .92, sy: t.trunk, sz: .92, color: [0.45, 0.3, 0.17] });
    const leaf = [0.16 + hash(t.x, 1) * 0.08, 0.45 + hash(1, t.z) * 0.12, 0.2];
    out.push({ x: t.x, y: g + t.trunk + 1.175, z: t.z, sx: 4.2, sy: 2.35, sz: 4.2, color: leaf });
    out.push({ x: t.x, y: g + t.trunk + 2.875, z: t.z, sx: 2.6, sy: 1.05, sz: 2.6, color: leaf.map((v) => v * 1.1) });
  }
  for(const [i,s] of caveSolids.entries())out.push({x:s.x,y:(s.top+s.bottom)/2,z:s.z,sx:2*s.hx,sy:s.top-s.bottom,sz:2*s.hz,
    color:i===3?[.33,.46,.34]:[.42,.45,.43]});
  // Vuurtoren: rood-witte ringen op de rotsen, met een omloop bovenaan.
  const g = coastHeight(LIGHTHOUSE.x, LIGHTHOUSE.z);
  for (let k = 0; k < LIGHTHOUSE.height; k += 2) {
    const w = 3.2 - k * 0.06;
    out.push({ x: LIGHTHOUSE.x, y: g + k + 1, z: LIGHTHOUSE.z, sx: w, sy: 2, sz: w, color: (k / 2) % 2 ? [0.95, 0.95, 0.93] : [0.82, 0.18, 0.16] });
  }
  out.push({ x: LIGHTHOUSE.x, y: g + LIGHTHOUSE.height + 0.25, z: LIGHTHOUSE.z, sx: 4.4, sy: 0.5, sz: 4.4, color: [0.15, 0.2, 0.22] });
  out.push({ x: LIGHTHOUSE.x, y: g + LIGHTHOUSE.height + 2.3, z: LIGHTHOUSE.z, sx: 2.6, sy: 0.6, sz: 2.6, color: [0.82, 0.18, 0.16] });
  return out;
}

function setMatrix(buf, i, x, y, z, sx, sy, sz) {
  const n = i * 16;
  buf.fill(0, n, n + 16);
  buf[n] = sx; buf[n + 5] = sy; buf[n + 10] = sz; buf[n + 15] = 1;
  buf[n + 12] = x; buf[n + 13] = y; buf[n + 14] = z;
}

/**
 * Bouwt de kust in Babylon. De personen delen per houding één mesh.
 */
export function buildCoast(B, scene, { wave, people = PEOPLE }) {
  const mat = (name, hex, emissive) => {
    const m = new B.StandardMaterial(name, scene);
    m.diffuseColor = B.Color3.FromHexString(hex);
    m.specularColor = B.Color3.Black();
    if (emissive) m.emissiveColor = B.Color3.FromHexString(emissive);
    return m;
  };
  const voxels = coastVoxels();
  const land = B.MeshBuilder.CreateBox('Kust', { size: 1 }, scene);
  land.material = mat('Kustkleur', '#ffffff');
  const lm = new Float32Array(voxels.length * 16), lc = new Float32Array(voxels.length * 4);
  voxels.forEach((v, i) => {
    setMatrix(lm, i, v.x, v.y, v.z, v.sx, v.sy, v.sz);
    lc.set([...v.color, 1], i * 4);
  });
  land.thinInstanceSetBuffer('matrix', lm, 16, true);
  land.thinInstanceSetBuffer('color', lc, 4, true);
  land.freezeWorldMatrix();
  land.isPickable = false;

  // Het licht van de vuurtoren: een eigen materiaal dat zelf licht geeft.
  const lamp = B.MeshBuilder.CreateBox('Vuurtorenlicht', { size: 1.6 }, scene);
  lamp.material = mat('Lamp', '#fff1a8', '#ffd84a');
  lamp.position.set(LIGHTHOUSE.x, coastHeight(LIGHTHOUSE.x, LIGHTHOUSE.z) + LIGHTHOUSE.height + 1.3, LIGHTHOUSE.z);

  const figures=['signal','swim','buried'].map((pose,index)=>{
    const names=['Gestrande wandelaar','Zwemmer in nood','Benen boven het zand'];
    const mesh=voxelPerson(B,scene,names[index],pose);
    const matrices=new Float32Array(people.length*16);
    mesh.alwaysSelectAsActiveMesh=true;
    mesh.thinInstanceSetBuffer('matrix',matrices,16,false);
    return {mesh,matrices};
  });
  const one=new B.Vector3(1,1,1),orientation=new B.Quaternion(),position=new B.Vector3(),matrix=new B.Matrix();

  // Bakens: een dunne rode zuil boven wie nog wacht, zodat je ze van ver ziet.
  const beacon = B.MeshBuilder.CreateBox('Baken', { width: 0.25, height: 6, depth: 0.25 }, scene);
  beacon.material = mat('Bakenkleur', '#ff4a2a', '#c8331c');
  beacon.material.alpha = 0.55;
  beacon.isPickable = false;
  beacon.alwaysSelectAsActiveMesh = true;
  const bm = new Float32Array(people.length * 16);
  beacon.thinInstanceSetBuffer('matrix', bm, 16, false);

  function update(t, rescued = new Set(), activePeople = people, roundAt = 0) {
    for(const figure of figures)figure.matrices.fill(0);
    activePeople.forEach((p, i) => {
      const top = personTop(p, t, wave);
      const ok = rescued.has(p.id);
      const active=needsHelp(p,t,roundAt);
      const underSand=active&&!ok&&p.kind==='zand';
      const swimmer=p.kind==='zwemmer';
      const figure=figures[underSand?2:swimmer?1:0];
      const base=underSand?coastHeight(p.x,p.z)+.035:top-(swimmer?SWIMMER_HEIGHT:p.kind==='zand'?.4:PERSON_HEIGHT);
      const sway=swimmer?Math.sin(t*3+i)*.16:underSand?Math.sin(t*4+i)*.08:0;
      B.Quaternion.FromEulerAnglesToRef(0,(i%3-1)*.65+Math.PI,sway,orientation);
      B.Matrix.ComposeToRef(one,orientation,position.set(p.x,base,p.z),matrix);
      matrix.copyToArray(figure.matrices,i*16);
      const s = active&&!ok?1:0;
      setMatrix(bm, i, p.x, top + 3.6 + 0.3 * Math.sin(t * 3 + i), p.z, s, s, s);
    });
    for(const figure of figures)figure.mesh.thinInstanceBufferUpdated('matrix');
    beacon.thinInstanceBufferUpdated('matrix');
    lamp.rotation.y = t * 1.5;
  }
  update(0);
  return {update,people};
}
