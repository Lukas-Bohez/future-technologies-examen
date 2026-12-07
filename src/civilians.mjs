import {COAST_CEILING,SHORE_Z,coastHeight,landUnderDrone,limitFlight} from './coast.mjs';

const tau=2*Math.PI;
const dockRadius=12;
const climbSpeed=3.2;
const clearance=1.4;
const patrols=[
  [[-12,9],[-21,28],[-8,40],[5,26]], [[12,12],[23,28],[11,40],[27,48]], [[-22,43],[-12,50],[-18,58],[-33,50]],
  [[12,54],[19,65],[7,62],[-13,69]], [[-20,-9],[-28,-24],[-27,7],[-14,23]], [[21,1],[31,-14],[29,19],[15,34]],
];

export function autonomousDrones(count){
  return Array.from({length:count},(_,i)=>{
    const route=patrols[i%patrols.length];
    const flightLevel=Math.floor(i/patrols.length);
    const start=flightLevel%route.length, [x,z]=route[start];
    const cruiseY=9+(i%3)*1.5+flightLevel*3;
    return {i,route,waypointIndex:(start+1)%route.length,cruiseY,x,z,y:Math.max(cruiseY,landUnderDrone(x,z)+3),
      yaw:0,vx:0,vz:0,priority:false,task:'verkent de kust',
      home:{x:-18+i*4.25,z:SHORE_Z}};
  });
}

export function stepAutonomousDrone(drone,t,dt,traffic,emergencies,floor,ground,badWeather=false){
  const {i,route,home}=drone;
  const beforeX=drone.x,beforeZ=drone.z;
  const cycle=(t+i*6)%115;
  if(badWeather)drone.weatherReturn=true;
  const landed=Math.hypot(drone.x-home.x,drone.z-home.z)<.65&&drone.y<=ground(home.x,home.z)+.55;
  if(landed&&!badWeather)drone.weatherReturn=false;
  if(cycle>=79)drone.batteryReturn=true;
  else if(landed)drone.batteryReturn=false;
  const returning=drone.weatherReturn||drone.batteryReturn;
  const caseToWatch=i===0?emergencies[0]:undefined;
  drone.priority=Boolean(caseToWatch&&!returning);
  let waypoint=route[drone.waypointIndex];
  if(!returning&&!caseToWatch&&Math.hypot(waypoint[0]-drone.x,waypoint[1]-drone.z)<.65){
    drone.waypointIndex=(drone.waypointIndex+1)%route.length;
    waypoint=route[drone.waypointIndex];
  }
  const goal=returning?home:caseToWatch?{x:caseToWatch.x+3*Math.cos(t*.32),z:caseToWatch.z+3*Math.sin(t*.32)}:{x:waypoint[0],z:waypoint[1]};
  let dx=goal.x-drone.x,dz=goal.z-drone.z;
  const distance=Math.hypot(dx,dz);
  let speed=Math.min(5,distance*1.35);
  let directionX=dx/Math.max(.001,distance),directionZ=dz/Math.max(.001,distance);
  drone.task=drone.weatherReturn?'keert terug vanwege het weer':returning?'keert terug bij lage batterij':caseToWatch?'houdt een noodsignaal in beeld':'verkent een nieuwe sector';
  const rescue=drone.priority?undefined:traffic.find(other=>other!==drone&&other.priority&&Math.abs(drone.y-other.y)<3.8&&
    Math.min(Math.hypot(drone.x-other.x,drone.z-other.z),
      Math.hypot(drone.x-other.x-(other.vx||0)*1.3,drone.z-other.z-(other.vz||0)*1.3))<6.5);
  const threat=rescue||traffic.find(other=>other!==drone&&Math.abs(drone.y-other.y)<2.6&&
    Math.hypot(drone.x+directionX*2.7-other.x,drone.z+directionZ*2.7-other.z)<3.3);
  if(threat){
    dx=drone.x-threat.x;dz=drone.z-threat.z;
    const approaching=rescue?Math.hypot(rescue.vx||0,rescue.vz||0):0;
    if(approaching>.1){
      const sideX=-rescue.vz/approaching,sideZ=rescue.vx/approaching;
      const side=dx*sideX+dz*sideZ<0?-1:1;
      directionX=sideX*side;directionZ=sideZ*side;
    }else{
      const separation=Math.hypot(dx,dz);
      directionX=separation>.05?dx/separation:(i%2?1:-1);
      directionZ=separation>.05?dz/separation:0;
    }
    speed=rescue?4:2.2;
    drone.task=rescue?'maakt de reddingsroute vrij':'wijkt uit voor verkeer';
  }
  let desiredY=Math.max(drone.cruiseY,floor(drone.x,drone.z,t)+3);
  const landing=returning&&distance<.65&&!threat;
  if(landing){
    speed=0;
    desiredY=ground(home.x,home.z)+.5;
    drone.task=drone.y>desiredY+.15?(drone.weatherReturn?'landt vanwege het weer':'landt voor laden'):(badWeather?'wacht op vliegweer':'laadt op aan de kust');
  }else if(speed>.12){
    // Rem op basis van de klimtijd tot de vrije hoogte vóór het obstakel.
    for(const ahead of [.8,2.4,4.8,7.2]){
      if(ahead>Math.max(.8,distance)&&!threat)break;
      const top=floor(drone.x+directionX*ahead,drone.z+directionZ*ahead,t+ahead/5);
      const rise=top+clearance-drone.y;
      if(rise>0)speed=Math.min(speed,ahead/(.35+rise/climbSpeed));
      desiredY=Math.max(desiredY,top+3.5);
    }
    if(desiredY>drone.y+1&&drone.task==='verkent een nieuwe sector')drone.task='kiest meer hoogte vóór een obstakel';
  }
  const nextY=drone.y+Math.max(-2.6*dt,Math.min(climbSpeed*dt,Math.min(COAST_CEILING,desiredY)-drone.y));
  const px=drone.x+directionX*speed*dt,pz=drone.z+directionZ*speed*dt;
  const deckDistance=Math.hypot(px,pz);
  const outside=Math.max(1,dockRadius/Math.max(.001,deckDistance));
  const next=limitFlight(px*outside,pz*outside);
  const nearby=traffic.some(other=>other!==drone&&Math.abs(drone.y-other.y)<1.15&&
    Math.hypot(next.x-other.x,next.z-other.z)<1.7&&
    Math.hypot(next.x-other.x,next.z-other.z)<Math.hypot(drone.x-other.x,drone.z-other.z));
  if(!landing&&!nearby&&speed>0&&drone.y>=floor(next.x,next.z,t)+clearance){
    drone.x=next.x;drone.z=next.z;
  }
  const clearBelow=landing||nextY>=drone.y||nextY>=floor(drone.x,drone.z,t)+clearance;
  if(clearBelow&&!traffic.some(other=>other!==drone&&Math.hypot(drone.x-other.x,drone.z-other.z)<1.7&&
    Math.abs(nextY-other.y)<Math.min(1.15,Math.abs(drone.y-other.y))))drone.y=nextY;
  if(dt>0){drone.vx=(drone.x-beforeX)/dt;drone.vz=(drone.z-beforeZ)/dt;}
  if(speed>.12)drone.yaw=Math.atan2(directionX,directionZ);
}

export function beachVisitors(count=12){
  return Array.from({length:count},(_,i)=>({i,x:-25+i*4.25,z:41+(i%3)*2,yaw:0,balloon:i%3===0,task:'wandelt'}));
}

export function stepBeachVisitor(visitor,t,dt,neighbors,emergencies,rain=false){
  const {i,x,z}=visitor;
  const activity=(t+i*9)%42;
  const plays=i%3===0&&activity<25;
  const looksAtSea=!plays&&activity>29;
  const direction=Math.cos((t+i*3)/18)>0?1:-1;
  let dx=direction*(plays?.45:looksAtSea?.18:1),dz=((looksAtSea?40:43)+(i%3)*1.5-z)*.26;
  visitor.balloon=plays&&!rain;
  visitor.task=visitor.balloon?'speelt met een ballon':looksAtSea?'kijkt naar de zee':'wandelt langs het strand';
  const hazard=emergencies.find(p=>Math.hypot(p.x-x,p.z-z)<5.5);
  const neighbor=neighbors.find(p=>p!==visitor&&Math.abs(z-p.z)<1.55&&Math.abs(x-p.x)<1.8&&direction*(p.x-x)>0);
  if(rain){
    dx=0;dz=Math.min(1.3,(48-z)*.6);
    visitor.task=z>47.5?'wacht aan de rand van de duinen':'loopt naar de duinen';
  }
  if(hazard){
    dx=(x-hazard.x)*.35;dz=(z-hazard.z)*.35;
    visitor.balloon=false;
    visitor.task='maakt ruimte rond het incident';
  }else if(neighbor&&!rain){
    dx*=.35;dz=z<neighbor.z?-.85:.85;
    visitor.task='loopt om andere bezoekers heen';
  }
  const nextX=Math.max(-33,Math.min(33,x+dx*dt)),nextZ=Math.max(SHORE_Z+2,Math.min(SHORE_Z+10,z+dz*dt));
  if(!neighbors.some(other=>other!==visitor&&Math.hypot(nextX-other.x,nextZ-other.z)<.67&&
    Math.hypot(nextX-other.x,nextZ-other.z)<Math.hypot(x-other.x,z-other.z))){
    visitor.x=nextX;visitor.z=nextZ;
  }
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
  const balloon=B.MeshBuilder.CreateBox('Ballon',{width:.37,height:.5,depth:.37},scene);
  const string=B.MeshBuilder.CreateBox('Ballonkoord',{width:.035,height:.52,depth:.035},scene);
  balloon.rotation.z=.14;
  string.position.y=-.49;
  const balloons=B.Mesh.MergeMeshes([balloon,string],true);
  const balloonMaterial=new B.StandardMaterial('Ballonkleuren',scene);
  balloonMaterial.diffuseColor=B.Color3.White();
  balloonMaterial.emissiveColor=B.Color3.FromHexString('#4c2221');
  balloons.material=balloonMaterial;
  balloons.alwaysSelectAsActiveMesh=true;
  balloons.isPickable=false;
  const balloonMatrix=new Float32Array(routes.length*16),balloonColors=new Float32Array(routes.length*4);
  const balloonPalette=[[.95,.36,.25,1],[.96,.79,.34,1],[.39,.65,.95,1],[.76,.46,.91,1]];
  for(let i=0;i<routes.length;i++)balloonColors.set(balloonPalette[i%balloonPalette.length],i*4);
  balloons.thinInstanceSetBuffer('matrix',balloonMatrix,16,false);
  balloons.thinInstanceSetBuffer('color',balloonColors,4,true);
  function update(t=0){
    for(let i=0;i<routes.length;i++){
      const {x,z,yaw}=routes[i], m=i*16;
      matrix[m]=matrix[m+10]=Math.cos(yaw)*.94;
      matrix[m+5]=1.16;
      matrix[m+2]=-Math.sin(yaw)*.94;
      matrix[m+8]=-matrix[m+2];
      matrix[m+12]=x;matrix[m+13]=coastHeight(x,z);matrix[m+14]=z;matrix[m+15]=1;
      const visible=routes[i].balloon?1:0,sway=Math.sin(t*2.5+i);
      balloonMatrix[m]=balloonMatrix[m+5]=balloonMatrix[m+10]=visible;
      balloonMatrix[m+12]=x+.42+sway*.17;balloonMatrix[m+13]=matrix[m+13]+2.1+sway*.15;
      balloonMatrix[m+14]=z;balloonMatrix[m+15]=1;
    }
    people.thinInstanceBufferUpdated('matrix');
    balloons.thinInstanceBufferUpdated('matrix');
  }
  update();
  return {update,dispose:()=>{people.dispose(false,true);balloons.dispose(false,true);}};
}
