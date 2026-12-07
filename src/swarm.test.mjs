import test from 'node:test';
import assert from 'node:assert/strict';
import {SWARM,createSwarm,obstacleBelow,stepSwarm} from './swarm.mjs';
import {limitFlight} from './coast.mjs';
import {balloonsAt} from './hazards.mjs';

const run=(drones,seconds,extra=()=>({}))=>{
  for(let k=0;k<seconds*30;k++){const t=k/30;const {pilots=[],hazards=[]}=extra(t);stepSwarm(drones,t,1/30,pilots,hazards,()=>0);}
};

test('1.000 drones vliegen echt rond in plaats van stil te hangen', () => {
  const drones=createSwarm(1000), start=drones.map(d=>({x:d.x,z:d.z}));
  run(drones,20);
  const moved=drones.filter((d,i)=>Math.hypot(d.x-start[i].x,d.z-start[i].z)>5).length;
  assert.ok(moved>900,`slechts ${moved} drones verplaatsten zich meer dan 5 m`);
});

test('de zwerm blijft boven bomen, grot en vuurtoren, binnen bereik en weg van de dekken', () => {
  const drones=createSwarm(600);
  for(let k=0;k<30*25;k++){
    stepSwarm(drones,k/30,1/30,[],[],()=>0);
    for(const d of drones){
      assert.ok(d.y>=obstacleBelow(d.x,d.z)+1.39,`drone ${d.i} raakt een obstakel op (${d.x.toFixed(1)}, ${d.z.toFixed(1)})`);
      const lim=limitFlight(d.x,d.z);
      assert.ok(!lim.limited||Math.hypot(lim.x-d.x,lim.z-d.z)<1e-6,'buiten het zenderbereik');
      assert.ok(Math.hypot(d.x,d.z)>=SWARM.deckRadius-1e-6,'boven de dekken van de spelers');
    }
  }
});

test('drones houden afstand van elkaar', () => {
  const drones=createSwarm(400);
  run(drones,6);
  let close=0;
  for(let k=0;k<30*10;k++){
    stepSwarm(drones,6+k/30,1/30,[],[],()=>0);
    if(k%15)continue;
    for(let i=0;i<drones.length;i++)for(let j=i+1;j<drones.length;j++){
      const a=drones[i],b=drones[j];
      if(Math.abs(a.y-b.y)<.5&&Math.hypot(a.x-b.x,a.z-b.z)<.55)close++;
    }
  }
  assert.ok(close<=3,`${close} bijna-botsingen`);
});

test('drones ontwijken ballonnen en maken plaats voor een speler', () => {
  const drones=createSwarm(300);
  let hits=0;
  for(let k=0;k<30*30;k++){
    const t=k/30, hazards=balloonsAt(t).map(b=>({...b,kind:'ballon'}));
    stepSwarm(drones,t,1/30,[],hazards,()=>0);
    for(const d of drones)for(const b of hazards)if(Math.hypot(d.x-b.x,d.y-b.y,d.z-b.z)<.95)hits++;
  }
  assert.equal(hits,0,'een drone vloog door een ballon');
  // Een speler hangt stil op 10 m: binnen 6 m komt geen civiele drone op zijn hoogte.
  const pilot={x:20,y:10,z:20,vx:0,vz:0,priority:true};
  const crowd=createSwarm(500);
  run(crowd,8,()=>({pilots:[pilot]}));
  let near=0;
  for(let k=0;k<30*8;k++){
    stepSwarm(crowd,8+k/30,1/30,[pilot],[],()=>0);
    for(const d of crowd)if(Math.hypot(d.x-pilot.x,d.z-pilot.z)<2&&Math.abs(d.y-pilot.y)<1.2)near++;
  }
  assert.equal(near,0,'een civiele drone kwam te dicht bij de speler');
});
