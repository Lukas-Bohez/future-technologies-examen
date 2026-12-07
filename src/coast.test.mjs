import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { wave } from './sea-physics.mjs';
import { coastFixture } from './coast-fixture.mjs';
import {
  CAMERA, coastHeight, coastVoxels, footprint, landUnderDrone, LIGHTHOUSE, obstacleTop,
  CLEARING, PEOPLE, personFloor, personTop, SHORE_Z, snapPhoto, TREES,
} from './coast.mjs';

test('De gedeelde meetpunten voor Go kloppen nog (anders: node src/coast-fixture.mjs > testdata/coast-fixture.json)', () => {
  const saved = JSON.parse(readFileSync(new URL('../testdata/coast-fixture.json', import.meta.url), 'utf8'));
  assert.deepEqual(coastFixture(), saved);
});

test('De kust ligt naast de zee, niet erin', () => {
  assert.equal(coastHeight(0, 0), -Infinity);
  assert.equal(coastHeight(20, 30), -Infinity);
  assert.ok(coastHeight(0, SHORE_Z) > 0, 'strand begint boven de waterlijn');
  for (const v of coastVoxels()) assert.ok(v.z >= SHORE_Z - 1, `voxel in zee op z=${v.z}`);
});

test('Het strand loopt op naar duinen en bos', () => {
  assert.ok(coastHeight(10, SHORE_Z) < coastHeight(10, SHORE_Z + 12));
  assert.ok(coastHeight(10, SHORE_Z + 12) < coastHeight(10, SHORE_Z + 24));
});

test('Zwemmers liggen in zee, de anderen op het land', () => {
  for (const p of PEOPLE) {
    if (p.kind === 'zwemmer') assert.equal(coastHeight(p.x, p.z), -Infinity, `zwemmer ${p.id}`);
    else assert.ok(coastHeight(p.x, p.z) > 0, `persoon ${p.id} op land`);
    assert.ok(Math.hypot(p.x, p.z) > 8, `persoon ${p.id} niet op het dek`);
  }
  // Een zwemmer deint mee met de golf.
  const s = PEOPLE[0];
  const tops = new Set([0, 1, 2, 3, 4, 5, 6].map((t) => personTop(s, t, wave)));
  assert.ok(tops.size > 2, 'zwemmer beweegt mee met de golven');
});

test('De vuurtoren is het hoogste obstakel, en bomen staan er niet tegenaan', () => {
  const top = obstacleTop(LIGHTHOUSE.x, LIGHTHOUSE.z);
  assert.ok(top >= LIGHTHOUSE.height + 2);
  for (const t of TREES) assert.ok(obstacleTop(t.x, t.z) < top);
  assert.ok(landUnderDrone(LIGHTHOUSE.x + 1.5, LIGHTHOUSE.z) >= LIGHTHOUSE.height, 'de quad voelt de toren ook met de rand');
  assert.equal(landUnderDrone(0, 0), -Infinity);
});

test('De wandelaar staat in een open plek, niet onder een boom', () => {
  const hiker = PEOPLE.find((p) => p.kind === 'bos');
  assert.ok(hiker && hiker.z > SHORE_Z + 16, 'in het bos');
  for (const t of TREES) assert.ok(Math.hypot(t.x - hiker.x, t.z - hiker.z) >= CLEARING.radius - 1);
});

test('Genoeg voxels voor de sfeer, weinig genoeg om niet te haperen', () => {
  const n = coastVoxels().length;
  assert.ok(n > 500 && n < 2500, `${n} voxels`);
});

test('Foto redt iemand enkel op een veilige en herkenbare hoogte', () => {
  const p = PEOPLE[5]; // op het strand
  const top = personTop(p, 0, wave);
  const rescued = new Set();
  let r = snapPhoto({ x: p.x, y: top + 2, z: p.z }, PEOPLE, 0, wave, rescued);
  assert.deepEqual(r.saved, []);
  assert.deepEqual(r.tooLow, [p.id]);
  assert.match(r.message, /Te laag/);
  r = snapPhoto({ x: p.x, y: top + 25, z: p.z }, PEOPLE, 0, wave, rescued);
  assert.deepEqual(r.saved, []);
  assert.match(r.message, /Te hoog/);
  r = snapPhoto({ x: p.x + 1, y: top + 6, z: p.z }, PEOPLE, 0, wave, rescued);
  assert.deepEqual(r.saved, [p.id]);
  assert.match(r.message, /Gered: gewonde op het strand\. Nog 8 te gaan\./);
  // Twee keer dezelfde persoon telt niet.
  r = snapPhoto({ x: p.x, y: top + 6, z: p.z }, PEOPLE, 0, wave, rescued);
  assert.deepEqual(r.saved, []);
});

test('Buiten beeld is niemand gered', () => {
  const p = PEOPLE[0];
  const h = 6;
  const r = snapPhoto({ x: p.x + footprint(h) + 0.5, y: personTop(p, 0, wave) + h, z: p.z }, PEOPLE, 0, wave, new Set());
  assert.deepEqual(r.saved, []);
  assert.match(r.message, /Niemand in beeld/);
});

test('Iedereen gered geeft een eindmelding', () => {
  const rescued = new Set(PEOPLE.slice(1).map((p) => p.id));
  const p = PEOPLE[0];
  const r = snapPhoto({ x: p.x, y: personTop(p, 2, wave) + 5, z: p.z }, PEOPLE, 2, wave, rescued);
  assert.equal(r.left, 0);
  assert.match(r.message, /Iedereen is gered/);
});

test('Nooit laag boven iemand: de vloer stijgt vlak bij een persoon', () => {
  const p = PEOPLE[6];
  assert.ok(personFloor(p.x + 1, p.z, 0, wave) >= personTop(p, 0, wave) + 3);
  assert.equal(personFloor(p.x + 10, p.z, 0, wave), -Infinity);
  // De minimale fotohoogte valt binnen de veiligheidsmarge: een foto vraagt nooit om te laag te vliegen.
  assert.ok(CAMERA.minHeight >= 3);
});
