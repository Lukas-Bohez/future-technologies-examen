import {CAMERA,COAST_BOUNDS,COAST_CEILING,FOREST_RINGS,PEOPLE,SHORE_Z,coastHeight,landUnderDrone,personFloor,personTop} from './coast.mjs';

// Spelmeters en spelgrenzen voor het virtuele golfbassin.
export const tile = 2, clearance = 1.2;
export function wave(x,z,t) {
  const u=Math.round(x/tile)*tile, v=Math.round(z/tile)*tile;
  return Math.round((1.6*Math.sin(.11*u+.16*v-t*1.1)+.65*Math.sin(.24*u-.08*v-t*.7))*5)/5;
}
export function surface(x,z,t) {
  return Math.max(coastHeight(x,z),wave(x,z,t));
}
// De omhullende straal van 1,24 m dekt de romp bij elke draairichting.
export function terrainUnderDrone(x,z,t,scale=1) {
  const radius=1.24*scale;
  let crest=landUnderDrone(x,z,radius);
  for(let u=Math.round((x-radius)/tile);u<=Math.round((x+radius)/tile);u++){
    for(let v=Math.round((z-radius)/tile);v<=Math.round((z+radius)/tile);v++){
      crest=Math.max(crest,wave(u*tile,v*tile,t));
    }
  }
  return crest;
}
export const hullDepth=.24;
export function returnToDeck(p,dt,t,people=PEOPLE) {
  const distance=Math.hypot(p.x,p.z);
  p.pitch=p.roll=0;
  p.vx=p.vz=0;
  if(distance>5*dt){
    p.x-=p.x/distance*5*dt;
    p.z-=p.z/distance*5*dt;
    maintainClearance(p,p.y,t,people);
    return false;
  }
  p.x=p.z=0;
  const deck=wave(0,0,t)+.8;
  p.y=Math.max(deck,p.y-dt*.8);
  p.gap=Math.max(0,p.y-seaFloorAtPilot(p,t,people));
  p.warning=false;
  return p.y===deck;
}

function seaFloorAtPilot(p,t,people){
  const tilt=.86*(Math.abs(Math.sin(p.pitch||0))+Math.abs(Math.sin(p.roll||0)));
  return Math.max(terrainUnderDrone(p.x,p.z,t),personFloor(p.x,p.z,t,wave,people))+hullDepth+tilt;
}
const clamp=(n,lo,hi)=>Math.max(lo,Math.min(hi,n));
function maintainClearance(p,requested,t,people){
  const floor=seaFloorAtPilot(p,t,people);
  p.intervening=requested<floor+clearance;
  p.warning=requested-floor<clearance+.65;
  p.y=Math.max(requested,floor+clearance);
  p.gap=p.y-floor;
}

// Volg het huidige snelheidstraject en evalueer het oppervlak op de toekomstige golfklok.
export function clearanceForecast(p,t,people) {
  const tilt=.86*(Math.abs(Math.sin(p.pitch))+Math.abs(Math.sin(p.roll)));
  for(let step=1;step<=12;step++){
    const seconds=step*.125;
    const x=clamp(p.x+p.vx*seconds,COAST_BOUNDS.minX,COAST_BOUNDS.maxX);
    const z=clamp(p.z+p.vz*seconds,COAST_BOUNDS.minZ,COAST_BOUNDS.maxZ);
    const y=Math.min(COAST_CEILING,p.y+p.vy*seconds);
    const future=t+seconds;
    const floor=Math.max(terrainUnderDrone(x,z,future),personFloor(x,z,future,wave,people))+hullDepth+tilt;
    if(y-floor<clearance)return seconds;
  }
  return 0;
}

export function crossedRing(ring,previous,p) {
  if(!ring||previous.z>=ring.z||p.z<ring.z)return false;
  const fraction=(ring.z-previous.z)/(p.z-previous.z);
  const x=previous.x+(p.x-previous.x)*fraction, y=previous.y+(p.y-previous.y)*fraction;
  return Math.hypot(x-ring.x,y-ring.y)<=ring.radius-.55;
}

function assistForest(p,input,weight){
  const ring=FOREST_RINGS[p.ring||0];
  const distance=ring?ring.z-p.z:0;
  p.assisted=false;
  if(ring&&p.vz>.7&&distance>0&&distance<11&&Math.abs(ring.x-p.x)<6&&Math.abs(ring.y-p.y)<5){
    if(!input.x)p.vx+=clamp((ring.x-p.x)*.8,-2.5,2.5)*weight;
    if(!input.y)p.vy+=clamp((ring.y-p.y)*.85,-3,3)*weight;
    p.assisted=true;
  }
  if(p.z<SHORE_Z-6||Math.hypot(p.vx,p.vz)<.5)return;
  const height=landUnderDrone(p.x+p.vx*.65,p.z+p.vz*.65)+hullDepth+clearance+.2;
  if(height<=p.y)return;
  p.vx*=.55;p.vz*=.55;
  p.vy=Math.max(p.vy,Math.min(2.8,(height-p.y)*2));
  p.assisted=true;
}

export function advancePilot(p, input, dt, t, people=PEOPLE) {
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
  assistForest(p,input,weight);
  const previous={x:p.x,y:p.y,z:p.z};
  p.x=clamp(p.x+p.vx*dt,COAST_BOUNDS.minX,COAST_BOUNDS.maxX);
  p.z=clamp(p.z+p.vz*dt,COAST_BOUNDS.minZ,COAST_BOUNDS.maxZ);
  maintainClearance(p,clamp(p.y+p.vy*dt,-4,COAST_CEILING),t,people);
  p.alertIn=p.intervening?0:clearanceForecast(p,t,people);
  if(crossedRing(FOREST_RINGS[p.ring||0],previous,p))p.ring=(p.ring||0)+1;
}

export function canPhotograph(p,target,t) {
  const dx=target.x-p.x, dz=target.z-p.z;
  const distance=Math.hypot(dx,dz);
  const yaw=p.yaw||0;
  const height=p.y-personTop(target,t,wave);
  return height>=CAMERA.minHeight&&height<=CAMERA.maxHeight&&distance>=2&&distance<=19&&
    (dx*Math.sin(yaw)+dz*Math.cos(yaw))/distance>=Math.cos(Math.PI/8);
}
