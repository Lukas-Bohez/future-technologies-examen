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

test('de Museumpoort hangt vlak naast de Maanpoort zonder ze in de weg te zitten',()=>{
  const gap=Math.hypot(MUSEUM_GATE.x-EARTH_GATE.x,MUSEUM_GATE.z-EARTH_GATE.z)-8;
  assert.ok(gap>0&&gap<3,'de ringen raken elkaar niet maar staan naast elkaar: '+gap+' m');
  assert.equal(MUSEUM_GATE.y,EARTH_GATE.y);
  assert.equal(MUSEUM_GATE.z,EARTH_GATE.z);
  assert.ok(!nearMoonGate({...MUSEUM_GATE}),'bij de Museumpoort is de Maanpoort niet actief');
  assert.ok(!nearMuseumGate({...EARTH_GATE}),'bij de Maanpoort is de Museumpoort niet actief');
  assert.equal(coastHeight(MUSEUM_GATE.x,MUSEUM_GATE.z),-Infinity,'de poort hangt boven water');
  assert.ok(!flightBlocked(MUSEUM_GATE.x,MUSEUM_GATE.y,MUSEUM_GATE.z),'je kan erdoor vliegen');
});

test('de Museumpoort leidt naar de Plaza en de terugweg krijgt een welkom',()=>{
  const url=new URL(MUSEUM_URL);
  assert.equal(url.host,'quizthespire.com');
  assert.equal(url.pathname,'/plaza');
  assert.equal(url.searchParams.get('from'),'getij');
  assert.match(museumWelcome('?from=plaza'),/oranje poort/);
  assert.match(museumWelcome('?from=museum'),/oranje poort/);
  assert.match(museumWelcome('?from=museum76'),/oranje poort/);
  assert.equal(museumWelcome(''),'');
});
