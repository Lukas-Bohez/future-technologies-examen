import {test} from 'node:test';
import assert from 'node:assert/strict';
import {advancePilot,canPhotograph,returnToDeck,wave,landHeight,clearance} from './sea-physics.mjs';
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

test('De hoogtebeveiliging volgt de vaste kust en de bewegende zee',()=>{
  const p={x:2,z:23,y:7};
  for(let n=0;n<200;n++)advancePilot(p,{x:0,z:0,y:-1},1/60,n/60);
  assert.ok(p.warning);
  assert.ok(p.y>=landHeight(p.x,p.z)+.24+clearance);
});

test('Een reddingsfoto telt binnen bereik en voor de drone',()=>{
  const target={x:3,z:8};
  assert.equal(canPhotograph({x:0,z:0,yaw:0},target),true);
  assert.equal(canPhotograph({x:0,z:0,yaw:Math.PI},target),false);
  assert.equal(canPhotograph({x:0,z:-20,yaw:0},target),false);
});

test('De voorspelling waarschuwt vóór de huidige hoogtebeveiliging ingrijpt',()=>{
  const p={x:2,z:23,y:8.5,vy:-2};
  advancePilot(p,{x:0,z:0,y:-1},0,0);
  assert.ok(p.alertIn>0&&p.alertIn<=1.5);
  assert.equal(p.warning,false);
  assert.equal(p.intervening,false);
  assert.equal(p.y,8.5);

  for(let n=0;n<100;n++)advancePilot(p,{x:0,z:0,y:-1},1/60,n/60);
  assert.equal(p.intervening,true);
});
