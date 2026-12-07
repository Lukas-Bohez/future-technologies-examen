import assert from 'node:assert/strict';
import {test} from 'node:test';
import {legPose} from './moon-leg.mjs';

test('De heup en knie plaatsen de voet op het doel en de enkel houdt de zool vlak',()=>{
  const thigh=1.06,shin=1.05;
  for(const [forward,down] of [[0,2.01],[-.42,1.98],[.46,1.56],[1.35,.95]]){
    const {hip,knee,ankle}=legPose(thigh,shin,forward,down);
    assert.ok(Math.abs(-thigh*Math.sin(hip)-shin*Math.sin(hip+knee)-forward)<1e-8);
    assert.ok(Math.abs(thigh*Math.cos(hip)+shin*Math.cos(hip+knee)-down)<1e-8);
    assert.ok(Math.abs(hip+knee+ankle)<1e-8);
  }
});
