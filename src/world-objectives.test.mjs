import assert from 'node:assert/strict';
import test from 'node:test';
import {proceduralHeight} from './procedural-world.mjs';
import {ACTIVE_OBJECTIVES,OBJECTIVE_CHUNK_LIMIT,spawnRescueObjective,spawnRingObjective} from './world-objectives.mjs';

test('Gegenereerde reddingsdoelen en hoepels zijn stabiel en verspreid',()=>{
  const seed=0x6a09e667,radio={x:0,z:20,range:320};
  const active=[];
  const args={seed,focusX:0,focusZ:20,radio,groundAt:(x,z)=>proceduralHeight(x,z,seed),blockedAt:()=>false};
  const targets=[],rings=[];
  for(let id=1;id<=ACTIVE_OBJECTIVES;id++){
    const target=spawnRescueObjective({...args,id,serial:id,active});
    targets.push(target);active.push(target);
  }
  for(let id=1;id<=ACTIVE_OBJECTIVES;id++){
    const ring=spawnRingObjective({...args,id,serial:id+ACTIVE_OBJECTIVES,active});
    rings.push(ring);active.push(ring);
  }
  assert.equal(targets.length,ACTIVE_OBJECTIVES);
  assert.equal(rings.length,ACTIVE_OBJECTIVES);
  assert.deepEqual(spawnRescueObjective({...args,id:1,serial:1,active:[]}),targets[0]);
  assert.ok(active.every(objective=>Math.hypot(objective.x-radio.x,objective.z-radio.z)<=radio.range-12));
  const counts=new Map();
  for(const objective of active){
    const key=`${Math.floor(objective.x/64)},${Math.floor(objective.z/64)}`;
    counts.set(key,(counts.get(key)||0)+1);
  }
  assert.ok([...counts.values()].every(count=>count<=OBJECTIVE_CHUNK_LIMIT));
});
