import {proceduralBiome,proceduralHash} from './procedural-world.mjs';

export const ACTIVE_OBJECTIVES=9;
export const OBJECTIVE_CHUNK_SIZE=64;
export const OBJECTIVE_CHUNK_LIMIT=2;

const hashUnit=(x,z,seed)=>proceduralHash(x,z,seed)/0x100000000;
const chunkKey=(x,z)=>`${Math.floor(x/OBJECTIVE_CHUNK_SIZE)},${Math.floor(z/OBJECTIVE_CHUNK_SIZE)}`;

function candidate(seed,serial,attempt,focusX,focusZ){
  const mixed=(seed^Math.imul(serial,0x9e3779b1)^Math.imul(attempt+1,0x85ebca77))>>>0;
  const originX=Math.floor(focusX/OBJECTIVE_CHUNK_SIZE),originZ=Math.floor(focusZ/OBJECTIVE_CHUNK_SIZE);
  const chunkX=originX+proceduralHash(serial+attempt*37,serial*5-attempt,mixed)%5-2;
  const chunkZ=originZ+proceduralHash(attempt*7-serial,serial*11+attempt,mixed^0x51ed270b)%5-2;
  const x=chunkX*OBJECTIVE_CHUNK_SIZE+8+hashUnit(chunkX*31+serial+attempt,chunkZ*17-serial,mixed)*48;
  const z=chunkZ*OBJECTIVE_CHUNK_SIZE+8+hashUnit(chunkX*19-attempt,chunkZ*23+serial,mixed^0x2c1b3c6d)*48;
  return {x,z,chunk:chunkKey(x,z),roll:hashUnit(serial+attempt*13,chunkX-chunkZ,mixed^0x165667b1)};
}

function findPosition({seed,serial,id,focusX,focusZ,active,radio,groundAt,blockedAt,ring}){
  for(let attempt=0;attempt<4096;attempt++){
    const point=candidate(seed,serial,attempt,focusX,focusZ);
    if(Math.hypot(point.x-focusX,point.z-focusZ)>160||
      Math.hypot(point.x-radio.x,point.z-radio.z)>radio.range-12)continue;
    if(active.filter(item=>chunkKey(item.x,item.z)===point.chunk).length>=OBJECTIVE_CHUNK_LIMIT)continue;
    if(active.some(item=>Math.hypot(item.x-point.x,item.z-point.z)<12))continue;
    const ground=groundAt(point.x,point.z);
    if(ring){
      const y=Number.isFinite(ground)?Math.min(20,Math.max(4,ground+5)):4.8;
      if(blockedAt(point.x,y,point.z))continue;
      return {id,serial,x:point.x,y,z:point.z,radius:2.1,yaw:point.roll*Math.PI*2};
    }
    if(!Number.isFinite(ground)){
      return {id,serial,kind:'zwemmer',x:point.x,z:point.z,availableAt:0};
    }
    const biome=proceduralBiome(point.x,point.z,seed);
    const kind=biome==='woestijn'?'zand':biome==='gebergte'?'rots':biome==='bos'?'bos':'strand';
    const height=ground+(kind==='zand'?.4:1.8);
    if(blockedAt(point.x,height,point.z))continue;
    return {id,serial,kind,x:point.x,z:point.z,availableAt:0};
  }
  throw new Error(`Geen vrije plek voor objectief ${serial}`);
}

export function spawnRescueObjective(options){
  return findPosition({...options,ring:false});
}

export function spawnRingObjective(options){
  return findPosition({...options,ring:true});
}
