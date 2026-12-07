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
test('De drone vliegt in neusrichting, kantelt en remt geleidelijk af',()=>{
  const p={x:0,z:0,y:8};
  const dt=1/60;
  for(let n=0;n<60;n++) advancePilot(p,{x:0,z:0,y:0,yaw:1},dt,n*dt);
  assert.ok(p.yaw>1.5);
  advancePilot(p,{x:0,z:.5,y:0,yaw:0},dt,1);
  assert.ok(p.pitch>0&&p.pitch<.175);
  assert.ok(p.x>0&&Math.abs(p.z)<p.x);
  const {vx,pitch}=p;
  advancePilot(p,{x:0,z:0,y:0,yaw:0},dt,1+dt);
  assert.ok(p.vx>0&&p.vx<vx&&p.pitch>0&&p.pitch<pitch);
});
test('Boven land houdt de drone afstand van bomen, vuurtoren en mensen',async()=>{
  const {LIGHTHOUSE,obstacleTop,PEOPLE,personTop}=await import('./coast.mjs');
  const p={x:0,z:20,y:4};
  // Recht naar de vuurtoren vliegen en de hele tijd dalen vragen.
  for(let n=0;n<1800;n++){
    const t=n/60, dx=LIGHTHOUSE.x-p.x, dz=LIGHTHOUSE.z-p.z, d=Math.hypot(dx,dz)||1;
    p.yaw=0;advancePilot(p,{x:dx/d,z:dz/d,y:-1},1/60,t);
    assert.ok(p.y-.24-obstacleTop(p.x,p.z)>=clearance-1e-8,`botsing op ${p.x.toFixed(1)},${p.z.toFixed(1)}`);
  }
  assert.ok(Math.hypot(p.x-LIGHTHOUSE.x,p.z-LIGHTHOUSE.z)<2,'boven de toren geraakt');
  assert.equal(p.near,'land');
  const hiker=PEOPLE.find(q=>q.kind==='bos'), q={x:hiker.x,z:hiker.z,y:30};
  for(let n=0;n<600;n++)advancePilot(q,{x:0,z:0,y:-1},1/60,n/60);
  assert.ok(q.y-personTop(hiker,0,wave)>=3,'nooit laag boven een hoofd');
  assert.equal(q.near,'persoon');
});
test('Je kunt van de zee tot in het bos vliegen',()=>{
  const p={x:0,z:0,y:6};
  for(let n=0;n<900;n++)advancePilot(p,{x:0,z:1,y:0},1/60,n/60);
  assert.ok(p.z>60,`bleef steken op z=${p.z.toFixed(1)}`);
});
