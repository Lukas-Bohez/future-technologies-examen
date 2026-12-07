// Schrijft proefwaarden voor sea_hazards_test.go: zo blijven browser en server gelijk.
import { writeFileSync } from 'node:fs';
import { hazardSamples } from './hazards.mjs';

writeFileSync(new URL('./hazards-proef.json', import.meta.url), JSON.stringify(hazardSamples(), null, 1) + '\n');
