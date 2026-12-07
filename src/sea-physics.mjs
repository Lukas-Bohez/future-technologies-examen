import {COAST_CEILING,PEOPLE,coastHeight,flightBlocked,flightGround,forestCourse,landUnderDrone,limitFlight,personFloor,personTop} from './coast.mjs';
import {weatherStrength} from './sea-weather.mjs';
import {cockpitScore} from './sea-camera.mjs';
import {avoidHazards} from './hazards.mjs';

// Spelmeters en spelgrenzen voor het virtuele golfbassin.
// De grenzen voor vrije hoogte komen uit src/zee-grenzen.json (zie zee-grenzen.test.mjs).
export const tile = 2, clearance = 1.2, warningClearance = 1.85;
export const boostSpeed = 18;
export function wave(x,z,t,weather) {
  const u=Math.round(x/tile)*tile, v=Math.round(z/tile)*tile;
  const strength=weather?weatherStrength(weather,t):0;
  const height=(1+.55*strength)*(1.6*Math.sin(.11*u+.16*v-t*1.1)+.65*Math.sin(.24*u-.08*v-t*.7))+
    .35*strength*Math.sin(.34*u+.12*v-t*2.7);
  return Math.round(height*5)/5;
}
export function surface(x,z,t,waveAt=wave) {
  return Math.max(coastHeight(x,z),waveAt(x,z,t));
}
// De omhullende straal van 1,24 m dekt de romp bij elke draairichting.
export function terrainUnderDrone(x,z,t,scale=1,flightY=Infinity,waveAt=wave) {
  const radius=1.24*scale;
  let crest=Number.isFinite(flightY)?flightGround(x,z,flightY,radius):landUnderDrone(x,z,radius);
  for(let u=Math.round((x-radius)/tile);u<=Math.round((x+radius)/tile);u++){
    for(let v=Math.round((z-radius)/tile);v<=Math.round((z+radius)/tile);v++){
      crest=Math.max(crest,waveAt(u*tile,v*tile,t));
    }
  }
  return crest;
}
export const hullDepth=.24;
export function returnToDeck(p,dt,t,people=PEOPLE,waveAt=wave,speed=5) {
  if(dt<=0)return false;
  p.turnRemaining=0;
  const distance=Math.hypot(p.x,p.z);
  p.pitch=p.roll=0;
  p.vx=p.vy=p.vz=p.alertIn=0;
  p.assisted=p.radioLimit=p.intervening=false;
  if(distance>speed*dt){
    const outside=limitFlight(p.x,p.z,p.radios).limited;
    const limit=(x,z)=>outside?{x,z}:limitFlight(x,z,p.radios);
    let dx=-p.x,dz=-p.z;
    if(p.y<9.5&&p.z>60&&p.z<72&&Math.abs(p.x)<3){dx=-p.x*.75;dz=59-p.z;}
    const heading=Math.atan2(dx,dz), remaining=Math.hypot(dx,dz);
    const step=Math.min(speed*dt,remaining), lookahead=Math.min(remaining,speed*.5);
    const ahead=limit(p.x+Math.sin(heading)*lookahead,p.z+Math.cos(heading)*lookahead);
    const lift=Math.min(COAST_CEILING,p.y+2*dt);
    if(flightBlocked(ahead.x,p.y,ahead.z)&&lift>p.y&&!flightBlocked(p.x,Math.min(COAST_CEILING,p.y+1),p.z)){
      p.y=lift;
      p.assisted=true;
    }else{
      let moved=false;
      for(const angle of [0,.8,-.8,1.4,-1.4]){
        const {x,z}=limit(p.x+Math.sin(heading+angle)*step,p.z+Math.cos(heading+angle)*step);
        if(flightBlocked(x,p.y,z))continue;
        p.vx=(x-p.x)/dt;p.vz=(z-p.z)/dt;
        if(Math.hypot(p.vx,p.vz)>.05)p.yaw=Math.atan2(p.vx,p.vz);
        p.x=x;p.z=z;moved=true;p.assisted=angle!==0;
        break;
      }
      if(!moved&&lift>p.y&&!flightBlocked(p.x,lift,p.z)){p.y=lift;p.assisted=true;}
    }
    maintainClearance(p,p.y,t,people,waveAt);
    return false;
  }
  p.x=p.z=0;
  const deck=waveAt(0,0,t)+.8;
  p.y=Math.max(deck,p.y-dt*.8);
  p.gap=Math.max(0,p.y-seaFloorAtPilot(p,t,people,waveAt));
  p.warning=false;
  return p.y===deck;
}

function seaFloorAtPilot(p,t,people,waveAt){
  const tilt=.86*(Math.abs(Math.sin(p.pitch||0))+Math.abs(Math.sin(p.roll||0)));
  return Math.max(terrainUnderDrone(p.x,p.z,t,1,p.y,waveAt),personFloor(p.x,p.z,t,waveAt,people))+hullDepth+tilt;
}
const clamp=(n,lo,hi)=>Math.max(lo,Math.min(hi,n));
function maintainClearance(p,requested,t,people,waveAt){
  const floor=seaFloorAtPilot(p,t,people,waveAt);
  p.intervening=requested<floor+clearance;
  p.warning=requested-floor<warningClearance;
  p.y=Math.max(requested,floor+clearance);
  p.gap=p.y-floor;
  if(p.intervening&&p.vy<0)p.vy=0;
}

// Volg het huidige snelheidstraject en evalueer het oppervlak op de toekomstige golfklok.
export function clearanceForecast(p,t,people,waveAt=wave) {
  const tilt=.86*(Math.abs(Math.sin(p.pitch))+Math.abs(Math.sin(p.roll)));
  for(let step=1;step<=12;step++){
    const seconds=step*.125;
    const {x,z}=limitFlight(p.x+p.vx*seconds,p.z+p.vz*seconds,p.radios);
    const y=Math.min(COAST_CEILING,p.y+p.vy*seconds);
    const future=t+seconds;
    const floor=Math.max(terrainUnderDrone(x,z,future,1,p.y,waveAt),personFloor(x,z,future,waveAt,people))+hullDepth+tilt;
    if(y-floor<clearance||flightBlocked(x,y,z))return seconds;
  }
  return 0;
}

export function crossedRing(ring,previous,p) {
  if(!ring)return false;
  const yaw=ring.yaw||0,nx=Math.sin(yaw),nz=Math.cos(yaw);
  const before=(previous.x-ring.x)*nx+(previous.z-ring.z)*nz;
  const after=(p.x-ring.x)*nx+(p.z-ring.z)*nz;
  if(before===0||before*after>0)return false;
  const fraction=-before/(after-before);
  const x=previous.x+(p.x-previous.x)*fraction;
  const y=previous.y+(p.y-previous.y)*fraction;
  const z=previous.z+(p.z-previous.z)*fraction;
  return Math.hypot(Math.hypot(x-ring.x,z-ring.z),y-ring.y)<=ring.radius-.55;
}

function assistForest(p,input,weight,ring){
  const distance=ring?ring.z-p.z:0;
  p.assisted=false;
  if(ring&&p.vz>.7&&distance>0&&distance<11&&Math.abs(ring.x-p.x)<6&&Math.abs(ring.y-p.y)<5){
    if(!input.x)p.vx+=clamp((ring.x-p.x)*.8,-2.5,2.5)*weight;
    if(!input.y)p.vy+=clamp((ring.y-p.y)*.85,-3,3)*weight;
    p.assisted=true;
  }
  if(Math.hypot(p.vx,p.vz)<.5)return;
  const forwardZ=p.z+p.vz*.65, forwardX=p.x+p.vx*.65;
  if(!flightBlocked(forwardX,p.y,forwardZ))return;
  p.vx*=.55;p.vz*=.55;
  if(!input.x&&ring){
    const sideways=Math.max(-2,Math.min(2,ring.x-p.x));
    if(!flightBlocked(p.x+sideways,p.y,forwardZ))p.vx+=sideways*weight;
  }
  p.assisted=true;
}

export function advancePilot(p, input, dt, t, people=PEOPLE,traffic=[],waveAt=wave) {
  let course=forestCourse(p.pattern||1);
  if(p.courseNext&&t>=p.courseNext){
    p.course=(p.course||1)+1;p.courseNext=0;p.ring=0;
    const candidate=2+crypto.getRandomValues(new Uint32Array(1))[0]%15;
    p.pattern=candidate===p.pattern?2+(candidate-1)%15:candidate;
    course=forestCourse(p.pattern);
  }
  const ring=course[p.ring||0];
  let turnDelta=(input.yaw||0)*dt*1.6;
  if(input.yaw)p.turnRemaining=0;
  const turning=p.turnRemaining>0;
  if(turning){
    turnDelta=Math.min(p.turnRemaining,dt*1.6);
    p.turnRemaining-=turnDelta;
  }
  const len=Math.max(1,Math.hypot(input.x,input.z));
  const side=turning?0:input.x/len, forward=turning?0:input.z/len;
  p.yaw=((p.yaw||0)+turnDelta)%(2*Math.PI);
  const sin=Math.sin(p.yaw), cos=Math.cos(p.yaw);
  const weight=1-Math.exp(-4*dt);
  const ease=(current,target)=>(current||0)+(target-(current||0))*weight;
  p.pitch=ease(p.pitch,forward*.35);
  p.roll=ease(p.roll,-side*.35);
  const speed=input.boost?boostSpeed:7;
  p.vx=ease(p.vx,(side*cos+forward*sin)*speed);
  p.vz=ease(p.vz,(forward*cos-side*sin)*speed);
  p.vy=ease(p.vy,input.y*4);
  assistForest(p,input,weight,ring);
  // Ballonnen en meeuwen: de stuurhulp wijkt zelf uit, daarna gelden de hoogtegrenzen nog.
  p.dodging=avoidHazards(p,t,weight);
  if(p.dodging)p.assisted=true;
  const previous={x:p.x,y:p.y,z:p.z};
  const next=limitFlight(p.x+p.vx*dt,p.z+p.vz*dt,p.radios);
  p.x=next.x;p.z=next.z;p.radioLimit=next.limited;
  if(p.radioLimit)p.vx=p.vz=0;
  let requested=clamp(p.y+p.vy*dt,-4,COAST_CEILING);
  if(flightBlocked(p.x,requested,p.z)){
    if(!flightBlocked(p.x,previous.y,p.z)){
      requested=previous.y;p.vy=0;
    }else{
      p.x=previous.x;p.z=previous.z;p.vx=p.vz=0;
      if(flightBlocked(p.x,requested,p.z)){requested=previous.y;p.vy=0;}
    }
    p.assisted=true;
  }
  maintainClearance(p,requested,t,people,waveAt);
  p.trafficLimit=traffic.some(other=>{
    const distance=Math.hypot(p.x-other.x,p.z-other.z),before=Math.hypot(previous.x-other.x,previous.z-other.z);
    return Math.abs(p.y-other.y)<1.15&&distance<1.7&&(distance<before||Math.abs(previous.y-other.y)>=1.15);
  });
  if(p.trafficLimit){
    p.x=previous.x;p.z=previous.z;p.vx=p.vy=p.vz=0;
    if(!flightBlocked(p.x,previous.y,p.z))maintainClearance(p,previous.y,t,people,waveAt);
  }
  p.alertIn=p.intervening?0:clearanceForecast(p,t,people,waveAt);
  if(crossedRing(ring,previous,p)){
    p.ring=(p.ring||0)+1;
    if(p.ring===course.length)p.courseNext=t+3;
  }
}

export function rescuePhotoScore(p,target,aspect,t,waveAt=wave) {
  return cockpitScore(p,{x:target.x,y:personTop(target,t,waveAt)-.15,z:target.z},aspect,t,waveAt);
}
