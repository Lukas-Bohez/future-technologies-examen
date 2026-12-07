import assert from 'node:assert/strict';
import test from 'node:test';
import {civilianFlight,civilianRoutes} from './civilians.mjs';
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
