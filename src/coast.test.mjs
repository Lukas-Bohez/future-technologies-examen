import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { wave } from './sea-physics.mjs';
import {
  coastHeight, coastVoxels, landUnderDrone, LIGHTHOUSE, obstacleTop,
  CLEARING, PEOPLE, personFloor, personTop, SHORE_Z, TREES, coastLayout,
} from './coast.mjs';

test('De Go-server gebruikt hetzelfde kustprofiel als de browser', () => {
  const layout = readFileSync(new URL('./coast-layout.json', import.meta.url), 'utf8');
  assert.deepEqual(JSON.parse(layout), coastLayout());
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

test('Nooit laag boven iemand: de vloer stijgt vlak bij een persoon', () => {
  const p = PEOPLE[6];
  assert.ok(personFloor(p.x + 1, p.z, 0, wave) >= personTop(p, 0, wave) + 3);
  assert.equal(personFloor(p.x + 10, p.z, 0, wave), -Infinity);
});
