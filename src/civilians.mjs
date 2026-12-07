import {COAST_BOUNDS,SHORE_Z,coastHeight} from './coast.mjs';

const tau=2*Math.PI;
const dockRadius=12;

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
  function update(t){
    for(let i=0;i<routes.length;i++){
      const {coastX,coastZ,phase}=routes[i], m=i*16;
      const pace=.29+(i%5)*.045;
      const path=phase+t*pace;
      const x=Math.max(COAST_BOUNDS.minX,Math.min(COAST_BOUNDS.maxX,coastX+Math.cos(path)*.65));
      const z=coastZ+Math.sin(path)*.2;
      matrix[m]=matrix[m+5]=matrix[m+10]=.7;
      matrix[m+12]=x;matrix[m+13]=coastHeight(x,z);matrix[m+14]=z;matrix[m+15]=1;
    }
    people.thinInstanceBufferUpdated('matrix');
  }
  update(0);
  return {update,dispose:()=>people.dispose(false,true)};
}
