import {arenaAt,MOON_ARENA,MOON_DANCERS} from './moon-arena.mjs';
import {MOON_OFFSET} from './moon.mjs';

export function buildArena(B,scene,box,material){
  const {x:centerX,z:centerZ}=MOON_ARENA;
  const root=new B.TransformNode('Maanarena',scene);
  root.position.set(MOON_OFFSET,0,0);
  const graphite=material('Arenavloer','#343b59');
  const light=material('Arenalijn','#89f2ff','#3bc6d8');
  const forecast=material('Voorspelde aanvalszone','#e98f42','#7c3418');
  forecast.alpha=.61;
  const plate=material('Robotplaat blauw','#3a6496','#162742');
  const metal=material('Robotbeplating','#96aaba');
  const joint=material('Robotscharnier','#29324e');
  const hot=material('Robotkern','#b1ffff','#50acff');
  const sword=material('Lichtzwaard','#e6fff6','#57f0ff');
  const hide=material('Maanreus pantser','#543f5d');
  const belly=material('Maanreus buik','#997898');
  const eye=material('Maanreus ogen','#ffca74','#ff773e');
  const orchid=material('Galactica violet','#8458ba','#482679');
  const lime=material('Griddy-bot groen','#5d9c63','#254c32');
  const sunGlow=material('Zonneschijf','#ffe899','#ffc94d');
  const sunSuit=material('Zonnedanser','#e17424','#8d2b12');

  function node(name,parent,x=0,y=0,z=0){
    const result=new B.TransformNode(name,scene);
    result.parent=parent;
    result.position.set(x,y,z);
    return result;
  }
  function part(parent,name,mat,w,h,d,x=0,y=0,z=0){
    const mesh=box(name,w,h,d,mat,x,y,z);
    mesh.parent=parent;
    mesh.isPickable=false;
    return mesh;
  }
  function ring(name,radius,mat,y){
    const mesh=B.MeshBuilder.CreateTorus(name,{diameter:2*radius,thickness:.095,tessellation:40},scene);
    mesh.parent=root;mesh.position.set(centerX,y,centerZ);mesh.material=mat;
    return mesh;
  }
  const arenaFloor=B.MeshBuilder.CreateCylinder('Arena plateau',{height:.055,diameter:24,tessellation:32},scene);
  arenaFloor.parent=root;arenaFloor.position.set(centerX,.03,centerZ);arenaFloor.material=graphite;
  ring('Arena buitenrand',12,light,.12);
  ring('Arena binnenste kring',5.5,plate,.09);
  const warningZone=B.MeshBuilder.CreateTorus('Voorspelde botsingszone',{diameter:5.3,thickness:.105,tessellation:24},scene);
  warningZone.parent=root;
  warningZone.material=forecast;
  warningZone.isPickable=false;
  for(let i=0;i<8;i++){
    const angle=i*Math.PI/4;
    const x=centerX+Math.cos(angle)*12.1,z=centerZ+Math.sin(angle)*12.1;
    part(root,'Randpaal',joint,.43,.87,.43,x,.43,z);
    part(root,'Randpaal lamp',light,.3,.2,.3,x,.92,z);
  }

  function robotRig(name,armor,accent,weapon=false){
    const actor=node(name,root);
    const upper=node(name+' bovenlijf',actor,0,2.4,0);
    part(upper,'Heup',joint,1.25,.55,1.02,0,.25,0);
    part(upper,'Borstplaat',armor,1.72,1.55,1.15,0,1.38,0);
    part(upper,'Schouderpantser',metal,2.15,.42,1.17,0,2.05,0);
    part(upper,'Borstkern',accent,.66,.46,.12,0,1.55,.62);
    part(upper,'Helm',armor,1.04,.89,.78,0,2.68,.02);
    part(upper,'Vizier',accent,.77,.22,.07,0,2.73,.43);
    const arms=[], legs=[];
    for(const side of [-1,1]){
      const shoulder=node(name+' schouder',upper,side*1.22,1.88);
      part(shoulder,'Bovenarm',armor,.64,.87,.66,0,-.37);
      const elbow=node(name+' elleboog',shoulder,0,-.84);
      part(elbow,'Onderarm',metal,.59,.78,.62,0,-.32);
      part(elbow,'Polslicht',accent,.62,.18,.64,0,-.71);
      arms.push({joint:shoulder,elbow});
      const hip=node(name+' heup',actor,side*.44,2.38);
      part(hip,'Dij',armor,.69,1.07,.77,0,-.49);
      const knee=node(name+' knie',hip,0,-1.06);
      part(knee,'Scheen',metal,.65,.99,.69,0,-.46);
      part(knee,'Voet',joint,.74,.38,1.15,0,-1.04,.21);
      legs.push({joint:hip,elbow:knee});
    }
    if(weapon){
      const hand=arms[1].elbow;
      part(hand,'Zwaardgreep',joint,.22,.59,.27,0,-.86,.18);
      part(hand,'Pareerstang',metal,.82,.16,.29,0,-1.12,.18);
      part(hand,'Zwaardblad',sword,.31,3.54,.18,0,-2.95,.18);
      part(hand,'Zwaardpunt',sword,.16,.36,.15,0,-4.88,.18);
    }
    return {actor,upper,arms,legs};
  }
  const fighter=robotRig('Titanrobot',plate,hot,true);
  const galactica=robotRig('Galactica',orchid,sword);
  const griddy=robotRig('Griddy-bot',lime,eye);
  const sun=robotRig('Dansende zon',sunSuit,metal);
  galactica.actor.position.set(MOON_DANCERS[0].x,.08,MOON_DANCERS[0].z);
  galactica.actor.rotation.y=.72;
  griddy.actor.position.set(MOON_DANCERS[1].x,.08,MOON_DANCERS[1].z);
  griddy.actor.rotation.y=1.95;
  sun.actor.position.set(45,28,83);
  sun.actor.scaling.setAll(2.2);
  sun.actor.rotation.y=Math.PI;
  const sunDisc=B.MeshBuilder.CreateSphere('Zonneschijf',{diameter:17,segments:12},scene);
  sunDisc.parent=root;sunDisc.position.set(45,34,87);sunDisc.material=sunGlow;
  for(let i=0;i<9;i++){
    const angle=i*Math.PI*2/9;
    const ray=part(root,'Zonnestraal',sunGlow,.6,2.5,.4,45+Math.sin(angle)*9.4,34+Math.cos(angle)*9.4,87);
    ray.rotation.z=-angle;
  }

  const beast=node('Maanreus',root);
  const body=node('Maanreus romp',beast,0,2.25,0);
  part(body,'Rugschild',hide,2.55,2.68,1.92,0,1.2,0);
  part(body,'Buikpantser',belly,1.53,1.82,.38,0,1.08,1.0);
  part(body,'Kaak',hide,1.48,.61,1.22,0,2.55,.79);
  part(body,'Kop',hide,1.61,.91,1.48,0,2.99,.53);
  part(body,'Maankam',belly,.68,1.06,.53,0,3.69,.2).rotation.x=.35;
  const claws=[], tail=[];
  for(const side of [-1,1]){
    part(body,'Oog',eye,.26,.18,.07,side*.47,3.12,1.3);
    part(body,'Hoorntop',belly,.29,.93,.34,side*.62,3.46,.21).rotation.z=side*-.38;
    const paw=node('Maanreus schouder',body,side*1.22,1.88,.48);
    part(paw,'Voorpoot',hide,.72,1.45,.71,0,-.58,.2);
    part(paw,'Klauw',belly,.58,.24,.68,0,-1.35,.49);
    claws.push(paw);
    part(beast,'Achterpoot',hide,1.05,2.2,1.07,side*.8,1.13,-.09);
    part(beast,'Teen',belly,1.05,.41,1.3,side*.8,.25,.27);
  }
  let tailParent=body;
  for(let i=0;i<5;i++){
    const segment=node('Maanreus staartscharnier',tailParent,0,i===0?-.2:0,i===0?-.92:-.91);
    const width=1.08-i*.17;
    part(segment,'Staartsegment',hide,width,width,1.11,0,0,-.48);
    tail.push(segment);
    tailParent=segment;
  }

  const pulsePart=(part,pitch=0,yaw=0,roll=0)=>part.rotation.set(pitch,yaw,roll);
  function dance(rig,time,style,amplitude){
    const beat=time*(style==='griddy'?7:4);
    const swing=Math.sin(beat)*amplitude;
    const second=Math.cos(beat)*amplitude;
    rig.upper.rotation.z=swing*.22;
    rig.upper.rotation.y=second*.36;
    rig.actor.position.y=.12+Math.abs(second)*.26+(style==='sun'?28:0);
    if(style==='sun'){
      pulsePart(rig.arms[0].joint,swing*.8,0,-1.2);
      pulsePart(rig.arms[1].joint,-swing*.8,0,1.2);
    }else{
      pulsePart(rig.arms[0].joint,-.9+swing*.54,style==='griddy'?.25:0,-.23);
      pulsePart(rig.arms[1].joint,-.9-swing*.54,style==='griddy'?-.25:0,.23);
    }
    pulsePart(rig.arms[0].elbow,style==='griddy'?-1.27:-.6+second*.35);
    pulsePart(rig.arms[1].elbow,style==='griddy'?-1.27:-.6-second*.35);
    pulsePart(rig.legs[0].joint,swing*.55);
    pulsePart(rig.legs[1].joint,-swing*.55);
    pulsePart(rig.legs[0].elbow,Math.max(0,-swing*.78));
    pulsePart(rig.legs[1].elbow,Math.max(0,swing*.78));
  }
  function update(time,visible,reduced){
    root.setEnabled(visible);
    if(!visible)return;
    const {robot,beast:monster,swing,threat,robotAttacks,kind,drive,dodge,lane,phase}=arenaAt(time);
    const prediction=arenaAt(time+.6);
    warningZone.setEnabled(prediction.threat);
    warningZone.position.set(prediction.strike.x,.18,prediction.strike.z);
    const amplitude=reduced?.28:1;
    fighter.actor.position.set(robot.x,.04,robot.z);
    fighter.actor.rotation.y=Math.atan2(monster.x-robot.x,monster.z-robot.z);
    beast.position.set(monster.x,.04,monster.z);
    beast.rotation.y=Math.atan2(robot.x-monster.x,robot.z-monster.z);
    const prep=Math.min(1,phase/.8)*(1-swing)*drive;
    const strike=threat?Math.sin(swing*Math.PI):0;
    const kick=robotAttacks&&kind==='trap'?strike:0;
    const swordSwing=robotAttacks&&kind==='zwaard'?strike:0;
    const evade=robotAttacks?0:dodge;
    pulsePart(fighter.upper,drive*.09, -swordSwing*.88, -lane*evade*.34);
    pulsePart(fighter.arms[0].joint,-.71-evade*.43,0,-.33);
    pulsePart(fighter.arms[1].joint,-.53-2.1*prep-1.42*swordSwing,1.44*swordSwing,.28+swordSwing*.55);
    pulsePart(fighter.arms[1].elbow,-.34-.72*prep);
    pulsePart(fighter.legs[0].joint,-1.52*kick+.23*evade);
    pulsePart(fighter.legs[0].elbow,.2+.31*kick);
    pulsePart(fighter.legs[1].joint,.18*drive-.15*evade);
    pulsePart(body,-.14*drive,0,lane*(robotAttacks?dodge:-strike)*.34);
    pulsePart(claws[0],-.45-drive*.62);
    pulsePart(claws[1],-.45-drive*.48);
    for(let i=0;i<tail.length;i++)pulsePart(tail[i],.13,Math.sin(time*2.7-i*.72)*.21+(!robotAttacks?lane*strike*.45:0));
    dance(galactica,time,'galactica',amplitude);
    dance(griddy,time,'griddy',amplitude);
    dance(sun,time,'sun',amplitude);
  }
  update(0,false,false);
  return update;
}
