import {coastHeight,FLIGHT_SOLIDS} from './coast.mjs';
import {moonBlocked} from './moon.mjs';

export const COCKPIT_FOV=.94;
export const COCKPIT_FAR=160;
export const PHOTO_RANGE=18;

export function cockpitPose(p){
  const yaw=p.yaw||0,pitch=-.19-(p.pitch||0);
  const sin=Math.sin(yaw),cos=Math.cos(yaw),tilt=Math.sin(pitch),level=Math.cos(pitch);
  return {x:p.x+.19*sin,y:p.y+.065,z:p.z+.19*cos,
    fx:sin*level,fy:tilt,fz:cos*level,rx:cos,rz:-sin,ux:-sin*tilt,uy:level,uz:-cos*tilt};
}

export function cockpitScore(p,target,aspect,t,waveAt){
  const eye=cockpitPose(p);
  const dx=target.x-eye.x,dy=target.y-eye.y,dz=target.z-eye.z;
  const distance=Math.hypot(dx,dy,dz);
  if(distance>PHOTO_RANGE)return Infinity;
  const depth=dx*eye.fx+dy*eye.fy+dz*eye.fz;
  if(depth<=.2||depth>COCKPIT_FAR)return Infinity;
  const edge=depth*Math.tan(COCKPIT_FOV/2);
  const horizontal=(dx*eye.rx+dz*eye.rz)/(edge*aspect);
  const vertical=(dx*eye.ux+dy*eye.uy+dz*eye.uz)/edge;
  if(Math.abs(horizontal)>1||Math.abs(vertical)>1)return Infinity;
  for(let offset=.45;offset<distance-.3;offset+=.45){
    const fraction=offset/distance;
    const x=eye.x+dx*fraction,y=eye.y+dy*fraction,z=eye.z+dz*fraction;
    if(p.realm==='maan'){
      if(moonBlocked(x,y,z))return Infinity;
      continue;
    }
    const ground=coastHeight(x,z);
    if(y<=(Number.isFinite(ground)?ground:waveAt(x,z,t)))return Infinity;
    if(z>35&&FLIGHT_SOLIDS.some(s=>Math.abs(x-s.x)<=s.hx&&Math.abs(z-s.z)<=s.hz&&y>=s.bottom&&y<=s.top))return Infinity;
  }
  return Math.hypot(horizontal,vertical);
}
