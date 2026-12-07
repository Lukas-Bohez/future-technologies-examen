// Schrijft proefwaarden voor sea_moon_arena_test.go: zo blijven browser en server gelijk.
import {writeFileSync} from 'node:fs';
import {arenaSamples} from './moon-arena-proef.mjs';

writeFileSync(new URL('./moon-arena-proef.json',import.meta.url),JSON.stringify(arenaSamples())+'\n');
