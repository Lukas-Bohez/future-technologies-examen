import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {clearance,warningClearance} from './sea-physics.mjs';

// De browser, de server en de golfwacht moeten dezelfde grenzen gebruiken.
// src/zee-grenzen.json is de bron; deze test bewaakt de browser.
test('De browser gebruikt de grenzen uit zee-grenzen.json',()=>{
  const g=JSON.parse(readFileSync(new URL('./zee-grenzen.json',import.meta.url),'utf8'));
  assert.equal(clearance,g.begrenzer);
  assert.equal(warningClearance,g.waarschuwing);
});
