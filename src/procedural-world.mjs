export const DEFAULT_WORLD_SEED=0x6a09e667;

const lerp=(a,b,t)=>a+(b-a)*t;
const smooth=t=>t*t*(3-2*t);

function hash(x,z,seed){
  let value=(Math.imul(x|0,0x9e3779b1)^Math.imul(z|0,0x85ebca77)^seed)>>>0;
  value=Math.imul(value^(value>>>16),0x7feb352d)>>>0;
  value=Math.imul(value^(value>>>15),0x846ca68b)>>>0;
  return (value^(value>>>16))>>>0;
}

export function proceduralHash(x,z,seed=DEFAULT_WORLD_SEED){
  return hash(x,z,seed);
}

function noise(x,z,scale,seed){
  const sx=x/scale,sz=z/scale,x0=Math.floor(sx),z0=Math.floor(sz);
  const tx=smooth(sx-x0),tz=smooth(sz-z0);
  const value=(ix,iz)=>hash(ix,iz,seed)/0x100000000;
  return lerp(lerp(value(x0,z0),value(x0+1,z0),tx),
    lerp(value(x0,z0+1),value(x0+1,z0+1),tx),tz);
}

export function proceduralBiome(x,z,seed=DEFAULT_WORLD_SEED){
  const continent=noise(x,z,320,seed);
  if(continent<.28)return 'zee';
  if(continent<.39)return 'strand';
  const moisture=noise(x+900,z-430,180,seed^0x51ed270b);
  const heat=noise(x-730,z+280,240,seed^0x2c1b3c6d);
  if(continent>.78&&heat<.62)return 'gebergte';
  if(heat>.53&&moisture<.46)return 'woestijn';
  if(moisture>.54)return 'bos';
  return 'grasland';
}

// Hoe sterk elk biome op (x, z) meetelt. Dezelfde drempels als proceduralBiome,
// maar met een zachte rand van ongeveer twintig meter: zo groeit een berg uit
// het grasland in plaats van er als een muur naast te staan.
const BLEND=.1;
const edge=(value,threshold)=>smooth(Math.max(0,Math.min(1,(value-threshold)/BLEND+.5)));

export function proceduralWeights(x,z,seed=DEFAULT_WORLD_SEED){
  const continent=noise(x,z,320,seed);
  const moisture=noise(x+900,z-430,180,seed^0x51ed270b);
  const heat=noise(x-730,z+280,240,seed^0x2c1b3c6d);
  let rest=edge(continent,.39);
  const strand=1-rest;
  const mountain=edge(continent,.78)*(1-edge(heat,.62)), gebergte=rest*mountain;
  rest*=1-mountain;
  const dry=edge(heat,.53)*(1-edge(moisture,.46)), woestijn=rest*dry;
  rest*=1-dry;
  const wet=edge(moisture,.54), bos=rest*wet;
  return {continent,strand,gebergte,woestijn,bos,grasland:rest*(1-wet)};
}

export function proceduralHeight(x,z,seed=DEFAULT_WORLD_SEED){
  const w=proceduralWeights(x,z,seed), c=w.continent;
  if(c<.28)return -Infinity;
  const detail=noise(x,z,38,seed^0x4f1bbcdc)-.5;
  const height=w.strand*(.7+(c-.28)*17+detail*.8)
    +w.gebergte*(12+(c-.78)*22+detail*3)
    +w.woestijn*(5+c*3+Math.abs(detail)*5)
    +w.bos*(4+c*3+detail*2)
    +w.grasland*(3+c*2+detail*1.5);
  return Math.round(Math.max(.5,Math.min(22,height))*2)/2;
}

export function proceduralCellHeight(x,z,seed=DEFAULT_WORLD_SEED){
  return proceduralHeight(Math.round(x/2)*2,Math.round(z/2)*2,seed);
}

export function isStarterFeature({x,z}){
  return x>=-39&&x<=39&&z>=-37&&z<=100;
}

// Een boom groeit niet in de branding: lager dan 1,2 m blijft de plek leeg.
export function proceduralSolids(feature,ground){
  const {x,z,kind,radius,height}=feature;
  const top=ground+height;
  const box=(kind,bottom,top,half)=>({kind,x,z,bottom,top,hx:half,hz:half});
  if(kind==='boom')return ground<1.2?[]:[box('trunk',ground,top,.46),box('leaves',top,top+2.35,radius-.5),
    box('leaves',top+2.35,top+3.4,radius-1.3)];
  return [box(kind==='cactus'?'cactus':'rock',ground,top,kind==='cactus'?.4:radius)];
}

// Cactussen en rotsen: hooguit één per vak van 32 m. Bomen staan op hun eigen,
// veel fijnere raster (proceduralTree).
export function proceduralFeature(cellX,cellZ,seed=DEFAULT_WORLD_SEED){
  const roll=hash(cellX,cellZ,seed)/0x100000000;
  if(roll>.38)return null;
  const x=cellX*32+4+hash(cellX+31,cellZ-7,seed)/0x100000000*24;
  const z=cellZ*32+4+hash(cellX-11,cellZ+19,seed)/0x100000000*24;
  const biome=proceduralBiome(x,z,seed);
  if(biome==='woestijn'&&roll<.22)return {kind:'cactus',x,z,radius:.65,height:3+hash(cellX+1,cellZ,seed)/0x100000000*4};
  if(biome==='gebergte'&&roll<.32)return {kind:'rots',x,z,radius:2+hash(cellX,cellZ-1,seed)/0x100000000*2,height:2+hash(cellX-1,cellZ,seed)/0x100000000*4};
  return null;
}

// Bossen: een boom per vak van 6 m, zoals het handgemaakte bos, met wat
// verschuiving. Hoe dieper in het bos, hoe dichter. Open plekken komen uit hun
// eigen ruis, en in het grasland staat af en toe een losse boom.
export const TREE_CELL=6;
const treeX=(cellX,cellZ,seed)=>cellX*TREE_CELL+1+hash(cellX+71,cellZ-13,seed)/0x100000000*4;
const treeZ=(cellX,cellZ,seed)=>cellZ*TREE_CELL+1+hash(cellX-29,cellZ+57,seed)/0x100000000*4;

export function proceduralTree(cellX,cellZ,seed=DEFAULT_WORLD_SEED){
  const x=treeX(cellX,cellZ,seed), z=treeZ(cellX,cellZ,seed);
  const w=proceduralWeights(x,z,seed);
  if(w.continent<.28)return null;
  const open=smooth(Math.max(0,Math.min(1,(noise(x,z,46,seed^0x1f83d9ab)-.24)/.18)));
  const chance=w.bos*.86*open+w.grasland*.035;
  if(hash(cellX,cellZ,seed^0x5be0cd19)/0x100000000>=chance)return null;
  const size=hash(cellX+5,cellZ+3,seed)/0x100000000;
  return {kind:'boom',x,z,radius:1.8+size*.8,height:4+hash(cellX-3,cellZ+9,seed)/0x100000000*3+size*2};
}

export function proceduralTreesIn(minX,maxX,minZ,maxZ,seed=DEFAULT_WORLD_SEED){
  const trees=[];
  for(let cz=Math.floor(minZ/TREE_CELL);cz<=Math.floor(maxZ/TREE_CELL);cz++){
    for(let cx=Math.floor(minX/TREE_CELL);cx<=Math.floor(maxX/TREE_CELL);cx++){
      // Eerst de plaats (twee hashes), pas dan de ruis van het biome.
      const x=treeX(cx,cz,seed), z=treeZ(cx,cz,seed);
      if(x<minX||x>=maxX||z<minZ||z>=maxZ)continue;
      const tree=proceduralTree(cx,cz,seed);
      if(tree)trees.push(tree);
    }
  }
  return trees;
}

export function proceduralVariation(x,z,seed=DEFAULT_WORLD_SEED){
  const cellX=Math.floor(x/2),cellZ=Math.floor(z/2);
  return .94+hash(cellX,cellZ,seed)/0x100000000*.1;
}

// Alles wat een drone op (x, z) kan raken: de cactussen en rotsen uit de 3x3
// vakken van 32 m, en de bomen tot reach meter ver (standaard TREE_REACH).
export const TREE_REACH=8;
export function proceduralFeaturesNear(x,z,seed=DEFAULT_WORLD_SEED,reach=TREE_REACH){
  const cx=Math.floor(x/32),cz=Math.floor(z/32),features=[];
  for(let dx=-1;dx<=1;dx++)for(let dz=-1;dz<=1;dz++){
    const feature=proceduralFeature(cx+dx,cz+dz,seed);
    if(feature)features.push(feature);
  }
  features.push(...proceduralTreesIn(x-reach,x+reach,z-reach,z+reach,seed));
  return features;
}
