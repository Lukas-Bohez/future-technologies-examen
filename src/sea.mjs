import {advancePilot,returnToDeck,wave,tile,clearance,waterUnderDrone,hullDepth} from './sea-physics.mjs';
import {buildCoast,snapPhoto,PEOPLE} from './coast.mjs';
const el=id=>document.getElementById(id);
function launch(B){
  if(!B)throw Error('Babylon.js kon niet laden. Controleer je internetverbinding en herlaad.');
  const canvas=el('sea'), engine=new B.Engine(canvas,true,{stencil:false});
  const scene=new B.Scene(engine);
  scene.clearColor=B.Color4.FromHexString('#b1d5d4ff');
  const camera=new B.ArcRotateCamera('Overzicht',-Math.PI/2-.48,1.04,59,new B.Vector3(0,0,0),scene);
  camera.lowerRadiusLimit=25; camera.upperRadiusLimit=110;
  const light=new B.HemisphericLight('Daglicht',new B.Vector3(-.4,1,-.3),scene);
  light.intensity=1.15;
  function material(name,color){
    const m=new B.StandardMaterial(name,scene);m.diffuseColor=B.Color3.FromHexString(color);
    m.specularColor=B.Color3.Black();return m;
  }
  function box(name,w,h,d,mat){
    const mesh=B.MeshBuilder.CreateBox(name,{width:w,height:h,depth:d},scene);mesh.material=mat;return mesh;
  }
  // Dezelfde tegelfunctie stuurt de zichtbare golf en de hoogtemeter aan.
  const side=37, cells=side*side, water=new Float32Array(cells*16), colors=new Float32Array(cells*4);
  const sea=box('Watervoxels',tile,7,tile,material('Water','#ffffff'));
  function identity(buffer,i,x,y,z){
    const n=i*16;buffer[n]=buffer[n+5]=buffer[n+10]=buffer[n+15]=1;
    buffer[n+12]=x;buffer[n+13]=y;buffer[n+14]=z;
  }
  for(let i=0;i<cells;i++){
    const x=(i%side-18)*tile,z=(Math.floor(i/side)-18)*tile;
    identity(water,i,x,-3.5,z);
  }
  sea.thinInstanceSetBuffer('matrix',water,16,false);
  sea.thinInstanceSetBuffer('color',colors,4,false);
  sea.alwaysSelectAsActiveMesh=true;
  const hull=material('Romp','#ff733c'),rotor=material('Rotoren','#16323a');
  const parts=[box('Romp',1.25,.48,.8,hull),box('Arm links',.18,.14,1.6,rotor),box('Arm rechts',.18,.14,1.6,rotor)];
  parts[1].position.x=-.5;parts[2].position.x=.5;
  for(const x of [-.5,.5])for(const z of [-.7,.7]){
    const blade=box('Rotor',.7,.09,.32,rotor);blade.position.set(x,.16,z);parts.push(blade);
  }
  const pilot=B.Mesh.MergeMeshes(parts,true,true,undefined,false,true);
  const agent=pilot.clone('Autonome zwerm');agent.makeGeometryUnique();agent.alwaysSelectAsActiveMesh=true;
  const fleetMat=material('Zwerm','#c0d8c8');agent.material=fleetMat;
  const mark=box('Alarmlicht',.48,.3,.45,material('Lamp','#fff29a'));mark.parent=pilot;mark.position.y=.36;
  const pad=box('Drijvend dek',3,.5,3,material('Dek','#cfac72'));
  // De kust hoort bij dezelfde wereld: strand, duinen, bos en vuurtoren aan de noordkant.
  const coast=buildCoast(B,scene,{wave});
  let state='dek',t=0,p,matrices,agents=0,fault='',rescued=new Set();
  const keys=new Set();
  function reset(){
    state='dek';t=0;keys.clear();p={x:0,z:0,y:.6,warning:false,gap:.6};
    fault='';rescued=new Set();
    agents=Number(el('size').value)-1;matrices=new Float32Array(agents*16);
    for(let i=0;i<agents;i++)identity(matrices,i,0,0,0);
    agent.thinInstanceSetBuffer('matrix',matrices,16,false);
    el('size').disabled=false;el('fly').disabled=false;
    el('log').textContent=`Start de vlucht. ${PEOPLE.length} mensen wachten op hulp: zoek de rode bakens en druk F voor een foto.`;
  }
  function halt(){
    if(state==='stil')return;
    state='stil';keys.clear();el('fly').disabled=true;el('size').disabled=true;
    el('log').textContent='Noodstop vergrendeld. De simulatie is bevroren. Start een nieuwe oefening om te hervatten.';
  }
  let shared=false, online=false, operator=false, revision=0, pending=null;
  const client=Array.from(crypto.getRandomValues(new Uint32Array(4)),n=>n.toString(16)).join('-');
  const axis=(a,b)=>Number(keys.has(a))-Number(keys.has(b));
  function order(action){
    if(!online)return;
    if(pending?.action==='stop')return;
    pending={action,n:Number(el('size').value),revision,fault:el('sea-fault').value};
  }
  function stop(){if(shared)order('stop');else halt();}
  el('kill').onclick=stop;
  el('trigger-fault').onclick=()=>{
    if(state!=='vlucht')return;
    if(shared){order('fault');return;}
    fault=el('sea-fault').value;
    state=fault==='telemetrie'?'onbekend':'terugkeer';
    keys.clear();
  };
  el('again').onclick=el('size').onchange=()=>shared?order('reset'):reset();
  el('fly').onclick=()=>{if(state!=='dek')return;canvas.focus();if(shared){order('start');return;}state='vlucht';p.y=4;el('size').disabled=true;el('fly').disabled=true;};
  function photo(){
    if(state!=='vlucht')return;
    el('log').textContent=snapPhoto(p,PEOPLE,t,wave,rescued).message;
  }
  const bindings={z:'voor',s:'achter',q:'links',d:'rechts',e:'omhoog',a:'omlaag',
    arrowup:'pitch-voor',arrowdown:'pitch-achter',arrowleft:'draai-links',arrowright:'draai-rechts'};
  function flightInput(){
    return {x:axis('rechts','links'),y:axis('omhoog','omlaag'),z:axis('voor','achter')||
      .5*axis('pitch-voor','pitch-achter'),yaw:axis('draai-rechts','draai-links')};
  }
  for(const [type,down] of [['keydown',true],['keyup',false]]){
    window.addEventListener(type,e=>{
      if(e.target.tagName==='SELECT'||(e.target.tagName==='BUTTON'&&e.code==='Space'))return;
      if(e.code==='Space'&&down){e.preventDefault();stop();return;}
      if(e.code==='KeyF'){e.preventDefault();if(down&&!e.repeat)photo();return;}
      const key=bindings[e.key.toLowerCase()];if(key){e.preventDefault();if(down)keys.add(key);else keys.delete(key);}
    });
  }
  window.addEventListener('blur',()=>keys.clear());
  const shutter=document.createElement('button');shutter.textContent='Foto';shutter.onclick=photo;
  for(const [key,text] of [['links','←'],['voor','↑'],['achter','↓'],['rechts','→'],['omhoog','Stijg'],['omlaag','Daal']]){
    const b=document.createElement('button');b.textContent=text;b.ariaLabel=key;el('pad').append(b);
    b.onpointerdown=e=>{b.setPointerCapture(e.pointerId);keys.add(key)};
    b.onlostpointercapture=()=>keys.delete(key);
  }
  el('pad').append(shutter);
  const reduced=matchMedia('(prefers-reduced-motion: reduce)');
  const daylight=B.Color4.FromHexString('#b1d5d4ff');
  const overcast=B.Color4.FromHexString('#738694ff');
  reset();
  scene.onAfterRenderObservable.addOnce(()=>{
    el('sea-loading').hidden=true;
    el('sea-hud').hidden=false;
  });
  function receive(f){
    if(revision!==f.Revision||f.Mode!=='vlucht')operator=false;
    revision=f.Revision;
    if(agents!==f.N-1){el('size').value=String(f.N);reset();}
    el('size').value=String(f.N);
    state=f.Mode;t=f.T;fault=f.Fault||'';p={x:f.X,y:f.Y,z:f.Z,gap:f.Gap,warning:f.Warning,near:f.Near,pitch:f.Pitch,roll:f.Roll,yaw:f.Yaw};
    el('size').disabled=el('fly').disabled=state!=='dek';
    const role=operator?'Piloot':'Meekijker';
    el('log').textContent=state==='verbinding weg'?'Pilootverbinding weg. Oefening vergrendeld.':
      state==='dek'?'Gedeelde zee · Start vlucht om piloot te worden.':role+' · Gedeelde zee. Elk scherm kan de noodstop bedienen.';
  }
  async function synchronize(){
    const cmd=pending;pending=null;
    const move=operator&&state==='vlucht'?{action:'input',revision,...flightInput()}:null;
    const payload=cmd||move;
    try {
      const options=payload?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({...payload,client})}:{};
      const response=await fetch('./api/sea',{...options,cache:'no-store',signal:AbortSignal.timeout(1500)});
      if(response.status===409){operator=false;return;}
      if(!response.ok)throw Error();
      const f=await response.json();online=true;
      if(cmd?.action==='start')operator=true;
      receive(f);
    }catch{online=false;keys.clear();el('fly').disabled=true;el('log').textContent='Serververbinding onderbroken · laatste meting zichtbaar.';}
    finally{setTimeout(synchronize,90);}
  }
  async function discover(){
    // Statische hosting heeft geen gezamenlijke vluchtserver. Op GitHub Pages vragen we het
    // zelfs niet: dat gaf enkel een 404 in de console.
    if(location.hostname.endsWith('github.io'))return;
    try{
      const response=await fetch('./api/sea',{cache:'no-store',signal:AbortSignal.timeout(1500)});
      if(!response.ok)return;
      const f=await response.json();if(!Array.isArray(f)&&f.Mode&&Number.isInteger(f.Revision)){
        shared=online=true;receive(f);synchronize();
      }
    }catch{/* De zelfstandige zee is al gestart. */}
  }
  discover();
  engine.runRenderLoop(()=>{
    const dt=Math.min(.06,engine.getDeltaTime()/1000);
    if(!shared&&['dek','vlucht','terugkeer'].includes(state))t+=dt;
    if(!shared&&state==='vlucht')advancePilot(p,flightInput(),dt,t);
    if(!shared&&state==='terugkeer'&&returnToDeck(p,dt,t))state='geland';
    pad.position.y=wave(0,0,t)+.25;
    scene.clearColor=fault==='regen'||fault==='wind'?overcast:daylight;
    if(state==='dek'){p.y=pad.position.y+.55;p.gap=p.y-wave(0,0,t);}
    pilot.position.set(p.x,p.y,p.z);
    // Het overzicht schuift mee met je drone, zodat je ook het strand en het bos bereikt.
    const follow=1-Math.exp(-2*dt);
    camera.target.x+=(p.x-camera.target.x)*follow;camera.target.z+=(p.z-camera.target.z)*follow;
    coast.update(t,rescued);
    pilot.rotation.set(p.pitch||0,p.yaw||0,p.roll||0);
    pilot.setEnabled(fault!=='telemetrie');
    mark.material.emissiveColor=p.warning?new B.Color3(1,.15,.01):new B.Color3(.15,.55,.3);
    mark.visibility=p.warning&&!reduced.matches&&t%1>.5?.25:1;
    for(let i=0;i<cells;i++){
      const n=i*16,h=wave(water[n+12],water[n+14],t);water[n+13]=h-3.5;
      const k=i*4,crest=h>=1.8;
      colors[k]=crest?.56:.045;colors[k+1]=crest?.86:.40+.05*h;colors[k+2]=crest?.87:.50+.04*h;colors[k+3]=1;
    }
    sea.thinInstanceBufferUpdated('matrix');sea.thinInstanceBufferUpdated('color');
    const cols=Math.ceil(Math.sqrt(agents));
    for(let i=0;i<agents;i++){
      const n=16*i, phase=i*2.4;
      const x=((i%cols+.5)/cols-.5)*53+Math.cos(t*.32+phase)*.45;
      const z=((Math.floor(i/cols)+.5)/cols-.5)*53+Math.sin(t*.32+phase)*.45;
      matrices[n+12]=x;matrices[n+14]=z;matrices[n+13]=waterUnderDrone(x,z,t,.5)+hullDepth*.5+clearance+1+.65*Math.sin(phase+t*.2);
      matrices[n]=matrices[n+5]=matrices[n+10]=.50;
    }
    agent.thinInstanceBufferUpdated('matrix');
    const warning=state==='vlucht'&&p.warning;
    el('alarm').classList.toggle('warn',warning);
    el('trigger-fault').disabled=state!=='vlucht'||(shared&&!online);
    const faults={wind:'Windstoot',regen:'Regenbui',batterij:'Lage batterij',verbinding:'Pilootverbinding weg'};
    const labels={'verbinding weg':'Vlucht vergrendeld',stil:'Noodstop actief',dek:'Speler op het dek',
      terugkeer:(faults[fault]||'Storing')+' · terug naar het dek',geland:'Geland op het dek',
      onbekend:'Telemetrie weg · positie onbekend'};
    const near={land:'Obstakel dichtbij · hoogtebeveiliging',persoon:'Persoon onder je · afstand houden'}[p.near]||'Golf dichtbij · hoogtebeveiliging';
    const label=shared&&!online?'Geen verbinding':labels[state]||(warning?near:'Vrije vlucht');
    if(el('alarm').textContent!==label)el('alarm').textContent=label;
    const meter=(fault==='telemetrie'?'—':p.gap.toFixed(1).replace('.',',')+' m')+` vrij · gered ${rescued.size}/${PEOPLE.length}`;
    if(el('meter').textContent!==meter)el('meter').textContent=meter;
    scene.render();
  });
  window.addEventListener('resize',()=>engine.resize());
}
window.addEventListener('load',()=>{
  try{
    launch(window.BABYLON);
  }catch(error){
    console.error(error);
    el('fly').disabled=true;
    el('sea-loading').textContent=window.BABYLON
      ? 'De 3D-weergave kon niet starten. Controleer of WebGL beschikbaar is en herlaad.'
      : 'Babylon.js kon niet laden. Controleer je internetverbinding en herlaad.';
  }
});
