import test from 'node:test';
import assert from 'node:assert/strict';
import {MUSEUM_GATE,MUSEUM_URL,museumWelcome,nearMuseumGate} from './museum-gate.mjs';
import {EARTH_GATE,nearMoonGate} from './moon.mjs';
import {coastHeight,flightBlocked} from './coast.mjs';

test('de Museumpoort opent enkel dichtbij en op aarde',()=>{
  assert.ok(nearMuseumGate({...MUSEUM_GATE}));
  assert.ok(nearMuseumGate({x:MUSEUM_GATE.x+3,y:MUSEUM_GATE.y+1,z:MUSEUM_GATE.z}));
  assert.ok(!nearMuseumGate({x:MUSEUM_GATE.x+6,y:MUSEUM_GATE.y,z:MUSEUM_GATE.z}));
  assert.ok(!nearMuseumGate({x:MUSEUM_GATE.x,y:MUSEUM_GATE.y+3,z:MUSEUM_GATE.z}));
  assert.ok(!nearMuseumGate({...MUSEUM_GATE,realm:'maan'}));
});

test('de Museumpoort zit de Maanpoort niet in de weg',()=>{
  assert.ok(!nearMoonGate({...MUSEUM_GATE}),'bij de Museumpoort is de Maanpoort niet actief');
  assert.ok(!nearMuseumGate({...EARTH_GATE}),'bij de Maanpoort is de Museumpoort niet actief');
  assert.equal(coastHeight(MUSEUM_GATE.x,MUSEUM_GATE.z),-Infinity,'de poort hangt boven water');
  assert.ok(!flightBlocked(MUSEUM_GATE.x,MUSEUM_GATE.y,MUSEUM_GATE.z),'je kan erdoor vliegen');
});

test('de Museumpoort leidt naar het museumplein en de terugweg krijgt een welkom',()=>{
  const url=new URL(MUSEUM_URL);
  assert.equal(url.host,'quizthespire.com');
  assert.equal(url.searchParams.get('from'),'getij');
  assert.match(museumWelcome('?from=museum'),/Museumpoort/);
  assert.match(museumWelcome('?from=museum76'),/Museumpoort/);
  assert.equal(museumWelcome(''),'');
});
