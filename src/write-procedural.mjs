// Schrijft proefwaarden voor procedural_world_test.go: zo tekent de browser
// exact het terrein, de naad en de bossen waar de server mee rekent.
import { writeFileSync } from 'node:fs';
import { coastHeight } from './coast.mjs';
import { DEFAULT_WORLD_SEED, proceduralFeature, proceduralTreesIn } from './procedural-world.mjs';

const seed = DEFAULT_WORLD_SEED;
const ground = [];
// Een ring rond het startgebied (de naad) en verder weg de biomeranden.
for (let x = -90; x <= 90; x += 3) for (let z = -88; z <= 128; z += 3) {
  if (x > -36 && x < 36 && z > -34 && z < 74) continue;
  const h = coastHeight(x, z);
  ground.push([x, z, Number.isFinite(h) ? h : null]);
}
for (let x = -600; x <= 600; x += 37) for (let z = -600; z <= 600; z += 41) {
  const h = coastHeight(x, z);
  ground.push([x, z, Number.isFinite(h) ? h : null]);
}
const trees = proceduralTreesIn(-120, 120, -260, -120, seed).map(t => [t.x, t.z, t.radius, t.height]);
const rocks = [];
for (let cx = -20; cx <= 20; cx++) for (let cz = -20; cz <= 20; cz++) {
  const f = proceduralFeature(cx, cz, seed);
  if (f) rocks.push([cx, cz, f.kind, f.x, f.z, f.radius, f.height]);
}
writeFileSync(new URL('./procedural-proef.json', import.meta.url),
  JSON.stringify({ seed, ground, trees, rocks }) + '\n');
