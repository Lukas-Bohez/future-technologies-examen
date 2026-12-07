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

export function proceduralHeight(x,z,seed=DEFAULT_WORLD_SEED){
  if(x>=-42&&x<=42&&z>76&&z<=100)return Math.round((4+noise(x,z,38,seed^0x4f1bbcdc)-.5)*2)/2;
  const biome=proceduralBiome(x,z,seed);
  if(biome==='zee')return -Infinity;
  const continent=noise(x,z,320,seed);
  const detail=noise(x,z,38,seed^0x4f1bbcdc)-.5;
  let height;
  switch(biome){
    case 'strand': height=.7+(continent-.28)*17+detail*.8;break;
    case 'woestijn': height=5+continent*3+Math.abs(detail)*5;break;
    case 'gebergte': height=12+(continent-.78)*22+detail*3;break;
    case 'bos': height=4+continent*3+detail*2;break;
    default: height=3+continent*2+detail*1.5;
  }
  return Math.round(Math.max(.5,Math.min(22,height))*2)/2;
}

export function proceduralCellHeight(x,z,seed=DEFAULT_WORLD_SEED){
  return proceduralHeight(Math.round(x/2)*2,Math.round(z/2)*2,seed);
}

export function isStarterFeature({x,z}){
  return x>=-39&&x<=39&&z>=-37&&z<=100;
}

export function proceduralSolids(feature,ground){
  const {x,z,kind,radius,height}=feature;
  const top=ground+height;
  const box=(kind,bottom,top,half)=>({kind,x,z,bottom,top,hx:half,hz:half});
  if(kind==='boom')return [box('trunk',ground,top,.46),box('leaves',top,top+2.35,2.1),
    box('leaves',top+2.35,top+3.4,1.3)];
  return [box(kind==='cactus'?'cactus':'rock',ground,top,kind==='cactus'?.4:radius)];
}

export function proceduralFeature(cellX,cellZ,seed=DEFAULT_WORLD_SEED){
  const roll=hash(cellX,cellZ,seed)/0x100000000;
  if(roll>.38)return null;
  const x=cellX*32+4+hash(cellX+31,cellZ-7,seed)/0x100000000*24;
  const z=cellZ*32+4+hash(cellX-11,cellZ+19,seed)/0x100000000*24;
  const biome=proceduralBiome(x,z,seed);
  if(biome==='bos'&&roll<.28)return {kind:'boom',x,z,radius:2.6,height:6+hash(cellX,cellZ+1,seed)/0x100000000*5};
  if(biome==='woestijn'&&roll<.22)return {kind:'cactus',x,z,radius:.65,height:3+hash(cellX+1,cellZ,seed)/0x100000000*4};
  if(biome==='gebergte'&&roll<.32)return {kind:'rots',x,z,radius:2+hash(cellX,cellZ-1,seed)/0x100000000*2,height:2+hash(cellX-1,cellZ,seed)/0x100000000*4};
  return null;
}

export function proceduralVariation(x,z,seed=DEFAULT_WORLD_SEED){
  const cellX=Math.floor(x/2),cellZ=Math.floor(z/2);
  return .94+hash(cellX,cellZ,seed)/0x100000000*.1;
}

export function proceduralFeaturesNear(x,z,seed=DEFAULT_WORLD_SEED){
  const cx=Math.floor(x/32),cz=Math.floor(z/32),features=[];
  for(let dx=-1;dx<=1;dx++)for(let dz=-1;dz<=1;dz++){
    const feature=proceduralFeature(cx+dx,cz+dz,seed);
    if(feature)features.push(feature);
  }
  return features;
}
