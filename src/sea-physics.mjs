// Spelmeters en spelgrenzen voor het virtuele golfbassin.
export const tile = 2, clearance = 1.2;
export function wave(x,z,t) {
  const u=Math.round(x/tile)*tile, v=Math.round(z/tile)*tile;
  return Math.round((1.6*Math.sin(.11*u+.16*v-t*1.1)+.65*Math.sin(.24*u-.08*v-t*.7))*5)/5;
}
// De getekende quad is maximaal 1,70 bij 1,72 spelmeter en draait niet.
// Omdat beide zijden smaller zijn dan een tegel, bestrijken de vier hoeken
// alle watertegels die onder de quad kunnen liggen.
export function waterUnderDrone(x,z,t,scale=1) {
  const dx=.85*scale, dz=.86*scale;
  return Math.max(wave(x-dx,z-dz,t),wave(x+dx,z-dz,t),
    wave(x-dx,z+dz,t),wave(x+dx,z+dz,t));
}
export const hullDepth=.24;
export function returnToDeck(p,dt,t) {
  const distance=Math.hypot(p.x,p.z);
  if(distance>5*dt){
    advancePilot(p,{x:-p.x/distance*5/7,z:-p.z/distance*5/7,y:0},dt,t);
    return false;
  }
  p.x=p.z=0;
  const deck=wave(0,0,t)+.8;
  p.y=Math.max(deck,p.y-dt*.8);
  p.gap=Math.max(0,p.y-seaFloorAtPilot(p,t));
  p.warning=false;
  return p.y===deck;
}

function seaFloorAtPilot(p,t){
  return waterUnderDrone(p.x,p.z,t)+hullDepth;
}
export function advancePilot(p, input, dt, t) {
  const clamp=(n,lo,hi)=>Math.max(lo,Math.min(hi,n));
  const len=Math.max(1,Math.hypot(input.x,input.z));
  p.x=clamp(p.x+input.x/len*dt*7,-24,24);
  p.z=clamp(p.z+input.z/len*dt*7,-24,24);
  const floor=seaFloorAtPilot(p,t);
  const requested=clamp(p.y+input.y*dt*4,-4,18);
  p.warning=requested-floor<clearance+.65;
  p.y=Math.max(requested,floor+clearance);
  p.gap=p.y-floor;
}
