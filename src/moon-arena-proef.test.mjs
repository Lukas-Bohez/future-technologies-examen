import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync} from 'node:fs';
import {MOON_ARENA,arenaCollision,dodgeArena} from './moon-arena.mjs';
import {arenaSamples} from './moon-arena-proef.mjs';

test('de proefwaarden voor de Go-server zijn actueel (node src/write-moon-arena.mjs)',()=>{
  const saved=JSON.parse(readFileSync(new URL('./moon-arena-proef.json',import.meta.url),'utf8'));
  assert.deepEqual(saved,JSON.parse(JSON.stringify(arenaSamples())));
});

test('een drone die dwars door de arena vliegt, wijkt uit voor robot, beest en slagen',()=>{
  let stopped=0,through=0,runs=0;
  for(let start=0;start<24;start+=.5)for(const z0 of [-4,0,4])for(const y0 of [2,4]){
    runs++;
    const p={x:MOON_ARENA.x-24,y:y0,z:z0,vx:6,vy:0,vz:0};
    let hit=false;
    for(let i=0;i<200;i++){
      const t=start+i*.05;
      p.vx+=(6-p.vx)*.2;p.vy+=-p.vy*.2;p.vz+=-p.vz*.2;
      dodgeArena(p,t);
      const x=p.x+p.vx*.05,y=Math.min(12,Math.max(1,p.y+p.vy*.05)),z=p.z+p.vz*.05;
      if(arenaCollision(x,y,z,t+.05)){hit=true;continue;}
      Object.assign(p,{x,y,z});
    }
    if(hit)stopped++;
    if(p.x>MOON_ARENA.x+17)through++;
  }
  assert.ok(stopped<=runs*.02,stopped+' van '+runs+' vluchten liepen toch tegen iets aan');
  assert.equal(through,runs,'niet elke drone geraakte voorbij de arena');
});
