import { writeFileSync } from 'node:fs';
import { coastLayout } from './coast.mjs';

writeFileSync(new URL('./coast-layout.json', import.meta.url), JSON.stringify(coastLayout()) + '\n');
