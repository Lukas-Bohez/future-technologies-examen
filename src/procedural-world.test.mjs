import assert from 'node:assert/strict';
import test from 'node:test';
import {
  DEFAULT_WORLD_SEED,proceduralBiome,proceduralCellHeight,proceduralFeature,proceduralHeight,proceduralSolids,
} from './procedural-world.mjs';
import {coastHeight,flightBlocked,flightGround,landUnderDrone} from './coast.mjs';

test('Dezelfde wereldseed geeft identieke terreinhoogtes en biomen',()=>{
  assert.equal(proceduralBiome(-60,120,DEFAULT_WORLD_SEED),'woestijn');
  assert.equal(proceduralBiome(320,0,DEFAULT_WORLD_SEED),'gebergte');
  assert.equal(proceduralHeight(-60,120,DEFAULT_WORLD_SEED),6.5);
  assert.equal(proceduralHeight(180,120,DEFAULT_WORLD_SEED),5);
  assert.equal(proceduralHeight(0,-160,DEFAULT_WORLD_SEED),5.5);
  assert.notEqual(proceduralHeight(-60,120,1),proceduralHeight(-60,120,DEFAULT_WORLD_SEED));
});

test('Obstakels buiten de startkust zijn deterministisch uit de seed afgeleid',()=>{
  const first=proceduralFeature(-9,-10,DEFAULT_WORLD_SEED);
  const second=proceduralFeature(-9,-10,DEFAULT_WORLD_SEED);
  assert.deepEqual(first,second);
  assert.equal(first.kind,'boom');
  assert.equal(first.x,-270.8300320561975);
  assert.equal(first.z,-294.7694515734911);
});

test('De drone detecteert gegenereerde landtegels aan de zuidkant',()=>{
  const x=.2,z=-159.8,height=proceduralCellHeight(x,z);
  assert.equal(height,5.5);
  assert.equal(coastHeight(x,z),height);
  assert.ok(flightGround(x,z,height+3)>=height);
  assert.ok(landUnderDrone(x,z)>=height);
  assert.equal(flightBlocked(x,height-.1,z),true);
  assert.equal(flightBlocked(x,height+3,z),false);
});

test('De getekende boomkruin blokkeert de drone, met vrije doorgang onder de takken',()=>{
  const tree=proceduralFeature(-9,-10);
  const ground=proceduralCellHeight(tree.x,tree.z);
  const [trunk,crown]=proceduralSolids(tree,ground);
  const x=tree.x+1.6;
  assert.equal(flightBlocked(x,trunk.top-1,tree.z),false);
  assert.equal(flightBlocked(x,crown.top-.1,tree.z),true);
});
