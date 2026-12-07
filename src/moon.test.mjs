import assert from 'node:assert/strict';
import {test} from 'node:test';
import {advanceMoon,crossMoonGate,EARTH_GATE,moonBlocked,nearMoonGate} from './moon.mjs';

test('De poort laat dezelfde drone naar de maan en terug vliegen',()=>{
  const p={...EARTH_GATE};
  assert.ok(nearMoonGate(p));
  crossMoonGate(p);
  assert.equal(p.realm,'maan');
  assert.ok(nearMoonGate(p));
  crossMoonGate(p);
  assert.equal(p.realm,'');
  assert.equal(p.z,EARTH_GATE.z);
});

test('De piloot kan onder het dak door de lavatunnel en de zijgrot vliegen',()=>{
  const p={...EARTH_GATE};
  crossMoonGate(p);
  Object.assign(p,{y:-2.5,z:18});
  for(let i=0;i<45;i++)advanceMoon(p,{x:0,y:0,z:1,yaw:0},.05);
  assert.ok(p.y<0&&p.z>=26);
  assert.ok(moonBlocked(2,-.9,29));
  assert.ok(moonBlocked(-9,-3,29));
  assert.ok(!moonBlocked(12,-3,29));
  assert.ok(!moonBlocked(21,-.9,29));
  let landed=false;
  for(let i=0;i<120&&!landed;i++)landed=advanceMoon(p,{x:0,y:0,z:0,yaw:0},.05,true);
  assert.ok(landed&&p.y<0);
});
