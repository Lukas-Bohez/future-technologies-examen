import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {BALLOON,DRONE_RADIUS,balloonAt,balloonsAt,birdsAt,hazardSamples} from './hazards.mjs';
import {advancePilot,clearance} from './sea-physics.mjs';

test('de proefwaarden voor de Go-server zijn actueel (npm run hazards:data)', () => {
  const saved=JSON.parse(readFileSync(new URL('./hazards-proef.json',import.meta.url),'utf8'));
  assert.deepEqual(saved,JSON.parse(JSON.stringify(hazardSamples())));
});

test('ballonnen stijgen, drijven naar zee en springen boven het plafond', () => {
  const start=balloonAt(4,4*BALLOON.every);
  const later=balloonAt(4,4*BALLOON.every+20);
  assert.ok(later.y>start.y+8,'stijgt');
  assert.ok(later.z<start.z-8,'drijft van het strand naar zee');
  assert.equal(balloonAt(4,4*BALLOON.every+400),null,'gesprongen');
  assert.equal(balloonAt(4,4*BALLOON.every-1),null,'nog niet losgelaten');
  for(const t of [0,30,300,3000])assert.ok(balloonsAt(t).length>=1&&balloonsAt(t).length<=12,'altijd enkele ballonnen in de lucht');
});

test('meeuwen vliegen in zwermen en blijven boven water of land', () => {
  const birds=birdsAt(25);
  assert.equal(birds.length,21);
  for(const b of birds)assert.ok(b.y>5&&b.y<22,'redelijke vlieghoogte');
  const a=birdsAt(25)[0],b=birdsAt(26)[0];
  assert.ok(Math.hypot(a.x-b.x,a.z-b.z)>1,'de zwerm beweegt');
});

test('de piloot wijkt zelf uit voor een ballon recht voor hem', () => {
  const k=3,start=k*BALLOON.every+2,b=balloonAt(k,start+1.5);
  const p={x:b.x,y:b.y,z:b.z-7,vx:0,vy:0,vz:7,yaw:0,pattern:1,ring:0};
  let closest=Infinity,dodged=false;
  for(let step=0;step<180;step++){
    const t=start+step/60;
    advancePilot(p,{x:0,y:0,z:1,yaw:0},1/60,t);
    const now=balloonAt(k,t);
    if(now)closest=Math.min(closest,Math.hypot(p.x-now.x,p.y-now.y,p.z-now.z));
    dodged||=p.dodging==='ballon';
    assert.ok(p.gap>=clearance-1e-9,'de hoogtebeveiliging blijft gelden');
  }
  assert.ok(dodged,'de stuurhulp meldt de uitwijkmanoeuvre');
  assert.ok(closest>BALLOON.radius+DRONE_RADIUS,`geraakt: ${closest.toFixed(2)} m`);
});
