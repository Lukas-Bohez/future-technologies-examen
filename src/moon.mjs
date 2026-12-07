import {arenaCollision,arenaLanding,dodgeArena} from './moon-arena.mjs';

export const MOON_OFFSET=2048;
export const EARTH_GATE={x:0,y:5,z:32};
export const MOON_GATE={x:0,y:3.6,z:-25};
export const MOON_RANGE=68;
export const TUBE={halfWidth:7,start:6,end:50,roofStart:20,roofEnd:40,depth:6,roofBottom:-.8};
export const BRANCH={start:26,end:34,edge:24,shaft:19};
const ceiling=32;

export function nearMoonGate(p){
  const gate=p.realm==='maan'?MOON_GATE:EARTH_GATE;
  return Math.hypot(p.x-gate.x,p.z-gate.z)<4.5&&Math.abs(p.y-gate.y)<2.5;
}

export function crossMoonGate(p){
  const toMoon=p.realm!=='maan';
  const gate=toMoon?MOON_GATE:EARTH_GATE;
  Object.assign(p,{...gate,realm:toMoon?'maan':'',gap:gate.y,yaw:toMoon?0:Math.PI,
    vx:0,vy:0,vz:0,pitch:0,roll:0,alertIn:0,warning:false,intervening:false,assisted:false,
    radioLimit:false,trafficLimit:false,dodging:'',turnRemaining:0,arenaAlertUntil:0});
  const history=p.trainingHistory??={};
  if(p.training?.Kind)history[p.training.Kind]=p.training;
  const Kind=toMoon?'grot':'bos';
  p.training=history[Kind]??{Kind,Passed:0,Complete:false};
}

function inBranch(x,z){
  return x>=0&&x<BRANCH.edge-.85&&z>=BRANCH.start+.85&&z<BRANCH.end-.85;
}

function inTube(x,z){
  return (Math.abs(x)<TUBE.halfWidth-.85&&z>=TUBE.start&&z<TUBE.end)||inBranch(x,z);
}

function hasRoof(x,z){
  return z>=TUBE.roofStart&&z<TUBE.roofEnd&&(!inBranch(x,z)||x<BRANCH.shaft+.85);
}

export function tubeFloor(z){
  const step=Math.floor((z-TUBE.start)/2)*2+TUBE.start;
  return -Math.min(TUBE.depth,Math.max(0,step-TUBE.start),Math.max(0,TUBE.end-2-step));
}

export function moonFloor(x,y,z){
  return inTube(x,z)&&(!hasRoof(x,z)||y<.55)?tubeFloor(z):0;
}

export function moonBlocked(x,y,z){
  if(y<moonFloor(x,y,z)+.45)return true;
  return inTube(x,z)&&hasRoof(x,z)&&y<.55&&y>TUBE.roofBottom-.5;
}

export function advanceMoon(p,input,dt,landing=false,time=0){
  if(dt<=0)return false;
  let turn=(input.yaw||0)*1.6*dt;
  if(input.yaw)p.turnRemaining=0;
  const turning=!landing&&p.turnRemaining>0;
  if(turning){turn=Math.min(p.turnRemaining,1.6*dt);p.turnRemaining-=turn;}
  p.yaw=((p.yaw||0)+turn)%(2*Math.PI);
  const norm=Math.max(1,Math.hypot(input.x,input.z));
  const side=turning?0:input.x/norm,forward=turning?0:input.z/norm;
  const weight=1-Math.exp(-2.2*dt);
  const speed=input.boost?16:7;
  const sin=Math.sin(p.yaw),cos=Math.cos(p.yaw);
  const clearArena=landing?arenaLanding(p.x,p.y,p.z):null;
  p.vx+=(speed*(side*cos+forward*sin)-p.vx)*weight;
  p.vz+=((clearArena?.z??speed*(forward*cos-side*sin))-p.vz)*weight;
  p.vy+=((clearArena?.y??(landing?-1:input.y*3.6))-p.vy)*weight;
  p.pitch+=(forward*.15-p.pitch)*weight;
  p.roll+=(-side*.15-p.roll)*weight;
  p.alertIn=landing?0:dodgeArena(p,time);
  if(landing)p.arenaAlertUntil=0;
  else if(p.alertIn)p.arenaAlertUntil=time+1.15;
  p.dodging=time<p.arenaAlertUntil?'arena':'';
  let x=p.x+p.vx*dt,z=p.z+p.vz*dt;
  p.radioLimit=Math.hypot(x,z)>MOON_RANGE;
  if(p.radioLimit||moonBlocked(x,p.y,z)||arenaCollision(x,p.y+p.vy*dt,z,time+dt)){
    x=p.x;z=p.z;p.vx=p.vz=0;
  }
  const floor=moonFloor(x,p.y,z);
  const minimum=landing?.55:1;
  let y=Math.max(floor+minimum,Math.min(ceiling,p.y+p.vy*dt));
  p.intervening=y>p.y+p.vy*dt;
  if(moonBlocked(x,y,z)||(y<p.y&&arenaCollision(x,y,z,time+dt))){y=p.y;p.vy=0;p.intervening=true;}
  if(p.intervening&&p.vy<0)p.vy=0;
  Object.assign(p,{x,y,z,gap:y-floor,warning:y-floor<1.6});
  return landing&&!clearArena&&y===floor+minimum;
}
