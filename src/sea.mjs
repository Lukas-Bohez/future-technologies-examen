import {
  advancePilot, crossedRing, returnToDeck, wave, tile, surface, terrainUnderDrone, rescuePhotoScore, clearance, warningClearance,
} from './sea-physics.mjs';
import {COCKPIT_FAR,COCKPIT_FOV,PHOTO_RANGE,cockpitPose,cockpitScore} from './sea-camera.mjs';
import {buildCoast,coastHeight,COAST_BOUNDS,defaultRadios,flightBlocked,LABEL,limitFlight,RADIO,SEARCH_SITES,SHORE_Z,needsHelp,setWorldSeed} from './coast.mjs';
import {DEFAULT_WORLD_SEED} from './procedural-world.mjs';
import {ACTIVE_OBJECTIVES,spawnRescueObjective,spawnRingObjective} from './world-objectives.mjs';
import {buildWorldChunks} from './world-chunks.mjs';
import {autonomousDrones,beachVisitors,buildVisitors,stepAutonomousDrone,stepBeachVisitor} from './civilians.mjs';
import {createSwarm,stepSwarm,swarmReport} from './swarm.mjs';
import {balloonsNear,birdsNear} from './hazards.mjs';
import {weatherActive,weatherStrength} from './sea-weather.mjs';
import {advanceScoutSearch,scoutPose,startScoutSearch} from './sea-search.mjs';
import {flightVoice} from './sea-voice.mjs';
import {buildHazards} from './hazards-view.mjs';
import {advanceMoon,crossMoonGate,EARTH_GATE,MOON_GATE,MOON_OFFSET,MOON_RANGE,moonBlocked,nearMoonGate} from './moon.mjs';
import {buildMoonView,buildPropulsion} from './moon-view.mjs';
import {MUSEUM_URL,museumWelcome,nearMuseumGate} from './museum-gate.mjs';
import {buildArena} from './moon-arena-view.mjs';
import {arenaAt,MOON_ARENA} from './moon-arena.mjs';
import {voxelPerson} from './people-mesh.mjs';
import {advanceTraining,TRAINING_ROUTES} from './sea-training.mjs';

const el = id => document.getElementById(id);
const commonKeys = {
  s:'achter', d:'rechts', e:'omhoog', shift:'boost',
  arrowup:'pitch-voor', arrowdown:'pitch-achter', arrowleft:'draai-links', arrowright:'draai-rechts',
};
const layouts={
  azerty:{keys:{z:'voor',q:'links',a:'omlaag'},moves:['Z/S','Q/D','E/A']},
  qwerty:{keys:{w:'voor',a:'links',q:'omlaag'},moves:['W/S','A/D','E/Q']},
};

function launch(B) {
  if (!B) throw Error('Babylon.js kon niet laden.');
  const canvas = el('sea');
  el('photo-range').textContent=PHOTO_RANGE;
  const engine = new B.Engine(canvas, true, {stencil:false});
  const scene = new B.Scene(engine);
  // Het cockpitvenster linksonder: 16:9, een vierde van de breedte, met een marge van 12 px.
  const FULL_VIEW=new B.Viewport(0,0,1,1);
  let pipView=new B.Viewport(.01,.02,.25,.25);
  function resize(){
    const pixels=canvas.clientWidth*canvas.clientHeight;
    engine.setHardwareScalingLevel(Math.max(1,Math.sqrt(pixels/520000)));
    engine.resize();
    const w=canvas.clientWidth||1,h=canvas.clientHeight||1;
    const pw=Math.max(150,Math.min(380,w*.26)),ph=Math.min(h*.42,pw*9/16);
    pipView=new B.Viewport(12/w,12/h,pw/w,ph/h);
    Object.assign(el('pip').style,{width:pw+'px',height:ph+'px'});
  }
  resize();
  const sky = B.Color4.FromHexString('#b1d5d4ff');
  const storm = B.Color4.FromHexString('#738694ff');
  const space = B.Color4.FromHexString('#050817ff');
  scene.clearColor = sky;
  scene.fogMode = B.Scene.FOGMODE_LINEAR;
  scene.fogColor = B.Color3.FromHexString('#b1d5d4');
  scene.fogStart = 53;
  scene.fogEnd = 215;
  const camera = new B.FreeCamera('Volgcamera', new B.Vector3(0, 5, -9), scene);
  camera.minZ = .2;
  camera.maxZ = 245;
  camera.layerMask=0x0fffffff;
  const cockpit=new B.FreeCamera('Cockpitcamera',B.Vector3.Zero(),scene);
  cockpit.fov=COCKPIT_FOV;
  cockpit.minZ=.2;
  cockpit.maxZ=COCKPIT_FAR;
  // Je eigen drone staat in een aparte laag: de volgcamera ziet hem, de cockpitcamera niet.
  const EVERYONE=0x0FFFFFFF, OWN_DRONE=0x10000000;
  camera.layerMask=EVERYONE|OWN_DRONE;
  cockpit.layerMask=EVERYONE;
  function useCameras(...cams){
    const list=scene.activeCameras;
    if(list.length===cams.length&&cams.every((c,i)=>list[i]===c))return;
    list.length=0;
    list.push(...cams);
  }
  const focus=B.Vector3.Zero();
  const aspect=()=>canvas.width/Math.max(1,canvas.height);
  const light = new B.HemisphericLight('Daglicht', new B.Vector3(-.4,1,-.3), scene);
  light.intensity = 1.15;
  let weather={Kind:'',Since:0};
  const waveAt=(x,z,t)=>wave(x,z,t,weather);
  const terrainAt=(x,z,t)=>terrainUnderDrone(x,z,t,1,Infinity,waveAt);
  function material(name, color, glow) {
    const m = new B.StandardMaterial(name, scene);
    m.diffuseColor = B.Color3.FromHexString(color);
    m.specularColor = B.Color3.Black();
    if (glow) m.emissiveColor = B.Color3.FromHexString(glow);
    return m;
  }
  function box(name,w,h,d,mat,x=0,y=0,z=0) {
    const mesh = B.MeshBuilder.CreateBox(name,{width:w,height:h,depth:d},scene);
    mesh.material=mat;
    mesh.position.set(x,y,z);
    return mesh;
  }
  const distantSea=B.MeshBuilder.CreateGround('Zee tot aan de horizon',{width:1400,height:1400},scene);
  distantSea.position.set(0,-2.5,35);
  distantSea.material=material('Open zee','#176580');
  buildMoonView(B,scene,box,material);
  const updateArena=buildArena(B,scene,box,material);
  const buoy=material('Zendboei oranje','#ee713d','#572b19');
  const buoyWhite=material('Zendboei witte band','#f2ead5');
  const buoyLamp=material('Zendboei licht','#fff3ad','#e6a928');
  const float=B.MeshBuilder.CreateCylinder('Ronde drijver',{height:.8,diameterTop:2.35,diameterBottom:1.9,tessellation:16},scene);
  float.material=buoy;float.position.set(RADIO.x,.15,RADIO.z);
  const collar=B.MeshBuilder.CreateCylinder('Witte kraag',{height:.16,diameter:2.38,tessellation:16},scene);
  collar.material=buoyWhite;collar.position.set(RADIO.x,.53,RADIO.z);
  const mast=B.MeshBuilder.CreateCylinder('Zendmast',{height:3.1,diameter:.12,tessellation:8},scene);
  mast.material=buoyWhite;mast.position.set(RADIO.x,2.16,RADIO.z);
  const antenna=B.MeshBuilder.CreateBox('Antenne',{width:1.25,height:.12,depth:.12},scene);
  antenna.material=buoy;antenna.position.set(RADIO.x,3.55,RADIO.z);
  const beacon=B.MeshBuilder.CreateSphere('Zendlicht',{diameter:.52,segments:12},scene);
  beacon.material=buoyLamp;beacon.position.set(RADIO.x,3.94,RADIO.z);
  const landRadioMat=material('Landzender blauw','#77b6da','#1a3851');
  const landRadioBase=box('Landzender voet',1.25,.25,1.25,landRadioMat);
  const landRadioMast=box('Landzender mast',.18,2.9,.18,buoyWhite,0,1.4);
  const landRadioAntenna=box('Landzender antenne',1.25,.15,.15,landRadioMat,0,2.8);
  const landRadioLight=box('Landzender licht',.27,.28,.27,buoyLamp,0,3.04);
  for(const part of [landRadioMast,landRadioAntenna,landRadioLight])part.parent=landRadioBase;
  function updateRadio(){
    const {water,land}=p.radios;
    const base=waveAt(water.x,water.z,t);
    float.position.set(water.x,base+.15,water.z);
    collar.position.set(water.x,base+.53,water.z);
    mast.position.set(water.x,base+2.16,water.z);
    antenna.position.set(water.x,base+3.55,water.z);
    beacon.position.set(water.x,base+3.94,water.z);
    landRadioBase.position.set(land.x,coastHeight(land.x,land.z)+.125,land.z);
  }
  function initTiles(name, tiles, draw) {
    const matrices = new Float32Array(tiles.length*16), colors = new Float32Array(tiles.length*4);
    for(let i=0;i<tiles.length;i++){
      const {x,z}=tiles[i], n=i*16;
      matrices[n]=matrices[n+5]=matrices[n+10]=matrices[n+15]=1;
      matrices[n+12]=x;
      matrices[n+14]=z;
      draw(i,x,z,matrices,colors);
    }
    const mesh=box(name,tile,7,tile,material(name,'#ffffff'));
    mesh.alwaysSelectAsActiveMesh=true;
    mesh.thinInstanceSetBuffer('matrix',matrices,16,false);
    mesh.thinInstanceSetBuffer('color',colors,4,false);
    return {mesh,matrices,colors};
  }

  const seaTiles=[];
  for(let x=COAST_BOUNDS.minX;x<=COAST_BOUNDS.maxX;x+=tile){
    for(let z=COAST_BOUNDS.minZ;z<SHORE_Z;z+=tile)seaTiles.push({x,z});
  }
  function paintWater(i,x,z,matrices,colors,clock=0){
    const h=waveAt(x,z,clock), k=i*4;
    matrices[i*16+13]=h-3.5;
    colors[k]=h>=1.8?.61:.04;
    colors[k+1]=h>=1.8?.88:.38+.05*h;
    colors[k+2]=h>=1.8?.91:.53+.04*h;
    colors[k+3]=1;
  }
  const sea=initTiles('Voxelgolven',seaTiles,paintWater);
  const coast=buildCoast(B,scene,{wave:waveAt});
  let worldSeed=DEFAULT_WORLD_SEED;
  setWorldSeed(worldSeed);
  const worldChunks=buildWorldChunks(B,scene,waveAt);
  const searchMat=material('Verkenner en waterfles','#b7ed56','#37501c');
  const capMat=material('Flesdop','#ffe9ac');
  const bottle=new B.TransformNode('Waterfles',scene);
  box('Fles',.75,.76,.75,searchMat,0,-.12).parent=bottle;
  box('Flesdop',.42,.25,.42,capMat,0,.37).parent=bottle;
  bottle.setEnabled(false);
  const scout=B.Mesh.MergeMeshes([box('Verkenner',1.0,.38,1.35,searchMat),
    box('Verkenner dwarsbalk',2.2,.18,.42,searchMat,0,.05,.38),
    box('Verkenner dwarsbalk',2.2,.18,.42,searchMat,0,.05,-.38)],true);
  scout.rotation.y=Math.PI/2;
  scout.scaling.setAll(.28);
  scout.setEnabled(false);
  const gateNext=material('Volgende ring','#ffcb63','#a56023');
  const trainingMarker=material('Reddingsparcours','#ddd1ff','#945fc1');
  const trainingGate=B.MeshBuilder.CreateTorus('Oefenring',{diameter:2,thickness:.105,tessellation:24},scene);
  trainingGate.material=trainingMarker;
  trainingGate.setEnabled(false);
  const trainingPerson=new B.TransformNode('Persoon in nood',scene);
  const trainingHiker=voxelPerson(B,scene,'Wandelaar in nood','signal',{shirt:[.81,.32,.19]});
  const trainingAstronaut=voxelPerson(B,scene,'Astronaut in nood','astronaut',{shirt:[.74,.81,.9],pants:[.52,.62,.75]});
  for(const model of [trainingHiker,trainingAstronaut]){
    model.parent=trainingPerson;model.position.y=-1.52;
  }
  const aidBeacon=box('Reddingsdoel baken',.24,.24,.24,trainingMarker,0,.74);
  aidBeacon.parent=trainingPerson;
  trainingPerson.setEnabled(false);
  const gates=Array.from({length:ACTIVE_OBJECTIVES},(_,i)=>{
    const mesh=B.MeshBuilder.CreateTorus('Ring '+(i+1),{diameter:4.2,thickness:.16,tessellation:28},scene);
    mesh.rotation.x=Math.PI/2;
    mesh.position.set(0,-100,0);
    mesh.isVisible=false;
    mesh.isPickable=false;
    mesh.material=gateNext;
    return mesh;
  });
  let targets=[], objectiveRings=[], objectiveSerial=0, ringsCollected=0;
  let round=1, rescued=0, roundAt=0;
  let search=null, lastSearchSector='';

  const hull=material('Romp','#ff733c'), rotor=material('Rotoren','#16323a');
  const parts=[box('Romp',1.25,.48,.8,hull),box('Arm links',.18,.14,1.6,rotor,-.5),box('Arm rechts',.18,.14,1.6,rotor,.5)];
  for(const x of [-.5,.5])for(const z of [-.7,.7])parts.push(box('Motorhuis',.23,.12,.23,rotor,x,.16,z));
  const pilot=B.Mesh.MergeMeshes(parts,true,true,undefined,false,true);
  pilot.scaling.setAll(.34);
  const fleetMaterial=material('Civiele drones','#c0d8c8','#2b503e');
  const fleet=B.Mesh.MergeMeshes([box('Romp civiel',.8,.3,1.4,fleetMaterial),
    box('Dwarsbalk civiel',1.8,.12,.25,fleetMaterial,0,.03,.35),
    box('Dwarsbalk civiel',1.8,.12,.25,fleetMaterial,0,.03,-.35)],true);
  fleet.alwaysSelectAsActiveMesh=true;
  const peerMaterial=material('Andere piloten','#43c5ee','#15405c');
  const peers=new Map(), latestPeers=[];
  // Zwevend naamkaartje boven elke drone. "Speler 1" vliegt van dek (slot) 0;
  // "module" staat bij de drone die de golfwacht-module volgt.
  function nameTag(layerMask){
    const tex=new B.DynamicTexture('Naamkaartje',{width:384,height:72},scene,false);
    tex.hasAlpha=true;
    const mat=new B.StandardMaterial('Naamkaartje',scene);
    mat.diffuseTexture=tex;mat.emissiveColor=B.Color3.White();mat.disableLighting=true;
    mat.useAlphaFromDiffuseTexture=true;mat.backFaceCulling=false;
    const plane=B.MeshBuilder.CreatePlane('Naamkaartje',{width:2.6,height:.49},scene);
    plane.material=mat;plane.billboardMode=B.Mesh.BILLBOARDMODE_ALL;plane.isPickable=false;plane.layerMask=layerMask;
    let shownText='';
    plane.write=text=>{
      if(text===shownText)return;
      shownText=text;
      const ctx=tex.getContext();
      ctx.clearRect(0,0,384,72);
      ctx.fillStyle='rgba(9,35,48,.85)';ctx.fillRect(0,0,384,72);
      ctx.font='bold 34px sans-serif';ctx.fillStyle='#ffffff';ctx.textAlign='center';ctx.textBaseline='middle';
      ctx.fillText(text,192,38);
      tex.update();
    };
    return plane;
  }
  const ownTag=nameTag(OWN_DRONE);
  // Boven de drone, en even groot op het scherm van dichtbij en van ver.
  function placeTag(tag,at){
    const d=B.Vector3.Distance(camera.position,at);
    const size=Math.min(4,Math.max(.2,d*.1));
    tag.scaling.setAll(size);
    tag.position.set(at.x,at.y+.3+.35*size,at.z);
  }
  let golfwacht=-1; // dek dat de module volgt, zoals gekozen in het spel; -1 = automatisch
  // Zelfde keuze als de brug (hardware/brug, volg): gekozen speler, anders het laagste dek dat vliegt.
  function moduleSlot(){
    if(golfwacht>=0||golfwacht===-2)return golfwacht; // -2: module uit
    const flying=latestPeers.filter(f=>f.Mode==='vlucht').map(f=>f.Slot);
    if(state==='vlucht'&&ownSlot>=0)flying.push(ownSlot);
    return flying.length?Math.min(...flying):-1;
  }
  function tagText(slot,own){
    return 'Speler '+(slot+1)+(own?' · jij':'')+(slot===moduleSlot()?' · module':'');
  }
  function updateModuleChoice(f){
    const select=el('golfwacht');
    const slots=[...new Set([...f.Peers.map(q=>q.Slot),...(ownSlot>=0?[ownSlot]:[]),...(golfwacht>=0?[golfwacht]:[])])].sort((a,b)=>a-b);
    const key=slots.join(',')+'|'+ownSlot;
    if(select.dataset.slots!==key){
      select.dataset.slots=key;
      select.replaceChildren(new Option('Automatisch','-1'),new Option('Uit','-2'),...slots.map(s=>new Option('Speler '+(s+1)+(s===ownSlot?' (jij)':''),String(s))));
    }
    if(document.activeElement!==select)select.value=String(golfwacht);
  }

  // Parkeersensor op de laptop voor de eigen drone, ook zonder golfwacht-module:
  // trager piepen vanaf de waarschuwingshoogte, sneller dichterbij, een
  // aanhoudende toon vlak boven de begrenzer (zoals "begrensd" in de module).
  let audio=null, beepGain=null, nextBeep=0;
  function startAudio(){
    if(!el('laptop-piep').checked)return;
    if(audio){audio.resume();return;}
    const Ctx=window.AudioContext||window.webkitAudioContext;
    if(!Ctx)return;
    audio=new Ctx();
    const osc=audio.createOscillator();
    osc.type='square';osc.frequency.value=1400;
    beepGain=audio.createGain();beepGain.gain.value=0;
    osc.connect(beepGain).connect(audio.destination);
    osc.start();
  }
  function laptopBeep(){
    if(!audio)return;
    const g=beepGain.gain, now=audio.currentTime, loud=.25;
    const d=el('laptop-piep').checked&&state==='vlucht'&&p?Math.min(p.gap,p.nabij??Infinity):Infinity;
    if(!(d<warningClearance)){g.cancelScheduledValues(now);g.setValueAtTime(0,now);nextBeep=now;return;}
    if(d<clearance+.05){g.cancelScheduledValues(now);g.setValueAtTime(loud,now);nextBeep=now;return;}
    if(now<nextBeep)return;
    const interval=.14+(d-clearance-.05)/(warningClearance-clearance-.05)*(.7-.14);
    g.cancelScheduledValues(now);
    g.setValueAtTime(loud,now);g.setValueAtTime(0,now+Math.min(.1,interval*.6));
    nextBeep=now+interval;
  }
  const lamp=material('Lamp','#fff29a','#275b2f');
  const mark=box('Alarmlicht',.48,.3,.45,lamp);
  mark.parent=pilot;
  pilot.layerMask=mark.layerMask=OWN_DRONE;
  mark.position.y=.36;
  const attachPropulsion=buildPropulsion(B,scene,box,{rotor,
    engine:material('Stuwmotorlegering','#c0a766'),flame:material('Stuwstraal','#89dcff','#5b9aff')});
  const updatePropulsion=attachPropulsion(pilot);
  const deckMaterial=material('Dek','#cfac72');
  const pad=box('Drijvend dek',3,.5,3,deckMaterial);

  let state='dek', pausedState='dek', fault='', stopReason='', canResume=false, autoLaunch=true, t=0, p, matrices, agents=0, ownSlot=-1, ownHomeX=0, ownHomeZ=0;
  // De server stuurt ~10 standen per seconde. Tussen twee standen rekent het scherm verder
  // met de laatst gekende snelheid en glijdt het zacht naar de echte stand: geen schokken.
  let serverT=0, serverAt=0;
  const shown={x:0,y:0,z:0,yaw:0,pitch:0,roll:0};
  const turn=a=>a-2*Math.PI*Math.round(a/(2*Math.PI));
  let networkMode='Solo';
  let routes=[], walkers=beachVisitors(), visitors=buildVisitors(B,scene,walkers), lastWorldUpdate=0;
  const civilianScale=.29;
  const airHazards=[], poseScale=new B.Vector3(civilianScale,civilianScale,civilianScale), poseRotation=new B.Quaternion(), poseAt=new B.Vector3(), poseMatrix=new B.Matrix();
  const hazards=buildHazards(B,scene), nearbyDrones=[];
  let hazardReport={balloons:0,kids:[]};
  function activeObjectives(excludeTarget=0,excludeRing=0){
    return [...targets.filter(item=>item.id!==excludeTarget),...objectiveRings.filter(item=>item.id!==excludeRing)];
  }
  function objectiveOptions(id,serial,focusX,focusZ,active){
    return {seed:worldSeed,id,serial,focusX,focusZ,active,radio:RADIO,
      groundAt:(x,z)=>coastHeight(x,z),blockedAt:(x,y,z)=>flightBlocked(x,y,z)};
  }
  function resetObjectives(focusX=RADIO.x,focusZ=RADIO.z){
    targets=[];objectiveRings=[];objectiveSerial=0;ringsCollected=0;
    for(let id=1;id<=ACTIVE_OBJECTIVES;id++){
      const serial=++objectiveSerial;
      targets.push(spawnRescueObjective(objectiveOptions(id,serial,focusX,focusZ,activeObjectives())));
    }
    for(let id=1;id<=ACTIVE_OBJECTIVES;id++){
      const serial=++objectiveSerial;
      objectiveRings.push(spawnRingObjective(objectiveOptions(id,serial,focusX,focusZ,activeObjectives())));
    }
  }
  function syncObjectiveViews(){
    objectiveRings.forEach((ring,index)=>{
      const mesh=gates[index];
      mesh.position.set(ring.x,ring.y,ring.z);
      mesh.rotation.set(Math.PI/2,ring.yaw,0);
      mesh.isVisible=true;
    });
    el('course-count').textContent=objectiveRings.length+' hoepels actief · '+ringsCollected+' gehaald';
  }
  let overview=false, firstPerson=false, inset=localStorage.getItem('getij-cockpitvenster')==='aan', cameraSnap=true, nextWorldUpdate=0, canReset=true;
  const insetControl=el('show-inset');
  insetControl.checked=inset;
  function setInset(enabled){
    inset=insetControl.checked=enabled;
    localStorage.setItem('getij-cockpitvenster',enabled?'aan':'uit');
  }
  insetControl.onchange=()=>setInset(insetControl.checked);
  let shared=false, online=false, pending=null, sending=null, revision=0, found=new Set();
  let connecting=!location.hostname.endsWith('github.io');
  let connectionAttempts=0;
  const client=sessionStorage.getItem('getij-piloot')||Array.from(crypto.getRandomValues(new Uint32Array(4)),n=>n.toString(16)).join('-');
  sessionStorage.setItem('getij-piloot',client);
  const keys=new Set(), reduced=matchMedia('(prefers-reduced-motion: reduce)');
  const keyboard=el('keyboard-layout');
  const savedLayout=localStorage.getItem('getij-layout');
  if(Object.hasOwn(layouts,savedLayout))keyboard.value=savedLayout;
  let bindings;
  function setLayout(){
    const layout=layouts[keyboard.value];
    bindings={...commonKeys,...layout.keys};
    ['forward-keys','side-keys','height-keys'].forEach((id,i)=>el(id).textContent=layout.moves[i]);
    keys.clear();
  }
  keyboard.onchange=()=>{
    localStorage.setItem('getij-layout',keyboard.value);
    setLayout();
    if(state==='vlucht')canvas.focus({preventScroll:true});
  };
  setLayout();
  const goal=B.Vector3.Zero(), view=B.Vector3.Zero(), look=B.Vector3.Zero();
  const heightOK=new B.Color3(.15,.55,.3), heightWarn=new B.Color3(1,.15,.01);
  const say=text=>{if(el('log').textContent!==text)el('log').textContent=text;};
  function swarm(n) {
    if(n===agents)return;
    agents=n;
    routes=n<=12?autonomousDrones(n):createSwarm(n);
    matrices=new Float32Array(agents*16);
    for(let i=0;i<agents;i++){
      const offset=i*16;
      matrices[offset]=matrices[offset+5]=matrices[offset+10]=civilianScale;
      matrices[offset+15]=1;
    }
    fleet.thinInstanceSetBuffer('matrix',matrices,16,false);
    nextWorldUpdate=0;
  }
  function showFound(ids){
    found=new Set(ids);
    coast.update(t,found,targets,roundAt);
    el('mission-count').textContent=targets.length+' reddingsdoelen actief';
    el('rescued-total').textContent=rescued+' in totaal gered';
    el('course-count').textContent=objectiveRings.length+' hoepels actief · '+ringsCollected+' gehaald';
    syncObjectiveViews();
  }
  function reset(){
    state='dek';t=0;fault='';cameraSnap=true;keys.clear();
    autoLaunch=true;
    weather={Kind:'',Since:0};
    ownSlot=-1;ownHomeX=ownHomeZ=0;
    round=1;rescued=roundAt=0;
    resetObjectives();
    walkers=beachVisitors();visitors.dispose();visitors=buildVisitors(B,scene,walkers);
    agents=0;lastWorldUpdate=0;
    search=null;lastSearchSector='';
    p={x:0,z:0,y:.8,gap:.8,realm:'',radios:defaultRadios()};
    swarm(Number(el('size').value));
    showFound([]);
    el('photo-preview').hidden=true;
    say('De virtuele drone bereidt de vlucht voor.');
  }
  function halt(){
    if(state==='stil')return;
    pausedState=state;
    state='stil';keys.clear();
    p.radios=defaultRadios();
    Object.assign(p,{vx:0,vy:0,vz:0,turnRemaining:0});
    say('Noodstop actief. Je zenders staan weer op hun startposities. Druk op Spatie om te hervatten.');
  }
  function order(action,target,exposure,targetSerial){
    if(pending?.action==='stop')return;
    pending={action,n:Number(el('size').value),revision,fault:el('sea-fault').value,target,targetSerial,round,aspect:aspect(),exposure};
    if(action==='training'||action==='start')pending.training=el('training-type').value;
    if(action==='reset')el('fly').disabled=true;
  }
  function stop(){
    if(shared){
      if(state==='stil'){
        if(canResume&&online&&pending?.action!=='resume'&&sending?.action!=='resume')order('resume');
      }else order('stop');
      return;
    }
    if(state!=='stil'){halt();return;}
    state=pausedState;
    keys.clear();
    if(state==='vlucht'&&p.realm!=='maan'&&limitFlight(p.x,p.z,p.radios).limited){
      state='terugkeer';fault='zenderbereik';
    }
    canvas.focus({preventScroll:true});
    say(state==='terugkeer'?'De drone keert veilig terug.':'Oefening hervat.');
  }
  function turnAround(){
    if(state!=='vlucht'||(shared&&(!online||pending?.action==='stop'||sending?.action==='stop')))return;
    if(shared)order('turnaround');
    else if(!p.turnRemaining)p.turnRemaining=Math.PI;
    say('Je drone remt en draait 180° naar rechts.');
  }
  const setVoiceEnabled=flightVoice(el('voice-turn'),el('voice-status'),turnAround);
  function start(automatic=false){
    if(state!=='dek'||el('fly').disabled)return;
    autoLaunch=false;
    if(!automatic){
      canvas.focus({preventScroll:true});
      startAudio(); // browsers spelen pas geluid na een klik of toets
    }
    if(shared){order('start');return;}
    state='vlucht';p.y=4;roundAt=t;
    chooseTraining();
    say(museumWelcome(location.search)||'Je drone vliegt. Volg het parcours en bevestig de redding met F.');
  }
  function chooseTraining(){
    if(state!=='vlucht')return;
    if(shared)order('training');
    else p.training={Kind:el('training-type').value,Passed:0,Complete:false};
  }
  function relocateRadio(){
    if(state!=='vlucht'||p.realm==='maan')return;
    if(shared){order('relocate');return;}
    if(Math.hypot(p.x,p.z)>RADIO.range){
      say('Vlieg dichter bij je dek om de zender te verplaatsen.');
      return;
    }
    const medium=Number.isFinite(coastHeight(p.x,p.z))?'land':'water';
    p.radios[medium]={x:p.x,z:p.z};
    updateRadio();
    say(medium==='land'?'Je landzender is verplaatst.':'Je waterzender is verplaatst.');
  }
  // De Museumpoort verlaat Getij: de pagina gaat naar het museumplein op quizthespire.com.
  let leaving=false;
  function useMuseumGate(){
    if(leaving||state!=='vlucht'||!nearMuseumGate(p))return;
    leaving=true;
    say('Op naar het Spire Museum…');
    location.href=MUSEUM_URL;
  }
  function useGate(){
    if(nearMuseumGate(p))useMuseumGate();else useMoonGate();
  }
  function useMoonGate(){
    if(state!=='vlucht'||!nearMoonGate(p)||pending?.action==='portal'||sending?.action==='portal')return;
    if(shared){order('portal');return;}
    if(limitFlight(EARTH_GATE.x,EARTH_GATE.z,p.radios).limited){say('De kustpoort ligt buiten je zenderbereik.');return;}
    if(p.realm==='maan'&&weatherActive(weather,t)){say('De kustpoort wacht op rustig weer.');return;}
    crossMoonGate(p);
    afterPortal();
  }
  function afterPortal(){
    overview=false;
    keys.clear();
    if(p.training?.Kind)el('training-type').value=p.training.Kind;
    showCamera();
    say(p.realm==='maan'?'Maanmodus. Links ligt de arena. Vooruit liggen de bakens van de lavatunnel.':'Terug aan de kust. De rotors zijn actief.');
  }
  function refreshCockpit(){
    const eye=cockpitPose(shown);
    const offset=p.realm==='maan'?MOON_OFFSET:0;
    cockpit.position.set(eye.x+offset,eye.y,eye.z);
    focus.set(eye.x+offset+eye.fx,eye.y+eye.fy,eye.z+eye.fz);
    cockpit.setTarget(focus);
  }
  function takeExposure(){
    const previous=[...scene.activeCameras], viewport=cockpit.viewport;
    try{
      refreshCockpit();
      cockpit.viewport=FULL_VIEW;
      useCameras(cockpit);
      scene.render();
      const photo=document.createElement('canvas');
      photo.width=320;
      photo.height=Math.max(1,Math.round(320*canvas.height/canvas.width));
      photo.getContext('2d').drawImage(canvas,0,0,photo.width,photo.height);
      return photo.toDataURL('image/jpeg',.82);
    }finally{
      cockpit.viewport=viewport;
      useCameras(...previous);
    }
  }
  function capture(label,message,exposure){
    el('photo-image').src=exposure;
    el('photo-label').textContent=label;
    el('photo-preview').hidden=false;
    say(message);
  }
  function captureRescue(target,exposure){
    const label=LABEL[target.kind];
    capture(label,label+' gefotografeerd. Reddingsteam verwittigd.',exposure);
  }
  function finishSearch(exposure){
    capture('Waterfles','Waterfles gefotografeerd. De zoektocht is voltooid.',exposure);
  }
  function startSearch(){
    if(state!=='vlucht'||p.realm==='maan'||(search&&!search.Found))return;
    if(shared){order('search');return;}
    const sites=SEARCH_SITES.filter(site=>site.sector!==lastSearchSector);
    const site=sites[crypto.getRandomValues(new Uint32Array(1))[0]%sites.length];
    lastSearchSector=site.sector;
    search=startScoutSearch(site);
    say('Zoek de groene fles tussen strand en duinen. De verkenner vliegt de kust af.');
  }
  function updateSearch(dt){
    const onHold=weatherActive(weather,t);
    if(search?.Scouting&&!shared&&state!=='stil'){
      advanceScoutSearch(search,dt,t,onHold,waveAt);
    }
    bottle.setEnabled(Boolean(search));
    scout.setEnabled(Boolean(search?.Scouting));
    if(search){
      bottle.position.set(search.X,search.Y,search.Z);
      const {x,y,z,yaw}=scoutPose(search.ScoutX,onHold);
      scout.position.set(x,y,z);
      scout.rotation.y=yaw;
    }
    const info=el('search-info');
    info.hidden=!search;
    const status=search?.Found?'Waterfles gevonden':onHold&&search?.Scouting?'Zoektocht wacht op vliegweer':search?.Hint?'Verkenner: kijk bij '+search.Hint:
      search?.Scouting?'Verkenner scant de kust met zijn camera':'Verkenner heeft de fles nog niet gezien';
    if(info.textContent!==status)info.textContent=status;
    el('search-start').disabled=state!=='vlucht'||p.realm==='maan'||(shared&&!online)||Boolean(search&&!search.Found)
      ||pending?.action==='search'||sending?.action==='search';
  }
  function photoTarget(){
    let subject, best=Infinity;
    const frameAspect=aspect();
    const training=p.training, route=TRAINING_ROUTES[training?.Kind];
    if(route&&route.realm===p.realm&&!training.Complete&&training.Passed===route.gates.length&&
       Number.isFinite(cockpitScore(p,route.rescue,frameAspect,t,waveAt)))return {training:route.rescue};
    if(p.realm==='maan')return null;
    if(search&&!search.Found){
      const score=cockpitScore(p,{x:search.X,y:search.Y,z:search.Z},frameAspect,t,waveAt);
      if(score<best){best=score;subject={bottle:true};}
    }
    for(const target of targets){
      if(found.has(target.id)||!needsHelp(target,t,roundAt))continue;
      const score=rescuePhotoScore(p,target,frameAspect,t,waveAt);
      if(score<best){best=score;subject=target;}
    }
    return subject;
  }
  function photograph(){
    if(state!=='vlucht')return;
    if(overview){say('Wissel naar je dronecamera om een foto te maken.');return;}
    const target=photoTarget();
    if(!target){say('Breng een doel binnen '+PHOTO_RANGE+' m in het cockpitbeeld. Druk op C om het kader te zien.');return;}
    const exposure=takeExposure();
    if(target.training){
      if(shared){order('training-photo',undefined,exposure);return;}
      p.training.Complete=true;
      finishTraining(target.training,exposure);
      return;
    }
    if(target.bottle){
      if(shared){order('bottle',undefined,exposure);return;}
      search.Found=true;search.Scouting=false;
      finishSearch(exposure);
      return;
    }
    if(shared){order('photo',target.id,exposure,target.serial);return;}
    const index=targets.findIndex(item=>item.id===target.id);
    const serial=objectiveSerial+1;
    const replacement=spawnRescueObjective(objectiveOptions(target.id,serial,p.x,p.z,activeObjectives(target.id)));
    objectiveSerial=serial;
    targets[index]=replacement;
    rescued++;
    showFound([]);captureRescue(target,exposure);
  }

  el('fly').onclick=()=>start();
  el('relocate-radio').onclick=relocateRadio;
  el('portal').onclick=useGate;
  el('training-type').onchange=chooseTraining;
  el('training-start').onclick=()=>{
    chooseTraining();
    canvas.focus({preventScroll:true});
  };
  el('golfwacht').onchange=()=>{if(shared)order('golfwacht',Number(el('golfwacht').value));};
  // Uitvinken zet het geluid meteen stil, ook als de tekenlus niet meer draait.
  el('laptop-piep').onchange=()=>{
    if(el('laptop-piep').checked)startAudio();
    else if(audio){beepGain.gain.cancelScheduledValues(audio.currentTime);beepGain.gain.setValueAtTime(0,audio.currentTime);audio.suspend();}
  };
  // Een tabblad op de achtergrond tekent niet meer: zet het geluid dan stil.
  document.addEventListener('visibilitychange',()=>{
    if(!audio)return;
    if(document.hidden)audio.suspend();
    else if(el('laptop-piep').checked)audio.resume();
  });
  // Browsers spelen pas geluid na een klik of toets: elke klik of toets in het spel zet het aan,
  // ook na het herladen van de pagina tijdens een vlucht.
  addEventListener('pointerdown',startAudio);
  addEventListener('keydown',startAudio);
  el('kill').onclick=stop;
  el('photo').onclick=photograph;
  el('search-start').onclick=startSearch;
  el('again').onclick=el('size').onchange=()=>shared?order('reset'):reset();
  function showCamera(){
    cameraSnap=true;
    el('camera-mode').textContent=firstPerson&&!overview?'Volgcamera (C)':'Cockpitcamera (C)';
    el('overview').textContent=overview?'Terug naar mijn drone':'Kaartoverzicht';
    if(state==='vlucht')canvas.focus({preventScroll:true});
  }
  function switchCamera(){
    firstPerson=overview||!firstPerson;
    overview=false;
    showCamera();
  }
  el('camera-mode').onclick=switchCamera;
  const app=canvas.closest('main');
  function toggleFullscreen(){
    if(document.fullscreenElement)document.exitFullscreen();
    else app.requestFullscreen?.().catch(()=>say('Volledig scherm is hier niet toegelaten.'));
  }
  el('fullscreen').onclick=toggleFullscreen;
  document.addEventListener('fullscreenchange',()=>{
    el('fullscreen').textContent=document.fullscreenElement?'Venster (V)':'Volledig scherm (V)';
    resize();
    canvas.focus({preventScroll:true});
  });
  el('overview').onclick=()=>{
    overview=!overview;
    showCamera();
  };
  el('trigger-fault').onclick=()=>{
    if(state!=='vlucht')return;
    if(p.realm==='maan'&&['wind','regen'].includes(el('sea-fault').value)){
      say('Kies batterij of telemetrie voor de maanproef.');
      return;
    }
    if(shared){order('fault');return;}
    fault=el('sea-fault').value;
    if(fault==='regen'||fault==='wind')weather={Kind:fault,Since:t};
    state=fault==='telemetrie'?'onbekend':'terugkeer';
    keys.clear();
  };
  for(const [type,down] of [['keydown',true],['keyup',false]]){
    window.addEventListener(type,e=>{
      const key=bindings[e.key.toLowerCase()];
      if(!down){if(key&&(key!=='boost'||!e.shiftKey))keys.delete(key);return;}
      if(e.altKey||e.ctrlKey||e.metaKey||e.target.tagName==='SELECT')return;
      if(e.code==='Space'){e.preventDefault();if(!e.repeat)stop();return;}
      if(e.key.toLowerCase()==='f'&&!e.repeat){e.preventDefault();photograph();return;}
      if(e.key.toLowerCase()==='h'&&!e.repeat){e.preventDefault();turnAround();return;}
      if(e.key.toLowerCase()==='g'&&!e.repeat){e.preventDefault();useGate();return;}
      if(e.key.toLowerCase()==='c'&&!e.repeat){e.preventDefault();switchCamera();return;}
      if(e.key.toLowerCase()==='v'&&!e.repeat){e.preventDefault();toggleFullscreen();return;}
      if(e.key.toLowerCase()==='p'&&!e.repeat){
        e.preventDefault();setInset(!inset);
        return;
      }
      if(key){e.preventDefault();keys.add(key);}
    });
  }
  window.addEventListener('blur',()=>keys.clear());
  document.addEventListener('visibilitychange',()=>{if(document.hidden)keys.clear();});
  for(const [key,text] of [['links','←'],['voor','↑'],['achter','↓'],['rechts','→'],['omhoog','Stijg'],['omlaag','Daal'],
    ['draai-links','Draai links'],['draai-rechts','Draai rechts'],['boost','Boost']]){
    const b=document.createElement('button');b.textContent=text;b.ariaLabel=key;el('pad').append(b);
    b.onpointerdown=e=>{b.setPointerCapture(e.pointerId);keys.add(key);};
    b.onlostpointercapture=()=>keys.delete(key);
  }
  const axis=(a,b)=>Number(keys.has(a))-Number(keys.has(b));
  function flightInput(){
    return {x:axis('rechts','links'),y:axis('omhoog','omlaag'),z:axis('voor','achter')||
      .5*axis('pitch-voor','pitch-achter'),yaw:axis('draai-rechts','draai-links'),boost:keys.has('boost')};
  }

  reset();
  function receive(f) {
    if(f.T<t-1)nextWorldUpdate=0;
    if(Number.isInteger(f.Seed)&&f.Seed!==worldSeed){
      worldSeed=f.Seed>>>0;
      setWorldSeed(worldSeed);
      worldChunks.clear();
    }
    const radios=defaultRadios();
    if(Number.isFinite(f.RadioX)&&Number.isFinite(f.RadioZ))radios.water={x:f.RadioX,z:f.RadioZ};
    if(Number.isFinite(f.LandRadioX)&&Number.isFinite(f.LandRadioZ))radios.land={x:f.LandRadioX,z:f.LandRadioZ};
    if(revision!==f.Revision){
      revision=f.Revision;keys.clear();
      if(f.Mode==='dek'){autoLaunch=true;cameraSnap=true;el('photo-preview').hidden=true;}
    }
    const realm=f.Realm||'';
    const realmChanged=p.realm!==realm;
    if(f.HomeX!==ownHomeX||f.HomeZ!==ownHomeZ||realmChanged)cameraSnap=true;
    ownSlot=f.Mode==='dek'?-1:f.Slot;
    golfwacht=Number.isInteger(f.Golfwacht)?f.Golfwacht:-1;
    updateModuleChoice(f);
    ownHomeX=f.HomeX;ownHomeZ=f.HomeZ;
    canReset=f.CanReset;
    canResume=f.CanResume===true;
    state=f.Mode;fault=f.Fault;
    serverT=f.T;serverAt=performance.now();
    if(Math.abs(t-f.T)>.6)t=f.T;
    weather=f.Weather||{Kind:'',Since:0};
    search=f.Search;
    // Bij een vergrendelde zee zegt de server waarom (bv. de golfwacht-module). Altijd via textContent, nooit als HTML.
    stopReason=f.Mode==='stil'?f.Reden||'':'';
    if(stopReason)say('Noodstop: '+stopReason+'. '+(canResume?'Druk op Spatie om te hervatten.':'Start een nieuwe oefening om opnieuw te vliegen.'));
    p={x:f.X,y:f.Y,z:f.Z,gap:f.Gap,realm,warning:f.Warning,intervening:f.Intervening,alertIn:f.AlertIn,
      ring:f.Ring,course:f.Course,pattern:f.Pattern,assisted:f.Assisted,radioLimit:f.RadioLimit,trafficLimit:f.TrafficLimit,
      pitch:f.Pitch,roll:f.Roll,yaw:f.Yaw,vx:f.VX,vy:f.VY||0,vz:f.VZ,dodging:f.Ontwijkt||'',nabij:f.Nabij,radios,training:f.Training};
    el('size').value=String(f.N);
    latestPeers.splice(0,latestPeers.length,...f.Peers);
    swarm(f.N);
    const roundChanged=f.Round!==round;
    const nextTargets=Array.isArray(f.Targets)?f.Targets.map(target=>({id:target.ID,serial:target.Serial,kind:target.Kind,
      x:target.X,z:target.Z,top:target.Top,swimmer:target.Swimmer,availableAt:target.AvailableAt})):targets;
    const targetsChanged=nextTargets.length!==targets.length||nextTargets.some((target,index)=>
      target.id!==targets[index]?.id||target.x!==targets[index]?.x||target.z!==targets[index]?.z||target.kind!==targets[index]?.kind);
    targets=nextTargets;
    if(Array.isArray(f.Rings)){
      const count=f.RingsCollected||0;
      const changed=f.Rings.length!==objectiveRings.length||f.Rings.some((ring,i)=>{
        const old=objectiveRings[i];
        return ring.ID!==old?.id||ring.X!==old.x||ring.Y!==old.y||ring.Z!==old.z||ring.Yaw!==old.yaw||ring.Radius!==old.radius;
      });
      if(count!==ringsCollected||changed){
        objectiveRings=f.Rings.map(ring=>({id:ring.ID,x:ring.X,y:ring.Y,z:ring.Z,radius:ring.Radius,yaw:ring.Yaw}));
        ringsCollected=count;
        syncObjectiveViews();
      }
    }
    if(roundChanged)round=f.Round;
    roundAt=f.RoundAt;
    if(roundChanged||targetsChanged||f.Rescued!==rescued||f.Found.length!==found.size||f.Found.some(id=>!found.has(id))){
      rescued=f.Rescued;
      showFound(f.Found);
    }
    el('multiplayer').textContent=networkMode+' · '+(f.Peers.length+Number(ownSlot!==-1))+' / 8 piloten';
  }
  async function synchronize(){
    const cmd=sending=pending;
    pending=null;
    const payload=cmd||(state==='vlucht'?{action:'input',revision,...flightInput(),stil:!el('laptop-piep').checked}:null);
    try{
      const options={
        cache:'no-store',signal:AbortSignal.timeout(connecting?2800:1500),
        headers:{'X-Getij-Client':client},
      };
      if(payload){
        options.method='POST';
        options.headers['Content-Type']='application/json';
        const {exposure,...command}=payload;
        options.body=JSON.stringify({...command,client});
      }
      const res=await fetch('./api/sea',options);
      if(connecting&&(res.status===404||(!res.headers.get('Content-Type')?.includes('application/json')&&res.ok))){
        connecting=false;
        return;
      }
      if(!res.ok&&res.status!==409)throw Error();
      const f=await res.json();
      if(!Array.isArray(f.Peers))throw Error();
      const photographed=cmd?.action==='photo'?targets.find(target=>target.id===cmd.target):null;
      networkMode=res.headers.get('X-Getij-Network')||'Multiplayer';
      shared=online=true;
      connecting=false;
      receive(f);
      if(cmd?.action==='photo'){
        if(res.ok&&photographed)captureRescue(photographed,cmd.exposure);
        else say('Foto niet bevestigd. Breng je doel binnen '+PHOTO_RANGE+' m opnieuw in het cockpitbeeld.');
      }else if(cmd?.action==='bottle'&&res.ok){
        finishSearch(cmd.exposure);
      }else if(cmd?.action==='search'&&res.ok){
        say('Zoek de groene fles tussen strand en duinen. De verkenner vliegt de kust af.');
      }else if(cmd?.action==='training-photo'&&res.ok){
        const route=TRAINING_ROUTES[p.training?.Kind];
        if(route)finishTraining(route.rescue,cmd.exposure);
      }else if(cmd?.action==='resume'&&res.ok){
        canvas.focus({preventScroll:true});
        say(state==='terugkeer'?'De drone keert veilig terug.':'Oefening hervat.');
      }else if(cmd?.action==='portal'&&res.ok){
        afterPortal();
      }else if(cmd?.action==='portal'&&res.status===409&&!stopReason){
        say('Poort tijdelijk gesloten. Kom dichterbij en wacht tot de doorgang vrij is.');
      }else if(cmd?.action==='relocate'&&res.ok){
        say('Je zender is verplaatst. Je eigen dek blijft binnen bereik.');
      }else if(cmd?.action==='relocate'&&res.status===409&&!stopReason){
        say('Vlieg dichter bij je eigen dek om de zender te verplaatsen.');
      }else if(cmd&&res.status===409&&!stopReason){
        // Bij een noodstop blijft de reden staan: elke geweigerde stuurbeweging zou ze anders wegvegen.
        say('Opdracht geweigerd. Controleer de huidige vluchtstatus.');
      }else if(cmd?.action==='start'){
        say('Je bestuurt de oranje drone. Blauwe drones zijn andere spelers.');
      }else if(cmd?.action==='reset'){
        say('Nieuwe missie gestart. Zoek de mensen bij de kust.');
      }
    }catch{
      if(cmd?.action==='stop')pending=cmd;
      online=false;
      keys.clear();
      if(shared)say('Serververbinding onderbroken. Je drone keert automatisch naar zijn dek terug.');
      else if(++connectionAttempts>=3){connecting=false;say('Solo gestart. De multiplayerhost is tijdelijk onbereikbaar.');}
    }finally{
      sending=null;
      if(shared)setTimeout(synchronize,30);
      else if(connecting)setTimeout(synchronize,300);
    }
  }

  function finishTraining(target,exposure){
    capture(target.name,'Reddingsmissie voltooid. De persoon is gelokaliseerd en het team is verwittigd.',exposure);
  }
  function showTraining(){
    const training=p.training, route=TRAINING_ROUTES[training?.Kind];
    const active=route&&!training.Complete;
    const inZone=active&&p.realm===route.realm;
    const gate=inZone&&route.gates[training.Passed];
    const person=inZone&&!gate?route.rescue:null;
    const offset=p.realm==='maan'?MOON_OFFSET:0;
    trainingGate.setEnabled(Boolean(gate));
    if(gate){
      trainingGate.position.set(offset+gate.x,gate.y,gate.z);
      trainingGate.rotation.set(Math.PI/2,gate.yaw||0,0);
      trainingGate.scaling.setAll(gate.radius);
    }
    trainingPerson.setEnabled(Boolean(person));
    if(person){
      trainingPerson.position.set(person.x+offset,person.y,person.z);
      trainingPerson.rotation.y=route.realm==='maan'?-Math.PI/2:Math.PI;
      trainingHiker.setEnabled(route.realm==='');
      trainingAstronaut.setEnabled(route.realm==='maan');
    }
    const range=target=>Math.round(Math.hypot(target.x-p.x,target.y-p.y,target.z-p.z))+' m';
    const status=!route?(state==='vlucht'?'Kies een oefenmissie.':state==='dek'?'Vlucht wordt voorbereid.':'Oefening gepauzeerd.'):
      training.Complete?'Missie voltooid · '+training.Passed+'/'+route.gates.length+' doorgangen en reddingsfoto':
      !inZone?(route.realm?route.approach:'Keer via de kustpoort terug naar het bospad.'):
      gate?('Volgende paarse doorgang '+(training.Passed+1)+'/'+route.gates.length+' · '+range(gate)+(route.realm?' · daal af in de grot':' · volg het bospad')):
      person.name+' · '+range(person)+' · richt je cockpitcamera en druk op F.';
    if(el('training-status').textContent!==status)el('training-status').textContent=status;
    const button=el('training-start');
    button.disabled=state!=='vlucht'||(shared&&!online)||pending?.action==='training'||sending?.action==='training';
    button.hidden=!training?.Passed;
    el('training-type').disabled=button.disabled;
    return Boolean(person);
  }

  function updatePeers(blend) {
    ownTag.setEnabled(ownSlot>=0&&fault!=='telemetrie');
    placeTag(ownTag,pilot.position);
    if(ownSlot>=0)ownTag.write(tagText(ownSlot,true));
    const lead=Math.max(0,Math.min(.3,t-serverT));
    for(const f of latestPeers){
      let peer=peers.get(f.Slot);
      if(!peer){
        const mesh=pilot.clone('Piloot '+(f.Slot+1),null,true);
        mesh.material=peerMaterial;
        mesh.layerMask=EVERYONE;
        mesh.position.set(f.X,f.Y,f.Z);
        mesh.rotation.set(f.Pitch,f.Yaw,f.Roll);
        peer={mesh,pad:box('Dek piloot '+(f.Slot+1),3,.5,3,deckMaterial),tag:nameTag(EVERYONE),propulsion:attachPropulsion(mesh)};
        peers.set(f.Slot,peer);
      }
      const {mesh}=peer;
      const realm=f.Realm||'';
      const visible=f.Mode!=='onbekend'&&realm===p.realm;
      const offset=realm==='maan'?MOON_OFFSET:0;
      mesh.setEnabled(visible);
      if(peer.realm!==realm){mesh.position.set(f.X+offset,f.Y,f.Z);peer.realm=realm;}
      if(f.Mode!=='stil'){
        const moving=f.Mode==='vlucht'?lead:0;
        mesh.position.x+=(f.X+offset+(f.VX||0)*moving-mesh.position.x)*blend;
        mesh.position.y+=(f.Y+(f.VY||0)*moving-mesh.position.y)*blend;
        mesh.position.z+=(f.Z+(f.VZ||0)*moving-mesh.position.z)*blend;
      }
      mesh.rotation.x+=(f.Pitch-mesh.rotation.x)*blend;
      mesh.rotation.y+=turn(f.Yaw-mesh.rotation.y)*blend;
      mesh.rotation.z+=(f.Roll-mesh.rotation.z)*blend;
      if(visible){
        const flying=f.Mode==='vlucht'||f.Mode==='terugkeer';
        peer.propulsion(realm==='maan',flying,flying&&!reduced.matches?t:0,Math.abs(f.VY||0));
      }
      peer.pad.setEnabled(p.realm!=='maan');
      peer.pad.position.set(f.HomeX,waveAt(f.HomeX,f.HomeZ,t)+.25,f.HomeZ);
      peer.tag.setEnabled(visible);
      placeTag(peer.tag,mesh.position);
      peer.tag.write(tagText(f.Slot,false));
    }
    for(const [slot,peer] of peers){
      if(latestPeers.some(f=>f.Slot===slot))continue;
      peer.mesh.dispose();peer.pad.dispose();peer.tag.dispose(false,true);peers.delete(slot);
    }
  }
  function updateWorld(){
    // De golven (duizenden tegels) ~10 keer per seconde, drones en mensen elk beeld.
    const dt=Math.max(0,Math.min(.1,t-lastWorldUpdate));
    lastWorldUpdate=t;
    const slow=t>=nextWorldUpdate||t===0;
    if(slow){
      nextWorldUpdate=t+.095;
      for(let i=0;i<seaTiles.length;i++){
        const {x,z}=seaTiles[i];
        paintWater(i,x,z,sea.matrices,sea.colors,t);
      }
      sea.mesh.thinInstanceBufferUpdated('matrix');
      sea.mesh.thinInstanceBufferUpdated('color');
    }
    const humanPilots=latestPeers.filter(peer=>peer.Mode!=='onbekend'&&peer.Realm!=='maan').map(peer=>({x:peer.X,y:peer.Y,z:peer.Z,
      vx:peer.VX,vz:peer.VZ,priority:peer.Mode==='vlucht'||peer.Mode==='terugkeer'}));
    if(state!=='onbekend')humanPilots.push({...p,priority:state==='vlucht'||state==='terugkeer'});
    if(slow)worldChunks.update(p,t,worldSeed);
    const emergencies=state==='dek'?[]:targets.filter(target=>!found.has(target.id)&&needsHelp(target,t,roundAt));
    const smart=agents<=12;
    const badWeather=weatherActive(weather,t);
    // Ballonnen en meeuwen tellen voor de AI-drones mee als verkeer dat ze ontwijken.
    airHazards.length=0;
    for(const b of balloonsNear(t,shown.x,shown.z))airHazards.push({x:b.x,y:b.y,z:b.z,vx:0,vz:0,kind:'ballon'});
    for(const b of birdsNear(t,shown.x,shown.z))airHazards.push({x:b.x,y:b.y,z:b.z,vx:0,vz:0,kind:'meeuwen'});
    const traffic=smart?[...humanPilots,...routes,...airHazards]:humanPilots;
    if(!smart)stepSwarm(routes,t,dt,humanPilots,airHazards,(x,z)=>waveAt(x,z,t),badWeather);
    for(let i=0;i<agents;i++){
      const route=routes[i];
      if(smart)stepAutonomousDrone(route,t,dt,traffic,emergencies,terrainAt,coastHeight,badWeather);
      // Neus in de vliegrichting en kantelen met de versnelling, zoals een echte quadcopter.
      B.Quaternion.RotationYawPitchRollToRef(route.yaw||0,route.pitch||0,route.roll||0,poseRotation);
      poseAt.set(route.x,route.y,route.z);
      B.Matrix.ComposeToRef(poseScale,poseRotation,poseAt,poseMatrix);
      poseMatrix.copyToArray(matrices,16*i);
    }
    fleet.thinInstanceBufferUpdated('matrix');
    coast.update(t,found,targets,roundAt);
    // Meeuwen schrikken van elke drone in de buurt: de eigen, die van andere spelers en de AI-drones.
    nearbyDrones.length=0;
    if(state!=='onbekend')nearbyDrones.push(shown);
    for(const peer of peers.values())nearbyDrones.push(peer.mesh.position);
    for(let i=0;i<agents;i++){const n=16*i;nearbyDrones.push({x:matrices[n+12],y:matrices[n+13],z:matrices[n+14]});}
    hazardReport=hazards.update(t,nearbyDrones,dt,shown);
    // Strandgasten stappen opzij voor een lage drone en kijken op naar een drone in de buurt.
    for(const walker of walkers)stepBeachVisitor(walker,t,dt,walkers,emergencies,weather.Kind==='regen',nearbyDrones);
    visitors.update(t);
    if(!slow||!el('swarm-tools').open)return;
    const report=smart?routes.slice(0,6).map((route,i)=>(i===0?'Reddingsdrone':'Drone '+(i+1))+' '+route.task).join(' · '):agents+' drones: '+swarmReport(routes);
    const decisions=el('civilian-decisions');
    if(decisions.textContent!==report)decisions.textContent=report;
    const groups=new Map();
    for(const walker of walkers)groups.set(walker.task,(groups.get(walker.task)||0)+1);
    for(const task of hazardReport.kids)groups.set('kind '+task,(groups.get('kind '+task)||0)+1);
    const visitorsReport=[...groups].map(([task,count])=>count+'× '+task).join(' · ')+' · '+hazardReport.balloons+' ballonnen in de lucht';
    if(el('visitor-decisions').textContent!==visitorsReport)el('visitor-decisions').textContent=visitorsReport;
  }

  let started=false, lastRender=0;
  function render(){
    const now=performance.now();
    if(now-lastRender<6)return;
    const dt=lastRender?Math.min(.06,(now-lastRender)/1000):0;
    lastRender=now;
    if(state!=='stil'){
      if(!shared)t+=dt;
      else{
        // Eigen klok tussen twee serverstanden, zacht bijgestuurd naar de serverklok.
        const est=serverT+Math.min(.35,(now-serverAt)/1000);
        t=Math.abs(est-t)>.6?est:t+dt+(est-t-dt)*Math.min(1,dt*5);
      }
    }
    const moon=p.realm==='maan', offset=moon?MOON_OFFSET:0;
    if(!moon)updateRadio();
    const badWeather=!moon&&weatherActive(weather,t), strength=moon?0:weatherStrength(weather,t);
    if(!shared&&moon&&(state==='vlucht'||state==='terugkeer')){
      const landing=state==='terugkeer';
      const previous={x:p.x,y:p.y,z:p.z};
      if(advanceMoon(p,landing?{x:0,y:0,z:0,yaw:0}:flightInput(),dt,landing,t))state='geland';
      if(!landing)advanceTraining(p.training,previous,p);
    }else if(!shared&&state==='vlucht'){
      const previous={x:p.x,y:p.y,z:p.z};
      advancePilot(p,flightInput(),dt,t,targets,agents<=12?routes:[],waveAt);
      advanceTraining(p.training,previous,p);
      for(let index=0;index<objectiveRings.length;index++){
        const ring=objectiveRings[index];
        if(!crossedRing(ring,previous,p))continue;
        const serial=objectiveSerial+1;
        objectiveRings[index]=spawnRingObjective(objectiveOptions(ring.id,serial,p.x,p.z,activeObjectives(0,ring.id)));
        objectiveSerial=serial;ringsCollected++;
        showFound([...found]);
        break;
      }
    }
    if(!shared&&!moon&&state==='terugkeer'&&returnToDeck(p,dt,t,targets,waveAt,5-1.6*strength))state='geland';
    pad.position.set(ownHomeX,waveAt(ownHomeX,ownHomeZ,t)+.25,ownHomeZ);
    if(!moon)distantSea.position.set(p.x,-2.5,p.z);
    if(state==='dek'){p.y=pad.position.y+.55;p.gap=.8;}
    scene.clearColor=moon?space:badWeather?storm:sky;
    scene.fogEnabled=!moon;
    light.intensity=1.15-.48*strength;
    el('rain').hidden=moon||weather.Kind!=='regen';
    // Getoonde stand: in de multiplayer vooruitgerekend met de snelheid en zacht bijgestuurd.
    const lead=shared&&state==='vlucht'?Math.max(0,Math.min(.3,t-serverT)):0;
    const goalX=p.x+(p.vx||0)*lead, goalY=p.y+(p.vy||0)*lead, goalZ=p.z+(p.vz||0)*lead;
    const follow=!shared||cameraSnap||Math.hypot(goalX-shown.x,goalY-shown.y,goalZ-shown.z)>8?1:1-Math.exp(-14*dt);
    shown.x+=(goalX-shown.x)*follow;shown.y+=(goalY-shown.y)*follow;shown.z+=(goalZ-shown.z)*follow;
    shown.pitch+=((p.pitch||0)-shown.pitch)*follow;
    shown.roll+=((p.roll||0)-shown.roll)*follow;
    shown.yaw+=turn((p.yaw||0)-shown.yaw)*follow;
    pilot.position.set(shown.x+offset,shown.y,shown.z);
    pilot.rotation.set(shown.pitch,shown.yaw,shown.roll);
    const showCockpit=firstPerson&&!overview;
    pilot.setEnabled(fault!=='telemetrie');
    const flying=state==='vlucht'||state==='terugkeer';
    updatePropulsion(moon,flying,flying&&!reduced.matches?t:0,Math.abs(p.vy||0)+Math.hypot(p.vx||0,p.vz||0)*.25);
    const warning=state==='vlucht'&&(p.warning||p.alertIn>0||p.dodging==='arena');
    mark.material.emissiveColor=warning?heightWarn:heightOK;
    mark.visibility=warning&&!reduced.matches&&t%1>.5?.25:1;

    const sin=Math.sin(shown.yaw), cos=Math.cos(shown.yaw);
    if(overview){
      goal.set(offset-29,38,-43);
      look.set(offset,1,moon?16:6);
    }else if(moon&&!showCockpit){
      let behindX=shown.x-3.8*sin, behindZ=shown.z-3.8*cos, above=shown.y+1.25;
      if(moonBlocked(behindX,above,behindZ)){
        behindX=shown.x;behindZ=shown.z;above=shown.y+.12;
      }
      goal.set(offset+behindX,above,behindZ);
      look.set(offset+shown.x+3.4*sin,shown.y-.3,shown.z+3.4*cos);
    }else if(!showCockpit){
      let behindX=shown.x-5.3*sin, behindZ=shown.z-5.3*cos;
      let above=Math.max(shown.y+2,surface(behindX,behindZ,t,waveAt)+1.1);
      if((shown.z>60&&shown.z<72&&Math.abs(shown.x)<3&&shown.y<9)||flightBlocked(behindX,above,behindZ)){
        behindX=shown.x-2.8*sin;behindZ=shown.z-2.8*cos;
        above=Math.max(shown.y+1.05,surface(behindX,behindZ,t,waveAt)+1.1);
        if(flightBlocked(behindX,above,behindZ)){
          behindX=shown.x;behindZ=shown.z;above=shown.y;
        }
      }
      goal.set(behindX,above,behindZ);
      look.set(shown.x+3.4*sin,shown.y-.65,shown.z+3.4*cos);
    }
    const blend=cameraSnap?1:1-Math.exp(-7*dt);
    const cockpitInset=!overview&&!showCockpit&&fault!=='telemetrie'&&inset;
    if(showCockpit||cockpitInset)refreshCockpit();
    if(showCockpit){
      cockpit.viewport=FULL_VIEW;
      useCameras(cockpit);
    }else{
      B.Vector3.LerpToRef(camera.position,goal,blend,camera.position);
      if(!overview&&(moon?moonBlocked(camera.position.x-offset,camera.position.y,camera.position.z):
        flightBlocked(camera.position.x,camera.position.y,camera.position.z)))camera.position.copyFrom(goal);
      B.Vector3.LerpToRef(view,look,blend,view);
      camera.setTarget(view);
      // Het cockpitbeeld loopt linksonder mee als klein venster.
      cockpit.viewport=pipView;
      if(!cockpitInset)useCameras(camera);
      else useCameras(camera,cockpit);
    }
    el('pip').hidden=!cockpitInset;
    cameraSnap=false;
    updatePeers(1-Math.exp(-14*dt));
    laptopBeep();
    if(!moon)updateWorld();
    updateArena(t,moon,reduced.matches);
    updateSearch(dt);
    const trainingPhoto=showTraining();
    const ready=showCockpit&&state==='vlucht'&&Boolean(photoTarget());
    el('alarm').classList.toggle('warn',warning);
    const causes={regen:'Regen',wind:'Windstoot',batterij:'Lage batterij',verbinding:'Verbinding weg',zenderbereik:'Buiten zenderbereik'};
    const labels={dek:badWeather?'Opstijgen geblokkeerd · weer':latestPeers.length>=8?'Wacht op een vrij dek':'Vlucht wordt voorbereid',stil:'Noodstop actief',terugkeer:(causes[fault]?causes[fault]+' · ':'')+(moon?'Automatische maanlanding':p.assisted?'Ontwijkt obstakel op terugweg':p.trafficLimit?'Wacht op vrij traject':'Terug naar je dek'),
      geland:moon?'Geland op de maan':'Geland op je dek',onbekend:'Telemetrie weg · positie onbekend'};
    const flightLabel=p.dodging==='arena'?'Arena · ontwijkt voorspelde botsing':p.intervening?'Hoogtebeveiliging grijpt in':p.alertIn>0
      ? 'Hoogtegrens over '+p.alertIn.toFixed(1).replace('.',',')+' s'
      : p.radioLimit?'Grens van het zenderbereik':p.trafficLimit?'Remt voor een andere drone'
      : p.warning?'Lage vrije hoogte':p.dodging?'Ontwijkt '+(p.dodging==='ballon'?'een ballon':'meeuwen')
      : p.assisted?'Vlieghulp grijpt in':keys.has('boost')?'Boost actief':'Vrije vlucht';
    if(stopReason)labels.stil='Noodstop · '+stopReason;
    const label=shared&&!online?'Geen verbinding':labels[state]||flightLabel;
    if(el('alarm').textContent!==label)el('alarm').textContent=label;
    const meter=fault==='telemetrie'?'—':p.gap.toFixed(1).replace('.',',')+' m';
    if(el('meter').textContent!==meter)el('meter').textContent=meter;
    const signal=({x,z})=>Math.max(0,Math.round(100*(1-Math.hypot(p.x-x,p.z-z)/RADIO.range)));
    const radio=moon?'Maanrelais '+Math.max(0,Math.round(100*(1-Math.hypot(p.x,p.z)/MOON_RANGE)))+'%':
      'Water '+signal(p.radios.water)+'% · Land '+signal(p.radios.land)+'%';
    if(el('radio').textContent!==radio)el('radio').textContent=radio;
    const weatherText=moon?(p.y<0?'Onder het maanoppervlak':'Maanoppervlak')+' · Stuwmotoren':
      !badWeather?'Rustig weer':weather.Kind==='regen'?'Regen · vertrek geblokkeerd':'Windstoot · vertrek geblokkeerd';
    if(el('weather').textContent!==weatherText)el('weather').textContent=weatherText;
    el('reticle').hidden=state!=='vlucht'||!showCockpit;
    el('reticle').classList.toggle('ready',ready);
    const starting=['start','reset'].includes(pending?.action)||['start','reset'].includes(sending?.action);
    const fly=el('fly');
    fly.disabled=connecting||badWeather||state!=='dek'||(shared&&(!online||starting||latestPeers.length>=8));
    fly.hidden=state!=='dek'||autoLaunch||starting;
    if(autoLaunch&&!fly.disabled)start(true);
    const stopButton=el('kill');
    const stopLabel=state==='stil'?(shared&&!canResume?'Noodstop vergrendeld':'Herstart (Spatie)'):'■ Noodstop';
    stopButton.disabled=shared&&state==='stil'&&(!canResume||!online||pending?.action==='resume'||sending?.action==='resume');
    if(stopButton.textContent!==stopLabel)stopButton.textContent=stopLabel;
    setVoiceEnabled(state==='vlucht'&&(!shared||online)&&pending?.action!=='stop'&&sending?.action!=='stop');
    el('relocate-radio').disabled=moon||connecting||state!=='vlucht'||(shared&&!online)||pending?.action==='relocate'||sending?.action==='relocate';
    const radioLabel='Verzet '+(Number.isFinite(coastHeight(p.x,p.z))?'landzender':'waterzender')+' hier';
    if(el('relocate-radio').textContent!==radioLabel)el('relocate-radio').textContent=radioLabel;
    const gate=moon?MOON_GATE:EARTH_GATE;
    const gateDistance=Math.ceil(Math.hypot(p.x-gate.x,p.y-gate.y,p.z-gate.z));
    const museumReady=nearMuseumGate(p);
    const gateReady=nearMoonGate(p)||museumReady;
    const gateLabel=museumReady?'Museumpoort (G)':(moon?'Kustpoort':'Maanpoort')+(gateReady?' (G)':' · '+gateDistance+' m');
    el('portal').disabled=!gateReady||state!=='vlucht'||(!museumReady&&shared&&!online)||pending?.action==='portal'||sending?.action==='portal';
    if(el('portal').textContent!==gateLabel)el('portal').textContent=gateLabel;
    el('earth-objectives').hidden=moon;
    el('moon-objective').hidden=!moon;
    if(moon){
      const {kind,dodge}=arenaAt(t);
      const distance=Math.round(Math.hypot(p.x-MOON_ARENA.x,p.z-MOON_ARENA.z));
      const arenaText='Arena '+distance+' m · '+(dodge>.4?'verdediger wijkt uit':kind==='zwaard'?'zwaardduel':kind==='trap'?'Titanrobot trapt':'Maanreus zwaait');
      if(el('arena-info').textContent!==arenaText)el('arena-info').textContent=arenaText;
    }
    el('size').disabled=shared?!canReset:state!=='dek';
    el('again').disabled=shared&&!canReset;
    el('trigger-fault').disabled=state!=='vlucht'||(shared&&!online);
    el('photo').disabled=(moon&&!trainingPhoto)||el('trigger-fault').disabled||overview;
    scene.render();
    if(!started){started=true;el('sea-loading').hidden=true;el('sea-hud').hidden=false;}
  }
  engine.runRenderLoop(()=>{
    try{
      render();
    }catch(error){
      console.error(error);
      engine.stopRenderLoop();
      el('fly').disabled=true;
      el('sea-loading').hidden=false;
      el('sea-loading').textContent='De weergave is gestopt. Herlaad Getij om opnieuw te verbinden.';
    }
  });
  window.addEventListener('resize',resize);
  if(connecting)synchronize();
}

window.addEventListener('load',async()=>{
  try{
    const script=document.createElement('script');
    script.src=new URL('../vendor/babylon-8.0.0.js',import.meta.url).href;
    await new Promise((resolve,reject)=>{
      script.onload=resolve;
      script.onerror=()=>reject(new Error('De Getij-server leverde Babylon.js niet.'));
      document.head.append(script);
    });
    launch(window.BABYLON);
  }catch(error){
    console.error(error);
    el('fly').disabled=true;
    el('sea-loading').textContent=window.BABYLON
      ? 'De reddingsmissie kon niet starten. Controleer WebGL en herlaad.'
      : 'Babylon.js kon niet laden. Controleer of de Getij-server bereikbaar is en herlaad.';
  }
});
