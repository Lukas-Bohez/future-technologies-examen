import {SHORE_Z,coastHeight,limitFlight} from './coast.mjs';

const tau=2*Math.PI;
const dockRadius=12;
const patrols=[
  [[-12,9],[-21,28],[-8,40]], [[12,12],[23,28],[11,40]], [[-22,43],[-12,50],[-18,58]],
  [[12,54],[19,65],[7,62]], [[-20,-9],[-27,7],[-14,23]], [[21,1],[29,19],[15,34]],
];

export function autonomousDrones(count){
  return Array.from({length:count},(_,i)=>{
    const route=patrols[i%patrols.length], [x,z]=route[0];
    return {i,route,x,z,y:9+Math.floor(i/patrols.length)*3,yaw:0,task:'patrouille',
      home:{x:-29+i*5,z:41}};
  });
}

export function stepAutonomousDrone(drone,t,dt,traffic,emergencies,floor,ground){
  const {i,route,home}=drone;
  const cycle=(t+i*6)%115;
  const returning=cycle>=79;
  const caseToWatch=i===0?emergencies[0]:undefined;
  const waypoint=route[Math.floor((t+i*4)/16)%route.length];
  const goal=returning?home:caseToWatch?{x:caseToWatch.x+3*Math.cos(t*.32),z:caseToWatch.z+3*Math.sin(t*.32)}:{x:waypoint[0],z:waypoint[1]};
  let dx=goal.x-drone.x,dz=goal.z-drone.z;
  const distance=Math.hypot(dx,dz);
  let speed=Math.min(5,distance*1.35);
  let directionX=dx/Math.max(.001,distance),directionZ=dz/Math.max(.001,distance);
  drone.task=returning?'keert terug bij lage batterij':caseToWatch?'houdt een noodsignaal in beeld':'volgt zijn patrouille';
  const threat=traffic.find(other=>other!==drone&&Math.abs(drone.y-other.y)<2.6&&
    Math.hypot(drone.x+directionX*2.7-other.x,drone.z+directionZ*2.7-other.z)<3.3);
  if(threat){
    dx=drone.x-threat.x;dz=drone.z-threat.z;
    const separation=Math.hypot(dx,dz);
    directionX=separation>.05?dx/separation:(i%2?1:-1);
    directionZ=separation>.05?dz/separation:0;
    speed=2.2;
    drone.task='wijkt uit voor verkeer';
  }
  const px=drone.x+directionX*speed*dt,pz=drone.z+directionZ*speed*dt;
  const deckDistance=Math.hypot(px,pz);
  const outside=Math.max(1,dockRadius/Math.max(.001,deckDistance));
  const next=limitFlight(px*outside,pz*outside);
  const nearby=traffic.some(other=>other!==drone&&Math.abs(drone.y-other.y)<1.15&&
    Math.hypot(next.x-other.x,next.z-other.z)<1.7&&
    Math.hypot(next.x-other.x,next.z-other.z)<Math.hypot(drone.x-other.x,drone.z-other.z));
  if(!nearby){drone.x=next.x;drone.z=next.z;}
  let desiredY=Math.max(8+(i%3)*1.5,floor(drone.x,drone.z,t)+3,
    floor(drone.x+directionX*speed*.8,drone.z+directionZ*speed*.8,t+.8)+3.5);
  if(returning&&distance<.65&&!threat){
    desiredY=ground(home.x,home.z)+.5;
    drone.task=drone.y>desiredY+.15?'landt voor laden':'laadt op aan de kust';
  }else if(desiredY>drone.y+1&&drone.task==='volgt zijn patrouille'){
    drone.task='kiest meer hoogte vóór een obstakel';
  }
  const altitude=drone.y+Math.max(-2.6*dt,Math.min(3.2*dt,desiredY-drone.y));
  if(!traffic.some(other=>other!==drone&&Math.hypot(drone.x-other.x,drone.z-other.z)<1.7&&
    Math.abs(altitude-other.y)<Math.min(1.15,Math.abs(drone.y-other.y))))drone.y=altitude;
  if(!returning||distance>=.65)drone.y=Math.max(drone.y,floor(drone.x,drone.z,t)+1.4);
  if(speed>.12)drone.yaw=Math.atan2(directionX,directionZ);
}

export function beachVisitors(count=12){
  return Array.from({length:count},(_,i)=>({i,x:-25+i*4.25,z:41+(i%3)*2,yaw:0,task:'wandelt'}));
}

export function stepBeachVisitor(visitor,t,dt,neighbors,emergencies){
  const {i,x,z}=visitor;
  const direction=Math.cos((t+i*3)/18)>.0?1:-1;
  let dx=direction,dz=(42+(i%3)*2-z)*.25;
  visitor.task='wandelt';
  const hazard=emergencies.find(p=>Math.hypot(p.x-x,p.z-z)<5.5);
  const neighbor=neighbors.find(p=>p!==visitor&&Math.abs(z-p.z)<1.55&&Math.abs(x-p.x)<1.8&&direction*(p.x-x)>0);
  if(hazard){
    dx=(x-hazard.x)*.35;dz=(z-hazard.z)*.35;
    visitor.task='maakt ruimte rond het incident';
  }else if(neighbor){
    dx*=.35;dz=z<neighbor.z?-.85:.85;
    visitor.task='loopt om andere bezoekers heen';
  }
  visitor.x=Math.max(-33,Math.min(33,x+dx*dt));
  visitor.z=Math.max(SHORE_Z+2,Math.min(SHORE_Z+10,z+dz*dt));
  visitor.yaw=Math.atan2(dx,dz);
}

export function civilianRoutes(count) {
  const columns=Math.ceil(Math.sqrt(.65*count));
  const rows=Math.ceil(count/columns);
  const width=72/columns, depth=106/rows;
  return Array.from({length:count},(_,i)=>({
    x:-36+(i%columns+.5)*width,
    z:-34+(Math.floor(i/columns)+.5)*depth,
    radius:Math.min(1.7,width*.21,depth*.21),
    phase:(i*.61803398875%1)*tau,
    speed:.18+(i%7)*.013,
    height:9+(i%5)*2,
    coastX:-36+((i%columns+.5)/columns)*72,
    coastZ:SHORE_Z+2+((Math.floor(i/columns)%rows+.5)/rows)*32,
  }));
}

export function civilianFlight(route,t,pilots,wave,result) {
  // De piloot blijft af en toe op één punt om het strand of de kust te filmen.
  const period=t+route.phase;
  const patrolTime=period-Math.floor(period/9)*2-Math.max(0,period%9-7);
  const heading=route.phase+route.speed*patrolTime;
  let x=route.x+Math.cos(heading)*route.radius;
  let z=route.z+Math.sin(heading)*route.radius;
  const distance=Math.hypot(x,z);
  if(distance<dockRadius){
    const scale=dockRadius/Math.max(distance,.001);
    x=distance<.001?dockRadius:x*scale;
    z*=scale;
  }
  // Boven zee volgen ze de golven. Boven het bos gebruiken ze een hogere route.
  let y=route.height+Math.max(0,wave(x,z,t));
  if(z>SHORE_Z-3)y=Math.max(y,13+route.height*.3);
  if(x < -24 && z>SHORE_Z-3 && z<48)y=Math.max(y,23);
  for(const pilot of pilots){
    const dx=x-pilot.x, dz=z-pilot.z;
    if(dx*dx+dz*dz<25&&Math.abs(y-pilot.y)<3)y=Math.min(26,Math.max(y,pilot.y+3));
  }
  result.x=x;result.y=y;result.z=z;result.yaw=-heading;
}

export function buildVisitors(B,scene,routes) {
  const body=B.MeshBuilder.CreateBox('Strandbezoeker',{width:.42,height:1.04,depth:.34},scene);
  const head=B.MeshBuilder.CreateBox('Hoofd bezoeker',{size:.32},scene);
  body.position.y=.57;
  head.position.y=1.23;
  const people=B.Mesh.MergeMeshes([body,head],true);
  const material=new B.StandardMaterial('Vrijetijdskledij',scene);
  material.diffuseColor=B.Color3.White();
  material.specularColor=B.Color3.Black();
  people.material=material;
  people.alwaysSelectAsActiveMesh=true;
  people.isPickable=false;
  const matrix=new Float32Array(routes.length*16), colors=new Float32Array(routes.length*4);
  const palette=[[.42,.51,.73,1],[.77,.57,.34,1],[.25,.62,.56,1],[.79,.72,.56,1]];
  for(let i=0;i<routes.length;i++)colors.set(palette[i%palette.length],i*4);
  people.thinInstanceSetBuffer('matrix',matrix,16,false);
  people.thinInstanceSetBuffer('color',colors,4,true);
  function update(){
    for(let i=0;i<routes.length;i++){
      const {x,z,yaw}=routes[i], m=i*16;
      matrix[m]=matrix[m+10]=Math.cos(yaw)*.94;
      matrix[m+5]=1.16;
      matrix[m+2]=-Math.sin(yaw)*.94;
      matrix[m+8]=-matrix[m+2];
      matrix[m+12]=x;matrix[m+13]=coastHeight(x,z);matrix[m+14]=z;matrix[m+15]=1;
    }
    people.thinInstanceBufferUpdated('matrix');
  }
  update();
  return {update,dispose:()=>people.dispose(false,true)};
}
