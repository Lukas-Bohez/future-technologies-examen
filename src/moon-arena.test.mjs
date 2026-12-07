import assert from 'node:assert/strict';
import {test} from 'node:test';
import {advanceMoon} from './moon.mjs';
import {arenaAt,arenaCollision,arenaForecast,dodgeArena,MOON_ARENA} from './moon-arena.mjs';

test('De verdediger wijkt uit vóór de aanval en de drone kiest een vrije baan',()=>{
  assert.ok(arenaAt(1.48).dodge>0);
  assert.ok(!arenaAt(1.48).threat);
  assert.equal(arenaAt(1.8).kind,'zwaard');
  assert.equal(arenaAt(7.8).kind,'staart');
  assert.equal(arenaAt(13.8).kind,'trap');
  const p={x:MOON_ARENA.x,y:4,z:-7,vx:0,vy:0,vz:8};
  assert.equal(arenaCollision(p.x,p.y,p.z,1.8),false);
  assert.equal(dodgeArena(p,1.8),1);
  assert.ok(p.vy>0);
  assert.equal(arenaForecast(p.x,p.y,p.z,p.vx,p.vy,p.vz,1.8),0);
});

test('Stuur door de arena op verschillende momenten zonder de aanval te raken',()=>{
  let warnings=0;
  for(let run=0;run<24;run++){
    const p={x:MOON_ARENA.x,y:4,z:-14,yaw:0,vx:0,vy:0,vz:0,pitch:0,roll:0};
    for(let i=0;i<150;i++){
      const time=run*.65+i*.05;
      advanceMoon(p,{x:0,y:0,z:1,yaw:0},.05,false,time);
      if(p.alertIn)warnings++;
      assert.equal(arenaCollision(p.x,p.y,p.z,time+.05),false);
    }
  }
  assert.ok(warnings>0);
});
