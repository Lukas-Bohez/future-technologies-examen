import assert from 'node:assert/strict';
import test from 'node:test';
import {BEACH,INCIDENT_CLEAR,beachVisitors,stepBeachVisitor} from './civilians.mjs';
import {SHORE_Z} from './coast.mjs';

const DT=.05;
function run(seconds,{from=0,emergencies=[],rain=false,drones=[],people=beachVisitors(),each}={}){
  for(let t=from;t<from+seconds;t+=DT){
    for(const v of people)stepBeachVisitor(v,t,DT,people,emergencies,rain,drones);
    each?.(people,t);
  }
  return people;
}
const closest=people=>{
  let best=Infinity;
  for(const a of people)for(const b of people)if(a!==b)best=Math.min(best,Math.hypot(a.x-b.x,a.z-b.z));
  return best;
};

test('Strandgasten leven hun eigen dag: op het strand, zonder botsen, met afwisseling',()=>{
  const tasks=new Set(), moved=new Set();
  let nearest=Infinity;
  const start=beachVisitors().map(v=>({x:v.x,z:v.z}));
  run(300,{each(people){
    for(const v of people){
      tasks.add(v.task);
      if(Math.hypot(v.x-start[v.i].x,v.z-start[v.i].z)>3)moved.add(v.i);
      assert.ok(v.x>=BEACH.minX&&v.x<=BEACH.maxX&&v.z>=BEACH.minZ&&v.z<=BEACH.maxZ,'bezoeker '+v.i+' verlaat het strand');
    }
    nearest=Math.min(nearest,closest(people));
  }});
  assert.ok(nearest>=.5,'twee bezoekers kwamen tot '+nearest.toFixed(2)+' m');
  assert.ok(moved.size>=10,'slechts '+moved.size+' bezoekers kwamen van hun plek');
  for(const task of ['ligt op de handdoek','wandelt langs de waterlijn','kijkt naar de zee','speelt met een ballon'])
    assert.ok(tasks.has(task),'nooit gezien: '+task+' ('+[...tasks].join(', ')+')');
  assert.ok(tasks.has('wandelt mee met een vriend'),'niemand wandelde mee met een vriend');
});

test('Een strandgast stapt opzij voor een lage drone en kijkt op naar een hogere',()=>{
  const people=beachVisitors(), v=people[4];
  const drone={x:v.x+.5,y:v.y+2.5,z:v.z};
  run(3,{people,drones:[drone],each(){}});
  assert.ok(Math.hypot(v.x-drone.x,v.z-drone.z)>=3.2,'bleef onder de drone staan');
  const high={x:v.x+4,y:v.y+6,z:v.z};
  const watcher=beachVisitors().find(p=>p.curiosity>.5);
  const crowd=beachVisitors();
  crowd[watcher.i]=watcher;
  high.x=watcher.x+4;high.z=watcher.z;high.y=watcher.y+6;
  let looked=false;
  run(20,{people:crowd,drones:[high],each(){if(watcher.task==='kijkt naar een drone'||watcher.lookUp>.3)looked=true;}});
  assert.ok(looked,'een nieuwsgierige bezoeker keek niet naar de drone');
});

test('Bij een incident op het strand maakt iedereen ruimte en belt precies één bezoeker',()=>{
  const people=beachVisitors();
  const incident={x:people[5].x,z:people[5].z,kind:'strand'};
  run(12,{people,emergencies:[incident]});
  for(const v of people)assert.ok(Math.hypot(v.x-incident.x,v.z-incident.z)>=INCIDENT_CLEAR-.6,'bezoeker '+v.i+' staat te dicht');
  assert.equal(people.filter(v=>v.task==='belt de hulpdiensten').length,1);
});

test('Bij een zwemmer in nood wijzen nieuwsgierigen hem aan vanaf de waterlijn',()=>{
  const people=beachVisitors();
  const swimmer={x:8,z:SHORE_Z-14,kind:'zwemmer'};
  run(30,{people,emergencies:[swimmer]});
  assert.equal(people.filter(v=>v.task==='belt de hulpdiensten voor een zwemmer').length,1);
  const pointing=people.filter(v=>v.task==='wijst naar de zwemmer in nood');
  assert.ok(pointing.length>=1,'niemand wijst de zwemmer aan');
  for(const v of pointing)assert.ok(v.z<BEACH.waterZ+.8&&v.pose==='wijst');
});

test('Bij regen schuilt iedereen aan de rand van de duinen en is het ballonspel voorbij',()=>{
  const people=run(25,{rain:true});
  for(const v of people){
    assert.ok(v.z>BEACH.dunesZ-1,'bezoeker '+v.i+' staat nog op '+v.z.toFixed(1));
    assert.equal(v.balloon,false);
  }
  assert.ok(people.every(v=>v.task==='wacht aan de rand van de duinen'));
});

test('Twee wandelaars die recht op elkaar af lopen, wijken rechts uit',()=>{
  const [a,b]=beachVisitors(2);
  Object.assign(a,{x:0,z:SHORE_Z+3,activity:'wandel',leg:0,until:1e9,goal:{x:12,z:SHORE_Z+3},buddy:-1});
  Object.assign(b,{x:12,z:SHORE_Z+3,activity:'wandel',leg:0,until:1e9,goal:{x:0,z:SHORE_Z+3},buddy:-1});
  let nearest=Infinity,passed=false;
  run(16,{people:[a,b],each(people){
    nearest=Math.min(nearest,closest(people));
    if(a.x>b.x+2)passed=true;
  }});
  assert.ok(nearest>=.7,'ze kwamen tot '+nearest.toFixed(2)+' m');
  assert.ok(passed,'ze geraakten niet voorbij elkaar');
});
