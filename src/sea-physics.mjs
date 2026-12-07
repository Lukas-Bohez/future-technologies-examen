// Spelmeters en spelgrenzen voor de wereld: zee, strand, bos en vuurtoren.
import {COAST_BOUNDS,landUnderDrone,personFloor} from './coast.mjs';
export const tile = 2, clearance = 1.2;
/** Waar je mag vliegen: de hele zee en de kust erachter. */
export const bounds = COAST_BOUNDS, ceiling = 26;
export function wave(x,z,t) {
  const u=Math.round(x/tile)*tile, v=Math.round(z/tile)*tile;
  return Math.round((1.6*Math.sin(.11*u+.16*v-t*1.1)+.65*Math.sin(.24*u-.08*v-t*.7))*5)/5;
}
// De omhullende straal van 1,24 m dekt de romp bij elke draairichting.
export function waterUnderDrone(x,z,t,scale=1) {
  const radius=1.24*scale;
  let crest=-Infinity;
  for(let u=Math.round((x-radius)/tile);u<=Math.round((x+radius)/tile);u++){
    for(let v=Math.round((z-radius)/tile);v<=Math.round((z+radius)/tile);v++){
      crest=Math.max(crest,wave(u*tile,v*tile,t));
    }
  }
  return crest;
}
export const hullDepth=.24;
export function returnToDeck(p,dt,t) {
  const distance=Math.hypot(p.x,p.z);
  p.pitch=p.roll=0;
  p.vx=p.vz=0;
  if(distance>5*dt){
    p.x-=p.x/distance*5*dt;
    p.z-=p.z/distance*5*dt;
    maintainClearance(p,p.y,t);
    return false;
  }
  p.x=p.z=0;
  const deck=wave(0,0,t)+.8;
  p.y=Math.max(deck,p.y-dt*.8);
  p.gap=Math.max(0,p.y-seaFloorAtPilot(p,t));
  p.warning=false;
  return p.y===deck;
}

// Het hoogste wat onder de romp zit: golf, grond, boom, vuurtoren of iemands hoofd (plus marge).
// p.near zegt wat het was, zodat de melding klopt.
function seaFloorAtPilot(p,t){
  const tilt=.86*(Math.abs(Math.sin(p.pitch||0))+Math.abs(Math.sin(p.roll||0)));
  const water=waterUnderDrone(p.x,p.z,t), land=landUnderDrone(p.x,p.z), person=personFloor(p.x,p.z,t,wave);
  const top=Math.max(water,land,person);
  p.near=top===person?'persoon':top===land?'land':'golf';
  return top+hullDepth+tilt;
}
const clamp=(n,lo,hi)=>Math.max(lo,Math.min(hi,n));
function maintainClearance(p,requested,t){
  const floor=seaFloorAtPilot(p,t);
  p.warning=requested-floor<clearance+.65;
  p.y=Math.max(requested,floor+clearance);
  p.gap=p.y-floor;
}

export function advancePilot(p, input, dt, t) {
  const len=Math.max(1,Math.hypot(input.x,input.z));
  const side=input.x/len, forward=input.z/len;
  p.yaw=((p.yaw||0)+(input.yaw||0)*dt*1.6)%(2*Math.PI);
  const sin=Math.sin(p.yaw), cos=Math.cos(p.yaw);
  const weight=1-Math.exp(-4*dt);
  const ease=(current,target)=>(current||0)+(target-(current||0))*weight;
  p.pitch=ease(p.pitch,forward*.35);
  p.roll=ease(p.roll,-side*.35);
  p.vx=ease(p.vx,(side*cos+forward*sin)*7);
  p.vz=ease(p.vz,(forward*cos-side*sin)*7);
  p.vy=ease(p.vy,input.y*4);
  p.x=clamp(p.x+p.vx*dt,bounds.minX,bounds.maxX);
  p.z=clamp(p.z+p.vz*dt,bounds.minZ,bounds.maxZ);
  maintainClearance(p,clamp(p.y+p.vy*dt,-4,ceiling),t);
}
