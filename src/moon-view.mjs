import {BRANCH,EARTH_GATE,MOON_GATE,MOON_OFFSET,TUBE,tubeFloor} from './moon.mjs';
import {MUSEUM_GATE} from './museum-gate.mjs';

export function buildMoonView(B,scene,box,material){
  const stone=material('Maanbasalt','#81818c');
  const dust=material('Maanstof','#bab9bf');
  const caveStone=material('Lavatunnel','#545764');
  const marker=material('Grotverlichting','#9ceaea','#417a90');
  const gateMaterial=material('Poortlicht','#a6f1ff','#5bafc9');
  const gateEdge=material('Poortframe','#29325b','#22234a');
  // de Museumpoort is oranje, zoals de deur naar Getij in het museum
  const museumLight=material('Museumpoortlicht','#ffb46b','#e8641a');
  const museumEdge=material('Museumpoortframe','#5a2a12','#3a1a0a');
  function gate(name,{x,y,z},light=gateMaterial,edge=gateEdge){
    for(const [suffix,diameter,thickness,mat] of [['frame',8,.55,edge],['licht',7.55,.18,light]]){
      const mesh=B.MeshBuilder.CreateTorus(name+' '+suffix,{diameter,thickness,tessellation:12},scene);
      mesh.position.set(x,y,z);
      mesh.rotation.x=Math.PI/2;
      mesh.material=mat;
    }
  }
  gate('Maanpoort op aarde',EARTH_GATE);
  gate('Terugkeerpoort',{...MOON_GATE,x:MOON_GATE.x+MOON_OFFSET});
  gate('Museumpoort',MUSEUM_GATE,museumLight,museumEdge);
  const root=new B.TransformNode('Maanterrein',scene);
  root.position.x=MOON_OFFSET;
  const blocks=[];
  function block(name,w,h,d,mat,x,y,z){
    const mesh=box(name,w,h,d,mat,x,y,z);
    mesh.parent=root;
    blocks.push(mesh);
    return mesh;
  }
  const {halfWidth,start,end,roofStart,roofEnd,roofBottom}=TUBE;
  block('Westvlakte',200-halfWidth,8,400,dust,-(200+halfWidth)/2,-4,0);
  block('Oostvlakte',200-BRANCH.edge,8,400,dust,(200+BRANCH.edge)/2,-4,0);
  const branchWidth=BRANCH.edge-halfWidth, branchX=(BRANCH.edge+halfWidth)/2;
  block('Vlakte voor zijgrot',branchWidth,8,BRANCH.start+200,dust,branchX,-4,(BRANCH.start-200)/2);
  block('Vlakte achter zijgrot',branchWidth,8,200-BRANCH.end,dust,branchX,-4,(BRANCH.end+200)/2);
  block('Westelijke kraterrand',.22,.06,end-start,marker,-halfWidth-.2,.045,(end+start)/2);
  const branchZ=(BRANCH.start+BRANCH.end)/2, branchDepth=BRANCH.end-BRANCH.start;
  block('Dak zijgrot',BRANCH.shaft-halfWidth,-roofBottom,branchDepth,stone,(BRANCH.shaft+halfWidth)/2,roofBottom/2,branchZ);
  block('Vloer zijgrot',branchWidth,8-TUBE.depth,branchDepth,caveStone,branchX,(-8-TUBE.depth)/2,branchZ);
  for(let x=halfWidth+2;x<BRANCH.edge;x+=3){
    block('Baken zijgrot',.32,.19,.3,marker,x,-TUBE.depth+.13,BRANCH.start+.8);
  }
  block('Rand zijschacht',.18,.06,branchDepth,marker,BRANCH.edge+.1,.045,branchZ);
  block('Maanvlakte',2*halfWidth,8,start+200,dust,0,-4,(start-200)/2);
  block('Maanvlakte',2*halfWidth,8,200-end,dust,0,-4,(end+200)/2);
  block('Dak lavatunnel',2*halfWidth,-roofBottom,roofEnd-roofStart,stone,0,roofBottom/2,(roofStart+roofEnd)/2);
  for(let z=start;z<end;z+=2){
    const y=tubeFloor(z);
    block('Tunneltrede',2*halfWidth,8+y,2,caveStone,0,(y-8)/2,z+1);
    if((z-start)%4===0){
      for(const side of [-1,1])block('Grotbaken',.24,.19,.38,marker,side*(halfWidth-.65),y+.14,z+1);
    }
  }
  block('Landingsmarkering',3.3,.04,3.3,stone,-6,.025,-25);
  block('Landingslijn',.16,.06,2.4,marker,-6,.055,-25);
  for(const mat of [stone,dust,caveStone,marker]){
    const meshes=blocks.filter(mesh=>mesh.material===mat);
    // MergeMeshes zet de blokken met hun huidige wereldtransformatie vast.
    for(const mesh of meshes)mesh.computeWorldMatrix(true);
    B.Mesh.MergeMeshes(meshes,true,true)?.freezeWorldMatrix();
  }
  const star=material('Sterren','#c5ccfa','#c5ccfa');
  const stars=[];
  for(let i=0;i<72;i++){
    const angle=i*2.399963;
    const radius=128+(i%6)*12;
    const size=.15+i%4*.07;
    stars.push(box('Ster',size,size,size,star,MOON_OFFSET+Math.cos(angle)*radius,22+i%17*6,Math.sin(angle)*radius));
  }
  B.Mesh.MergeMeshes(stars,true,true)?.freezeWorldMatrix();
}

export function buildPropulsion(B,scene,box,materials){
  const {rotor,engine,flame}=materials;
  return function attach(mesh){
    const blades=[], thrusters=[], exhausts=[];
    for(const x of [-.5,.5])for(const z of [-.7,.7]){
      const blade=box('Draaiend rotorblad',.76,.045,.15,rotor,x,.23,z);
      const nozzle=box('Stuwmotor',.26,.2,.26,engine,x,-.2,z);
      const exhaust=B.MeshBuilder.CreateCylinder('Stuwstraal',{height:.64,diameterTop:.18,diameterBottom:.04,tessellation:4},scene);
      exhaust.position.set(x,-.61,z);
      exhaust.material=flame;
      for(const part of [blade,nozzle,exhaust]){
        part.parent=mesh;
        part.layerMask=mesh.layerMask;
      }
      blades.push(blade);
      thrusters.push(nozzle);
      exhausts.push(exhaust);
    }
    return (moon,flying,time,thrust)=>{
      for(let i=0;i<4;i++){
        blades[i].setEnabled(!moon);
        blades[i].rotation.y=time*(i%2===0?37:-37)+i*.55;
        thrusters[i].setEnabled(moon);
        exhausts[i].setEnabled(moon&&flying);
        exhausts[i].scaling.y=.58+Math.min(1,thrust*.22);
      }
    };
  };
}
