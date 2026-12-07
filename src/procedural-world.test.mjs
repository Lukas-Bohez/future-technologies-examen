import assert from 'node:assert/strict';
import test from 'node:test';
import {
  DEFAULT_WORLD_SEED,proceduralBiome,proceduralCellHeight,proceduralFeature,proceduralHeight,proceduralSolids,
  proceduralTree,proceduralTreesIn,proceduralWeights,
} from './procedural-world.mjs';
import {COAST_BOUNDS,coastHeight,flightBlocked,flightGround,isStarterTile,landUnderDrone} from './coast.mjs';

test('Dezelfde wereldseed geeft identieke terreinhoogtes en biomen',()=>{
  assert.equal(proceduralBiome(-60,120,DEFAULT_WORLD_SEED),'woestijn');
  assert.equal(proceduralBiome(320,0,DEFAULT_WORLD_SEED),'gebergte');
  assert.equal(proceduralHeight(-60,120,DEFAULT_WORLD_SEED),5.5);
  assert.equal(proceduralHeight(180,120,DEFAULT_WORLD_SEED),5);
  assert.equal(proceduralHeight(0,-160,DEFAULT_WORLD_SEED),5.5);
  assert.notEqual(proceduralHeight(-60,120,1),proceduralHeight(-60,120,DEFAULT_WORLD_SEED));
});

test('Obstakels buiten de startkust zijn deterministisch uit de seed afgeleid',()=>{
  const first=proceduralTree(-5,-32,DEFAULT_WORLD_SEED);
  assert.deepEqual(first,proceduralTree(-5,-32,DEFAULT_WORLD_SEED));
  assert.equal(first.kind,'boom');
  assert.equal(first.x,-27.53310541063547);
  assert.equal(first.z,-187.21914788614959);
  const rock=[];
  for(let x=-20;x<=20;x++)for(let z=-20;z<=20;z++){const f=proceduralFeature(x,z);if(f)rock.push(f.kind);}
  assert.ok(rock.includes('cactus')&&rock.includes('rots'));
  assert.ok(!rock.includes('boom'),'bomen komen enkel nog van het fijne raster');
});

test('De drone detecteert gegenereerde landtegels aan de zuidkant',()=>{
  const x=.2,z=-159.8,height=proceduralCellHeight(x,z);
  assert.equal(height,5.5);
  assert.equal(coastHeight(x,z),height);
  assert.ok(flightGround(x,z,height+3)>=height);
  assert.ok(landUnderDrone(x,z)>=height);
  assert.equal(flightBlocked(x,height-.1,z),true);
});

test('De getekende boomkruin blokkeert de drone, met vrije doorgang onder de takken',()=>{
  const tree=proceduralTree(-5,-32);
  const [trunk,crown]=proceduralSolids(tree,coastHeight(tree.x,tree.z));
  const x=tree.x+.46+.85+.3;
  assert.equal(flightBlocked(x,trunk.top-1.2,tree.z),false);
  assert.equal(flightBlocked(x,crown.top-.1,tree.z),true);
});

test('Biomen vloeien in elkaar over: de gewichten tellen op tot 1',()=>{
  for(let x=-600;x<=600;x+=53)for(let z=-600;z<=600;z+=47){
    const w=proceduralWeights(x,z);
    const sum=w.strand+w.gebergte+w.woestijn+w.bos+w.grasland;
    assert.ok(Math.abs(sum-1)<1e-12,'som '+sum+' op '+x+','+z);
  }
});

test('Het terrein glooit: geen tredes van 2 m tussen biomen of aan de rand van het startgebied',()=>{
  let steep=0;
  for(let x=-400;x<400;x+=2)for(let z=-400;z<400;z+=2){
    if(isStarterTile(x,z))continue;
    const h=coastHeight(x,z);
    for(const next of [coastHeight(x+2,z),coastHeight(x,z+2)])
      if(Number.isFinite(h)&&Number.isFinite(next)&&Math.abs(h-next)>=2)steep++;
  }
  assert.equal(steep,0);
  // De eerste rij buiten het startgebied sluit aan op de rand.
  for(let x=COAST_BOUNDS.minX;x<=COAST_BOUNDS.maxX;x+=2){
    const edge=coastHeight(x,COAST_BOUNDS.maxZ),out=coastHeight(x,COAST_BOUNDS.maxZ+2);
    assert.ok(Math.abs(edge-out)<1,'naad op x='+x+': '+edge+' tegen '+out);
  }
});

test('Een procedureel bos is even dicht als het handgemaakte, met open plekken',()=>{
  let area=0,trees=0,lone=0;
  for(let x=-400;x<400;x+=6)for(let z=-400;z<400;z+=6)if(proceduralBiome(x+3,z+3)==='bos')area++;
  for(const tree of proceduralTreesIn(-400,400,-400,400)){
    const biome=proceduralBiome(tree.x,tree.z);
    if(biome==='bos')trees++;
    else if(biome==='grasland')lone++;
  }
  const perTree=area*36/trees;
  assert.ok(perTree<70,'een boom per '+perTree.toFixed(0)+' m2');
  assert.ok(perTree>40,'geen open plekken: een boom per '+perTree.toFixed(0)+' m2');
  assert.ok(lone>0,'geen losse bomen in het grasland');
});
