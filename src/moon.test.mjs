import assert from 'node:assert/strict';
import {test} from 'node:test';
import {advanceMoon,crossMoonGate,EARTH_GATE,moonBlocked,nearMoonGate} from './moon.mjs';
import {cockpitScore} from './sea-camera.mjs';
import {advanceTraining,TRAINING_ROUTES} from './sea-training.mjs';

test('De poort laat dezelfde drone naar de maan en terug vliegen',()=>{
  const p={...EARTH_GATE,training:{Kind:'bos',Passed:2}};
  assert.ok(nearMoonGate(p));
  crossMoonGate(p);
  assert.equal(p.realm,'maan');
  assert.equal(p.training.Kind,'grot');
  assert.ok(nearMoonGate(p));
  p.training.Passed=1;
  crossMoonGate(p);
  assert.equal(p.realm,'');
  assert.equal(p.z,EARTH_GATE.z);
  assert.deepEqual(p.training,{Kind:'bos',Passed:2});
  crossMoonGate(p);
  assert.deepEqual(p.training,{Kind:'grot',Passed:1,Complete:false});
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

test('De maanredding telt geordende doorgangen en de cockpit ziet de astronaut ondergronds',()=>{
  const route=TRAINING_ROUTES.grot;
  const training={Kind:'grot',Passed:0,Complete:false};
  advanceTraining(training,{x:9,y:-3,z:30},{x:11,y:-3,z:30,realm:'maan'});
  assert.equal(training.Passed,0);
  advanceTraining(training,{x:0,y:-3,z:21},{x:0,y:-3,z:23,realm:'maan'});
  advanceTraining(training,{x:9,y:-3,z:30},{x:11,y:-3,z:30,realm:'maan'});
  assert.equal(training.Passed,2);
  assert.ok(Number.isFinite(cockpitScore({x:11,y:-3,z:30,realm:'maan',yaw:Math.PI/2},route.rescue,1.77,0)));
  assert.equal(cockpitScore({x:11,y:3,z:30,realm:'maan',yaw:Math.PI/2},route.rescue,1.77,0),Infinity);
});
