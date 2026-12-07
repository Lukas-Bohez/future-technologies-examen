import assert from 'node:assert/strict';
import test from 'node:test';
import {autonomousDrones,beachVisitors,civilianFlight,civilianRoutes,stepAutonomousDrone,stepBeachVisitor} from './civilians.mjs';
import {coastHeight,needsHelp,peopleForRound} from './coast.mjs';

test('Duizend civiele drones blijven buiten de zone rond de dekken',()=>{
  const routes=civilianRoutes(1000), pose={};
  assert.equal(routes.length,1000);
  for(const route of routes){
    civilianFlight(route,8,[],()=>2,pose);
    assert.ok(Math.hypot(pose.x,pose.z)>=12-1e-8);
    assert.ok(pose.y>coastHeight(pose.x,pose.z));
  }
});

test('Een civiele drone klimt als een piloot te dicht bij zijn route komt',()=>{
  const [route]=civilianRoutes(20), pose={};
  civilianFlight(route,3,[],()=>0,pose);
  const pilot={...pose};
  civilianFlight(route,3,[pilot],()=>0,pose);
  assert.ok(pose.y>=pilot.y+3);
});

test('Nieuwe rondes verplaatsen mensen en spreiden de meldingen in de tijd',()=>{
  const first=peopleForRound(1), next=peopleForRound(2);
  assert.equal(first.length,next.length);
  assert.notDeepEqual(first,next);
  assert.equal(needsHelp(next[0],10,10),true);
  assert.equal(needsHelp(next[1],11,10),false);
  assert.equal(needsHelp(next[1],13,10),true);
  for(let round=1;round<=40;round++){
    for(const person of peopleForRound(round)){
      assert.equal(Number.isFinite(coastHeight(person.x,person.z)),person.kind!=='zwemmer');
    }
  }
});

test('De kustverkenner volgt een noodsignaal en wijkt uit voor een naderende drone',()=>{
  const [pilot]=autonomousDrones(6), floor=()=>0;
  const emergency={x:pilot.x+8,z:pilot.z+5};
  stepAutonomousDrone(pilot,0,.1,[],[emergency],floor,floor);
  assert.equal(pilot.task,'houdt een noodsignaal in beeld');
  const other={x:pilot.x+2,y:pilot.y,z:pilot.z+.3};
  stepAutonomousDrone(pilot,0,.1,[other],[emergency],floor,floor);
  assert.equal(pilot.task,'wijkt uit voor verkeer');
  assert.ok(pilot.x<other.x-2);
});

test('Een civiele drone keert terug en landt met zijn batterijreserve',()=>{
  const [drone]=autonomousDrones(6), ground=()=>.6;
  for(let n=0;n<200;n++)stepAutonomousDrone(drone,79+n*.12,.12,[],[],ground,ground);
  assert.equal(drone.task,'laadt op aan de kust');
  assert.ok(Math.abs(drone.y-1.1)<.01);
});

test('Een strandbezoeker maakt ruimte voor een incident',()=>{
  const [visitor]=beachVisitors();
  const emergency={x:visitor.x+1,z:visitor.z};
  const before=visitor.x;
  stepBeachVisitor(visitor,0,.1,[visitor],[emergency]);
  assert.equal(visitor.task,'maakt ruimte rond het incident');
  assert.ok(visitor.x<before);
});
