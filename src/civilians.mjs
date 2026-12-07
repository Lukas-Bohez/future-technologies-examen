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

// Strandbezoekers. Elk heeft een handdoek, een eigen karakter (nieuwsgierigheid, energie,
// tempo) en een dagritme: rusten, wandelen langs de waterlijn, naar zee kijken of met een
// ballon spelen. Vrienden wandelen samen. Wat er gebeurt gaat voor: ruimte maken rond een
// incident, de hulpdiensten bellen, wijzen naar een zwemmer in nood, opzij stappen voor een
// lage drone en schuilen bij regen. Onderweg kijken ze vooruit, wijken rechts uit zoals
// voetgangers doen en lopen niet over andermans handdoek.
export const BEACH=Object.freeze({minX:-20,maxX:34,minZ:SHORE_Z+.9,maxZ:SHORE_Z+12.8,waterZ:SHORE_Z+1.6,dunesZ:SHORE_Z+11.8});
export const INCIDENT_CLEAR=7;
const PERSONAL=.8, DRONE_CLEAR=4.5, LOW_DRONE=4.5, ACCEL=3, TURN=6, WATCH_RANGE=40;
const ACTIVITIES=Object.freeze({
  rust:{min:20,max:45},
  wandel:{min:60,max:90},
  zee:{min:8,max:18},
  ballon:{min:14,max:26},
});

/** Vast getal in [0,1) per bezoeker en sleutel: elk scherm kiest hetzelfde. */
function chance(i,k){
  let h=Math.imul(i+1,0x9e3779b1)^Math.imul(k+11,0x85ebca6b);
  h^=h>>>15;h=Math.imul(h,0xc2b2ae35);h^=h>>>13;
  return (h>>>0)/4294967296;
}
const clampBeach=p=>{
  p.x=Math.max(BEACH.minX,Math.min(BEACH.maxX,p.x));
  p.z=Math.max(BEACH.minZ,Math.min(BEACH.maxZ,p.z));
  return p;
};
const groundOf=(x,z)=>{const h=coastHeight(x,z);return Number.isFinite(h)?Math.max(0,h):0;};
const wrap=a=>Math.atan2(Math.sin(a),Math.cos(a));
const clear=(p,emergencies)=>emergencies.every(e=>Math.hypot(p.x-e.x,p.z-e.z)>=INCIDENT_CLEAR);

/** Schuif een doelplek buiten de vrije zone rond elk incident en houd ze op het strand. */
function keepClear(goal,emergencies){
  for(const e of emergencies){
    const dx=goal.x-e.x,dz=goal.z-e.z,d=Math.hypot(dx,dz);
    if(d>=INCIDENT_CLEAR)continue;
    if(d<1e-3){goal.x=e.x+INCIDENT_CLEAR;continue;}
    goal.x=e.x+dx*INCIDENT_CLEAR/d;goal.z=e.z+dz*INCIDENT_CLEAR/d;
  }
  clampBeach(goal);
  // Tegen de rand van het strand geduwd en toch te dichtbij: ga langs de waterlijn opzij.
  for(const e of emergencies){
    if(Math.hypot(goal.x-e.x,goal.z-e.z)>=INCIDENT_CLEAR-.3)continue;
    const side=goal.x>=e.x?1:-1;
    const x=e.x+side*INCIDENT_CLEAR;
    goal.x=x<BEACH.minX||x>BEACH.maxX?e.x-side*INCIDENT_CLEAR:x;
    clampBeach(goal);
  }
  return goal;
}

/** keepClear, en daarbovenop DRONE_CLEAR afstand tot elke drone die laag boven het strand hangt. */
function avoidZones(goal,emergencies,drones){
  for(const d of drones){
    const dx=goal.x-d.x,dz=goal.z-d.z;
    if(!(Math.abs(dx)<DRONE_CLEAR&&Math.abs(dz)<DRONE_CLEAR))continue;
    if(!(d.y-groundOf(d.x,d.z)<LOW_DRONE))continue;
    const dist=Math.hypot(dx,dz);
    if(dist>=DRONE_CLEAR)continue;
    if(dist<1e-3){goal.z=d.z+DRONE_CLEAR;continue;}
    goal.x=d.x+dx*DRONE_CLEAR/dist;goal.z=d.z+dz*DRONE_CLEAR/dist;
  }
  return keepClear(goal,emergencies);
}

export function beachVisitors(count=12){
  const groups=Math.ceil(count/2), width=(BEACH.maxX-BEACH.minX-6)/groups;
  return Array.from({length:count},(_,i)=>{
    const g=Math.floor(i/2), side=i%2?1:-1;
    const spot={x:BEACH.minX+3+(g+.5)*width+side*.75,z:SHORE_Z+4.5+chance(g,1)*3.5,yaw:Math.PI+(chance(g,2)-.5)*.6};
    return {i,x:spot.x,z:spot.z,y:groundOf(spot.x,spot.z),yaw:spot.yaw,vx:0,vz:0,spot,
      buddy:(i^1)<count?(i^1):-1,owner:i%3===0,balloon:false,
      curiosity:.25+.75*chance(i,3),energy:.35+.65*chance(i,4),pace:1.05+.35*chance(i,5),tired:chance(i,6)*.6,
      activity:'',leg:0,until:-Infinity,plan:0,goal:{x:spot.x,z:spot.z},
      look:null,lookUp:0,pose:'staat',stride:0,speed:0,task:'wandelt langs het strand'};
  });
}

function chooseActivity(v,t,emergencies){
  v.plan++;
  const r=k=>chance(v.i*977+v.plan,k);
  const spotFree=clear(v.spot,emergencies);
  const scores=[
    ['rust',spotFree?v.tired*1.4+.1:-1,r(1)],
    ['wandel',v.energy*(1-v.tired)+.1,r(2)],
    ['zee',.35+.3*v.curiosity,r(3)],
    ['ballon',v.owner&&spotFree?.75*(1-v.tired*.5):-1,r(4)],
  ];
  let best='zee',score=-Infinity;
  for(const [name,base,noise] of scores){
    if(base<0)continue;
    const s=base+noise*.45;
    if(s>score){score=s;best=name;}
  }
  if(v.plan===1&&v.owner&&spotFree)best='ballon';
  const a=ACTIVITIES[best];
  v.activity=best;v.leg=0;
  v.until=t+a.min+(a.max-a.min)*r(5);
  if(best==='rust')v.goal={x:v.spot.x,z:v.spot.z};
  else if(best==='zee')v.goal={x:v.spot.x+(r(6)-.5)*6,z:BEACH.waterZ+r(7)*.8};
  else if(best==='ballon')v.goal={x:v.spot.x,z:v.spot.z-1.3};
  else{
    let dir=r(8)<.5?-1:1;
    const reach=8+r(9)*14;
    if(v.x+dir*reach<BEACH.minX+1||v.x+dir*reach>BEACH.maxX-1)dir=-dir;
    v.goal={x:v.x+dir*reach,z:BEACH.waterZ+.4+r(10)*1.2};
  }
  keepClear(v.goal,emergencies);
}

/**
 * Eén stap voor één bezoeker. neighbors: alle bezoekers. emergencies: mensen in nood
 * ({x,z,kind}). drones: posities {x,y,z} van drones in de buurt (mag leeg zijn).
 */
export function stepBeachVisitor(v,t,dt,neighbors,emergencies,rain=false,drones=[]){
  if(v.until-t>120)v.until=-Infinity; // klok teruggezet: kies opnieuw
  let goal=null,pace=v.pace,task='',pose='',look=null,urgent=false;

  // 1. Een incident vlakbij: ruimte maken voor de redding.
  let near=null,nearD=Infinity;
  for(const e of emergencies){
    const d=Math.hypot(v.x-e.x,v.z-e.z);
    if(d<nearD){near=e;nearD=d;}
  }
  if(near&&nearD<INCIDENT_CLEAR-.5){
    const s=INCIDENT_CLEAR/Math.max(nearD,.001);
    goal=keepClear(nearD<.001?{x:near.x-INCIDENT_CLEAR,z:v.z}:{x:near.x+(v.x-near.x)*s,z:near.z+(v.z-near.z)*s},emergencies);
    pace=v.pace*1.6;task='maakt ruimte rond het incident';look=near;urgent=true;
  }

  // 2. Een lage drone recht boven of vlak naast je: opzij stappen. Hogerop: even kijken.
  if(!urgent){
    for(const d of drones){
      const dx=v.x-d.x,dz=v.z-d.z;
      if(!(Math.abs(dx)<9&&Math.abs(dz)<9))continue;
      const above=d.y-groundOf(d.x,d.z);
      if(!(above<8))continue;
      const dist=Math.hypot(dx,dz);
      if(dist<3.2&&above<LOW_DRONE){
        const s=DRONE_CLEAR/Math.max(dist,.001);
        goal=keepClear(dist<.001?{x:v.x,z:v.z+DRONE_CLEAR}:{x:d.x+dx*s,z:d.z+dz*s},emergencies);
        pace=v.pace*1.5;task='stapt opzij voor een lage drone';look=d;urgent=true;
        break;
      }
      if(!look&&v.curiosity>.5)look=d;
    }
  }

  // 3. Regen: iedereen naar de rand van de duinen, elk bij zijn eigen stuk strand.
  if(!urgent&&rain){
    goal={x:v.spot.x,z:BEACH.dunesZ+(v.i%3)*.35};
    task=v.z>goal.z-.5?'wacht aan de rand van de duinen':'loopt naar de duinen';
    pace=v.pace*1.35;urgent=true;
    v.activity='';v.until=-Infinity;
  }

  // 4. Een incident verderop: de dichtstbijzijnde bezoeker belt, nieuwsgierigen gaan kijken.
  if(!urgent&&near&&nearD<WATCH_RANGE){
    let caller=v,best=nearD;
    for(const p of neighbors){
      const d=Math.hypot(p.x-near.x,p.z-near.z);
      if(d<best-1e-9){caller=p;best=d;}
    }
    const swimmer=near.kind==='zwemmer'||near.z<SHORE_Z;
    if(caller===v){
      goal={x:v.x,z:v.z};look=near;urgent=true;pose='belt';
      task=swimmer?'belt de hulpdiensten voor een zwemmer':'belt de hulpdiensten';
    }else if(v.curiosity>.6&&nearD<(swimmer?WATCH_RANGE:24)){
      const side=v.x>=near.x?1:-1;
      goal=keepClear({x:near.x+side*Math.min(5,Math.abs(v.x-near.x)),z:swimmer?BEACH.waterZ:v.z},emergencies);
      look=near;urgent=true;
      if(Math.hypot(goal.x-v.x,goal.z-v.z)<.6){
        pose=swimmer?'wijst':'staat';
        task=swimmer?'wijst naar de zwemmer in nood':'kijkt bezorgd naar het incident';
      }else task=swimmer?'loopt naar de waterlijn om te helpen zoeken':'gaat kijken wat er gebeurt';
    }
  }

  // 5. Dagritme, met een vriend die meewandelt als die op pad gaat.
  if(!urgent){
    const buddy=v.buddy>=0?neighbors.find(p=>p.i===v.buddy):undefined;
    const buddyWalks=buddy&&buddy.activity==='wandel'&&buddy.leg===0;
    if(buddyWalks&&(v.activity==='rust'||v.activity==='zee')&&v.energy>.45&&v.tired<.7)v.activity='samen';
    if(v.activity==='samen'&&!(buddy&&buddy.activity==='wandel'))v.until=-Infinity;
    if(t>=v.until||!v.activity)chooseActivity(v,t,emergencies);
    if(v.activity==='samen'){
      const h=Math.hypot(buddy.vx,buddy.vz)>.2?Math.atan2(buddy.vx,buddy.vz):buddy.yaw;
      goal=clampBeach({x:buddy.x+Math.cos(h)*.95,z:buddy.z-Math.sin(h)*.95});
      pace=v.pace*1.25;task='wandelt mee met een vriend';
    }else if(v.activity==='wandel'){
      if(Math.hypot(v.goal.x-v.x,v.goal.z-v.z)<.6){
        if(v.leg===0){v.leg=1;v.goal=keepClear({x:v.spot.x,z:v.spot.z},emergencies);}
        else v.until=t;
      }
      goal=v.goal;pace=v.pace*.8;
      task=v.leg?'wandelt terug naar de handdoek':'wandelt langs de waterlijn';
    }else if(v.activity==='rust'){
      goal=v.goal;
      const there=Math.hypot(v.spot.x-v.x,v.spot.z-v.z)<.35;
      task=there?'ligt op de handdoek':'loopt naar de handdoek';
      if(there&&v.speed<.2)pose='ligt';
    }else if(v.activity==='zee'){
      goal=v.goal;
      const there=Math.hypot(goal.x-v.x,goal.z-v.z)<.6;
      task=there?'kijkt naar de zee':'loopt naar de waterlijn';
      if(there&&!look)look={x:goal.x,z:SHORE_Z-25};
    }else{
      // Ballonspel: rustig heen en weer voor de handdoek, de ballon aan een touwtje.
      goal=clampBeach({x:v.spot.x+Math.cos(t*.45+v.i)*1.3,z:v.spot.z-1.3+Math.sin(t*.6+v.i)*.6});
      pace=v.pace*.6;task='speelt met een ballon';pose='speelt';
    }
    // Nooit terug naar een plek onder een lage drone of in de vrije zone rond een incident.
    const moved=avoidZones({x:goal.x,z:goal.z},emergencies,drones);
    if(Math.hypot(moved.x-goal.x,moved.z-goal.z)>.05){
      goal=moved;
      if(v.activity==='rust'){task='wacht tot de handdoek weer vrij is';pose='';}
    }
  }
  v.balloon=!urgent&&v.activity==='ballon';

  // Sturen: gewenste snelheid naar het doel, vooruitkijkend uitwijken, versnelling begrensd.
  goal||={x:v.x,z:v.z};
  const gx=goal.x-v.x,gz=goal.z-v.z,gd=Math.hypot(gx,gz);
  const want=gd<.08?0:Math.min(pace,gd*1.2);
  let wx=gd>1e-6?gx/gd*want:0,wz=gd>1e-6?gz/gd*want:0;
  for(const o of neighbors){
    if(o===v)continue;
    const rx=o.x-v.x,rz=o.z-v.z;
    if(Math.abs(rx)>4||Math.abs(rz)>4)continue;
    const space=PERSONAL+(o.pose==='ligt'?.75:0);
    const d=Math.hypot(rx,rz);
    if(d<space){
      const push=(space-d)/space*2.2/Math.max(d,.05);
      wx-=rx*push;wz-=rz*push;
      continue;
    }
    if(want<.05)continue;
    const rvx=(o.vx||0)-wx,rvz=(o.vz||0)-wz,rv2=rvx*rvx+rvz*rvz;
    if(rv2<1e-4)continue;
    const tc=-(rx*rvx+rz*rvz)/rv2;
    if(tc<=0||tc>2.5)continue;
    const cx=rx+rvx*tc,cz=rz+rvz*tc,miss=Math.hypot(cx,cz);
    if(miss>=space+.25)continue;
    let sx=-cx,sz=-cz,sl=Math.hypot(sx,sz);
    if(sl<.05){sx=wz/want;sz=-wx/want;sl=1;} // frontaal: rechts houden
    const urgency=(1-tc/2.5)*(space+.25-miss)/(space+.25);
    wx+=sx/sl*urgency*pace*1.2;wz+=sz/sl*urgency*pace*1.2;
  }
  // Een lage drone is iets om omheen te lopen: weg van het midden en rechts eromheen.
  for(const d of drones){
    const rx=d.x-v.x,rz=d.z-v.z;
    if(!(Math.abs(rx)<DRONE_CLEAR&&Math.abs(rz)<DRONE_CLEAR))continue;
    if(!(d.y-groundOf(d.x,d.z)<LOW_DRONE))continue;
    const dist=Math.hypot(rx,rz);
    if(dist>=DRONE_CLEAR||dist<1e-3)continue;
    const k=(DRONE_CLEAR-dist)/DRONE_CLEAR*pace*2.4/dist;
    wx-=rx*k;wz-=rz*k;
    if(rx*wx+rz*wz>0){wx+=rz*k*.6;wz-=rx*k*.6;}
  }
  const ws=Math.hypot(wx,wz),cap=pace*1.1;
  if(ws>cap){wx*=cap/ws;wz*=cap/ws;}
  let ddx=wx-v.vx,ddz=wz-v.vz;
  const dv=Math.hypot(ddx,ddz),maxDv=ACCEL*Math.max(0,dt);
  if(dv>maxDv){ddx*=maxDv/dv;ddz*=maxDv/dv;}
  v.vx+=ddx;v.vz+=ddz;
  const next=clampBeach({x:v.x+v.vx*dt,z:v.z+v.vz*dt});
  if(dt>0){v.vx=(next.x-v.x)/dt;v.vz=(next.z-v.z)/dt;}
  // Harde regel: nooit dichter dan 55 cm bij iemand anders komen.
  const bump=neighbors.some(o=>o!==v&&Math.hypot(next.x-o.x,next.z-o.z)<.55&&
    Math.hypot(next.x-o.x,next.z-o.z)<Math.hypot(v.x-o.x,v.z-o.z));
  if(bump){v.vx*=.3;v.vz*=.3;}
  else{v.x=next.x;v.z=next.z;}
  v.speed=Math.hypot(v.vx,v.vz);
  v.stride+=v.speed*Math.max(0,dt)*3.4;
  v.y=groundOf(v.x,v.z);

  // Kijkrichting: in de looprichting, anders naar wat de aandacht trekt.
  let aim=v.yaw;
  if(v.speed>.25)aim=Math.atan2(v.vx,v.vz);
  else if(look)aim=Math.atan2(look.x-v.x,look.z-v.z);
  else if(pose==='ligt')aim=v.spot.yaw;
  const turn=wrap(aim-v.yaw),maxTurn=TURN*Math.max(0,dt);
  v.yaw=wrap(v.yaw+Math.max(-maxTurn,Math.min(maxTurn,turn)));
  const lookUp=look&&Number.isFinite(look.y)?Math.atan2(look.y-v.y-1.5,Math.hypot(look.x-v.x,look.z-v.z)):0;
  v.lookUp+=(Math.max(0,Math.min(1.1,lookUp))-v.lookUp)*Math.min(1,dt*4);
  v.look=look;
  v.pose=pose||(v.speed>.25?'loopt':'staat');
  v.task=v.pose==='staat'&&!urgent&&look&&lookUp>.35?'kijkt naar een drone':task;
  v.tired=Math.max(0,Math.min(1,v.tired+(v.pose==='ligt'?-.025:v.speed>.25?.012:.002)*Math.max(0,dt)));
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

// Strandbezoekers in beeld: romp, hoofd, armen en benen apart, zodat ze echt lopen,
// liggen, bellen, wijzen en omhoog kijken. Elk heeft een eigen handdoek.
export function buildVisitors(B,scene,routes) {
  const n=routes.length;
  const box=(name,w,h,d,x,y,z)=>{
    const b=B.MeshBuilder.CreateBox(name,{width:w,height:h,depth:d},scene);
    b.position.set(x,y,z);
    return b;
  };
  const meshes=[];
  const part=(name,boxes,colors)=>{
    const mesh=B.Mesh.MergeMeshes(boxes,true);
    mesh.name=name;
    const material=new B.StandardMaterial(name,scene);
    material.diffuseColor=B.Color3.White();
    material.specularColor=B.Color3.Black();
    mesh.material=material;
    mesh.alwaysSelectAsActiveMesh=true;
    mesh.isPickable=false;
    const matrix=new Float32Array(n*16), color=new Float32Array(n*4);
    for(let i=0;i<n;i++)color.set(colors[i%colors.length],i*4);
    mesh.thinInstanceSetBuffer('matrix',matrix,16,false);
    mesh.thinInstanceSetBuffer('color',color,4,true);
    meshes.push(mesh);
    return {mesh,matrix};
  };
  const shirts=[[.42,.51,.73,1],[.86,.4,.32,1],[.25,.62,.56,1],[.95,.85,.55,1],[.6,.45,.75,1],[.95,.95,.92,1]];
  const shorts=[[.2,.27,.42,1],[.55,.45,.32,1],[.3,.3,.33,1],[.2,.45,.6,1]];
  const skin=[[.93,.76,.62,1],[.78,.57,.42,1],[.55,.38,.27,1],[.96,.82,.7,1],[.68,.49,.35,1]];
  const hairColors=[[.24,.15,.13,1],[.14,.11,.14,1],[.36,.24,.14,1],[.62,.45,.26,1]];
  const towelColors=[[.95,.4,.36,1],[.3,.62,.86,1],[.98,.82,.3,1],[.45,.78,.55,1],[.86,.5,.8,1],[.98,.6,.3,1]];
  // Oorsprong van elk lichaamsdeel ligt in zijn scharnier: heup, schouder of nek.
  const torso=part('Strandbezoeker',[box('Romp',.42,.6,.26,0,.86,0),box('Schouders',.47,.15,.29,0,1.08,0)],shirts);
  const shirtDetail=part('Kledingband',[box('Band',.37,.074,.025,0,.86,.143)],[[.87,.91,.92,1],[.61,.76,.77,1],[.93,.75,.49,1]]);
  const head=part('Hoofd bezoeker',[box('Hoofd',.3,.32,.3,0,.18,0)],skin);
  const hair=part('Haar bezoeker',[box('Bovenhaar',.315,.09,.31,0,.342,-.011),box('Achterhaar',.31,.17,.052,0,.255,-.142)],hairColors);
  const eyes=part('Ogen bezoeker',[-1,1].map(side=>box('Oog',.044,.039,.025,side*.063,.212,.157)),[[.13,.14,.17,1]]);
  const legs=[-1,1].map(()=>part('Been',[box('Been',.16,.49,.18,0,-.245,0)],shorts));
  const shoes=[-1,1].map(()=>part('Schoen',[box('Schoen',.166,.119,.265,0,-.51,.049)],[[.15,.18,.22,1],[.81,.78,.7,1]]));
  const arms=[-1,1].map(()=>part('Arm',[box('Arm',.1,.47,.12,0,-.235,0),box('Hand',.116,.13,.135,0,-.475,.006)],skin));
  const towel=part('Handdoek',[box('Handdoek',.86,.03,1.8,0,.015,-.2)],towelColors);
  const ball=B.MeshBuilder.CreateSphere('Ballon',{segments:5,diameterX:.5,diameterY:.6,diameterZ:.5},scene);
  const string=box('Ballonkoord',.02,.95,.02,0,-.3-.475,0);
  const balloon=part('Ballonnen',[ball,string],[[.95,.36,.25,1],[.96,.79,.34,1],[.39,.65,.95,1],[.76,.46,.91,1]]);
  balloon.mesh.material.specularColor=new B.Color3(.3,.3,.3);

  const one=new B.Vector3(1,1,1),rot=new B.Quaternion(),pos=new B.Vector3();
  const root=new B.Matrix(),local=new B.Matrix(),world=new B.Matrix(),hand=new B.Vector3();
  const place=(target,i,pitch,x,y,z)=>{
    B.Quaternion.FromEulerAnglesToRef(pitch,0,0,rot);
    B.Matrix.ComposeToRef(one,rot,pos.set(x,y,z),local);
    local.multiplyToRef(root,world);
    world.copyToArray(target.matrix,i*16);
  };
  const hidden=new Float32Array(16);

  function update(t=0){
    for(let i=0;i<n;i++){
      const v=routes[i], m=i*16;
      const walk=Math.min(1,(v.speed||0)/1.2), swing=Math.sin(v.stride||0)*.6*walk;
      const lying=v.pose==='ligt';
      const bob=lying?0:Math.abs(Math.cos(v.stride||0))*.035*walk;
      // Liggen: het hele lichaam kantelt naar achteren op de handdoek.
      B.Quaternion.FromEulerAnglesToRef(lying?-Math.PI/2:0,v.yaw||0,0,rot);
      B.Matrix.ComposeToRef(one,rot,pos.set(v.x,(v.y||0)+bob+(lying?.16:0),v.z),root);
      root.copyToArray(torso.matrix,m);
      root.copyToArray(shirtDetail.matrix,m);
      const headPitch=lying?0:-(v.lookUp||0);
      for(const feature of [head,hair,eyes])place(feature,i,headPitch,0,1.16,0);
      for(let leg=0;leg<2;leg++){
        const side=leg===0?-1:1;
        const pitch=lying?0:-side*swing;
        place(legs[leg],i,pitch,side*.11,.56,0);
        place(shoes[leg],i,pitch,side*.11,.56,0);
      }
      let right=lying?0:-swing*.8, left=lying?0:swing*.8;
      if(v.pose==='belt')right=-2.55;
      else if(v.pose==='wijst')right=-1.75+Math.sin(t*3+i)*.08;
      else if(v.pose==='speelt')right=-2.8+Math.sin(t*2+i)*.15;
      place(arms[0],i,left,-.27,1.1,0);
      place(arms[1],i,right,.27,1.1,0);
      if(v.balloon){
        // De ballon hangt aan de rechterhand en wiegt in de wind.
        B.Vector3.TransformCoordinatesFromFloatsToRef(0,-.54,0,world,hand);
        const sway=Math.sin(t*2.3+i)*.12;
        B.Quaternion.FromEulerAnglesToRef(sway*.5,0,sway,rot);
        B.Matrix.ComposeToRef(one,rot,pos.set(hand.x+sway,hand.y+1.25,hand.z),local);
        local.copyToArray(balloon.matrix,m);
      }else balloon.matrix.set(hidden,m);
      B.Quaternion.FromEulerAnglesToRef(0,v.spot?v.spot.yaw:0,0,rot);
      const sx=v.spot?v.spot.x:v.x, sz=v.spot?v.spot.z:v.z;
      B.Matrix.ComposeToRef(one,rot,pos.set(sx,Math.max(0,coastHeight(sx,sz)),sz),local);
      local.copyToArray(towel.matrix,m);
    }
    for(const mesh of meshes)mesh.thinInstanceBufferUpdated('matrix');
  }
  update();
  return {update,dispose:()=>{for(const mesh of meshes)mesh.dispose(false,true);}};
}
