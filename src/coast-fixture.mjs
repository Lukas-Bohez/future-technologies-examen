// Meetpunten van de kust, gedeeld door de JS- en Go-tests (testdata/coast-fixture.json).
// Opnieuw maken na een wijziging aan coast.mjs: node src/coast-fixture.mjs > testdata/coast-fixture.json
import { landUnderDrone, obstacleTop, personFloor, TREES } from './coast.mjs';
import { wave } from './sea-physics.mjs';

const num = (v) => (Number.isFinite(v) ? Math.round(v * 1e6) / 1e6 : null);
export function coastFixture() {
  const land = [];
  for (let x = -40; x <= 40; x += 1.7) {
    for (let z = -2; z <= 78; z += 1.3) {
      const [px, pz] = [Math.round(x * 100) / 100, Math.round(z * 100) / 100];
      land.push([px, pz, num(obstacleTop(px, pz)), num(landUnderDrone(px, pz))]);
    }
  }
  const people = [];
  for (const [x, z] of [[14, -12], [15.5, -11], [6, 42], [-14.8, 45], [-26, 40.5], [14, 64], [16.9, 64], [0, 0]]) {
    for (const t of [0, 3.3, 7.25]) people.push([x, z, t, num(personFloor(x, z, t, wave))]);
  }
  return { trees: TREES.map((t) => [t.x, t.z, t.trunk]), land, people };
}
if (import.meta.main) console.log(JSON.stringify(coastFixture()));
