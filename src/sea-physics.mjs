// Spelmeters en spelgrenzen voor het virtuele golfbassin.
export const tile = 2, clearance = 1.2;
export function wave(x,z,t) {
  const u=Math.round(x/tile)*tile, v=Math.round(z/tile)*tile;
  return Math.round((1.6*Math.sin(.11*u+.16*v-t*1.1)+.65*Math.sin(.24*u-.08*v-t*.7))*5)/5;
}
export function landHeight(x,z) {
  const u=Math.round(x/tile)*tile, v=Math.round(z/tile)*tile;
  const inland=v-(14+2*Math.floor(Math.abs(u)/8)+(u<0?2:0));
  if(inland<0)return 0;
  return inland<4?2.4:inland<10?3.2:4.4;
}
export function surface(x,z,t) {
  return landHeight(x,z)||wave(x,z,t);
}
// De omhullende straal van 1,24 m dekt de romp bij elke draairichting.
export function terrainUnderDrone(x,z,t,scale=1) {
  const radius=1.24*scale;
  let crest=-Infinity;
  for(let u=Math.round((x-radius)/tile);u<=Math.round((x+radius)/tile);u++){
    for(let v=Math.round((z-radius)/tile);v<=Math.round((z+radius)/tile);v++){
      crest=Math.max(crest,surface(u*tile,v*tile,t));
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

function seaFloorAtPilot(p,t){
  const tilt=.86*(Math.abs(Math.sin(p.pitch||0))+Math.abs(Math.sin(p.roll||0)));
  return terrainUnderDrone(p.x,p.z,t)+hullDepth+tilt;
}
const clamp=(n,lo,hi)=>Math.max(lo,Math.min(hi,n));
function maintainClearance(p,requested,t){
  const floor=seaFloorAtPilot(p,t);
  p.intervening=requested<floor+clearance;
  p.warning=requested-floor<clearance+.65;
  p.y=Math.max(requested,floor+clearance);
  p.gap=p.y-floor;
}

// Volg het huidige snelheidstraject en evalueer het oppervlak op de toekomstige golfklok.
export function clearanceForecast(p,t) {
  const tilt=.86*(Math.abs(Math.sin(p.pitch))+Math.abs(Math.sin(p.roll)));
  for(let step=1;step<=12;step++){
    const seconds=step*.125;
    const x=clamp(p.x+p.vx*seconds,-24,24);
    const z=clamp(p.z+p.vz*seconds,-24,24);
    const y=Math.min(18,p.y+p.vy*seconds);
    const floor=terrainUnderDrone(x,z,t+seconds)+hullDepth+tilt;
    if(y-floor<clearance)return seconds;
  }
  return 0;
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
  p.x=clamp(p.x+p.vx*dt,-24,24);
  p.z=clamp(p.z+p.vz*dt,-24,24);
  maintainClearance(p,clamp(p.y+p.vy*dt,-4,18),t);
  p.alertIn=p.intervening?0:clearanceForecast(p,t);
}

export function canPhotograph(p,target) {
  const dx=target.x-p.x, dz=target.z-p.z;
  const distance=Math.hypot(dx,dz);
  const yaw=p.yaw||0;
  return distance>=2&&distance<=19&&
    (dx*Math.sin(yaw)+dz*Math.cos(yaw))/distance>=Math.cos(Math.PI/8);
}
