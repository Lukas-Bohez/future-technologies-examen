import {test} from 'node:test';
import assert from 'node:assert/strict';
import {advancePilot,returnToDeck,wave,clearance} from './sea-physics.mjs';
test('Aanhoudend dalen bij bewegende golven en tegelovergangen houdt vrije hoogte',()=>{
  const p={x:-20,z:0,y:5};let warnings=0;
  for(let n=0;n<2400;n++){
    const t=n/60;advancePilot(p,{x:Math.cos(t),z:Math.sin(t),y:-1},1/60,t);
    assert.ok(p.y-wave(p.x,p.z,t)>=clearance-1e-8);
    if(p.warning)warnings++;
  }
  assert.ok(warnings>1000);
});
test('De hoge tegel onder een rotor begrenst de romp al voor het midden oversteekt',()=>{
  const p={x:.8,z:.8,y:0};
  advancePilot(p,{x:0,z:0,y:-1},1/60,0);
  const crest=wave(1.5,1.5,0);
  assert.ok(crest>wave(p.x,p.z,0));
  assert.ok(p.y-.24-crest>=clearance-1e-8);
  assert.ok(Math.abs(p.gap-clearance)<1e-8);
});
test('De automatische terugkeer eindigt op het drijvende dek',()=>{
  const p={x:16,z:-12,y:4};
  for(let n=0;n<1500;n++){
    const time=n/60;
    if(returnToDeck(p,1/60,time)){
      assert.equal(p.x,0);assert.equal(p.z,0);
      assert.equal(p.y,wave(0,0,time)+.8);
      return;
    }
  }
  assert.fail('Terugkeer niet afgerond');
});
