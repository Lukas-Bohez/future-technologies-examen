import {cockpitScore} from './sea-camera.mjs';
import {coastHeight} from './coast.mjs';

const startX=-26, endX=26, patrolZ=44, patrolY=10;
const scanTime=.35;

export function startScoutSearch(site){
  return {Site:site.sector,X:site.x,Y:coastHeight(site.x,site.z)+.5,Z:site.z,
    ScoutX:startX,Scouting:true,Hint:'',Found:false,visibleFor:0};
}

export function scoutPose(x,returning){
  const y=returning?Math.min(patrolY,coastHeight(startX,patrolZ)+.35+x-startX):patrolY;
  return {x,y,z:patrolZ,yaw:returning?-Math.PI/2:Math.PI/2,pitch:.55};
}

export function advanceScoutSearch(search,dt,t,returning,waveAt){
  if(!search.Scouting)return;
  if(returning){
    search.ScoutX=Math.max(startX,search.ScoutX-dt*4);
    search.visibleFor=0;
    return;
  }
  search.ScoutX=Math.min(endX,search.ScoutX+dt*4);
  if(!search.Hint){
    const target={x:search.X,y:search.Y,z:search.Z};
    const visible=Number.isFinite(cockpitScore(scoutPose(search.ScoutX,false),target,16/9,t,waveAt));
    search.visibleFor=visible?search.visibleFor+dt:0;
    if(search.visibleFor>=scanTime)search.Hint=search.Site;
  }
  if(search.ScoutX===endX)search.Scouting=false;
}
