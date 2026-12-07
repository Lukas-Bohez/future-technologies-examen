import {advancePilot,wave,tile,clearance} from './sea-physics.mjs';
const el=id=>document.getElementById(id);
function launch(B){
  if(!B)throw Error('Babylon.js kon niet laden. Controleer je internetverbinding en herlaad.');
  const canvas=el('sea'), engine=new B.Engine(canvas,true,{stencil:false});
  const scene=new B.Scene(engine);
  scene.clearColor=B.Color4.FromHexString('#b1d5d4ff');
  const camera=new B.ArcRotateCamera('Overzicht',-Math.PI/2-.48,1.04,59,new B.Vector3(0,0,0),scene);
  camera.lowerRadiusLimit=25; camera.upperRadiusLimit=94;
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
  let state='dek',t=0,p,matrices,agents=0;
  const keys=new Set();
  function reset(){
    state='dek';t=0;keys.clear();p={x:0,z:0,y:.6,warning:false,gap:.6};
    agents=Number(el('size').value)-1;matrices=new Float32Array(agents*16);
    for(let i=0;i<agents;i++)identity(matrices,i,0,0,0);
    agent.thinInstanceSetBuffer('matrix',matrices,16,false);
    el('size').disabled=false;el('fly').disabled=false;
    el('log').textContent='Start de vlucht en houd Q ingedrukt om de golfbeveiliging te testen.';
  }
  function halt(){
    if(state==='stil')return;
    state='stil';keys.clear();el('fly').disabled=true;el('size').disabled=true;
    el('log').textContent='Noodstop vergrendeld. De simulatie is bevroren. Start een nieuwe oefening om te hervatten.';
  }
  el('kill').onclick=halt;el('again').onclick=reset;el('size').onchange=reset;
  el('fly').onclick=()=>{if(state!=='dek')return;state='vlucht';p.y=4;el('size').disabled=true;el('fly').disabled=true;canvas.focus();};
  const bindings={ArrowUp:'voor',KeyW:'voor',ArrowDown:'achter',KeyS:'achter',ArrowLeft:'links',KeyA:'links',ArrowRight:'rechts',KeyD:'rechts',KeyE:'omhoog',KeyQ:'omlaag'};
  for(const [type,down] of [['keydown',true],['keyup',false]]){
    window.addEventListener(type,e=>{
      if(e.target.tagName==='SELECT'||(e.target.tagName==='BUTTON'&&e.code==='Space'))return;
      if(e.code==='Space'&&down){e.preventDefault();halt();return;}
      const key=bindings[e.code];if(key){e.preventDefault();if(down)keys.add(key);else keys.delete(key);}
    });
  }
  window.addEventListener('blur',()=>keys.clear());
  for(const [key,text] of [['links','←'],['voor','↑'],['achter','↓'],['rechts','→'],['omhoog','Stijg'],['omlaag','Daal']]){
    const b=document.createElement('button');b.textContent=text;b.ariaLabel=key;el('pad').append(b);
    b.onpointerdown=e=>{b.setPointerCapture(e.pointerId);keys.add(key)};
    b.onlostpointercapture=()=>keys.delete(key);
  }
  const reduced=matchMedia('(prefers-reduced-motion: reduce)');
  reset();
  engine.runRenderLoop(()=>{
    const dt=Math.min(.06,engine.getDeltaTime()/1000);
    if(state!=='stil')t+=dt;
    const axis=(a,b)=>Number(keys.has(a))-Number(keys.has(b));
    if(state==='vlucht')advancePilot(p,{x:axis('rechts','links'),z:axis('voor','achter'),y:axis('omhoog','omlaag')},dt,t);
    pad.position.y=wave(0,0,t)+.25;
    if(state==='dek'){p.y=pad.position.y+.55;p.gap=p.y-wave(0,0,t);}
    pilot.position.set(p.x,p.y,p.z);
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
      matrices[n+12]=x;matrices[n+14]=z;matrices[n+13]=wave(x,z,t)+clearance+1+.65*Math.sin(phase+t*.2);
      matrices[n]=matrices[n+5]=matrices[n+10]=.50;
    }
    agent.thinInstanceBufferUpdated('matrix');
    const warning=state==='vlucht'&&p.warning;
    el('alarm').classList.toggle('warn',warning);
    const label=state==='stil'?'Noodstop actief':state==='dek'?'Speler op het dek':warning?'Golf dichtbij · hoogtebeveiliging':'Vrije vlucht';
    if(el('alarm').textContent!==label)el('alarm').textContent=label;
    el('meter').textContent=p.gap.toFixed(1).replace('.',',')+' m';
    scene.render();
  });
  window.addEventListener('resize',()=>engine.resize());
}
window.addEventListener('load',()=>{try{launch(window.BABYLON)}catch(e){el('log').textContent=e.message;}});
