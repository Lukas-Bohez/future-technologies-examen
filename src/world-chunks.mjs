import {coastHeight,isStarterTile,starterSeam,starterSurface} from './coast.mjs';
import {isStarterFeature,proceduralBiome,proceduralFeature,proceduralHash,proceduralSolids,proceduralTreesIn,proceduralVariation} from './procedural-world.mjs';

const CHUNK_SIZE=64,NEAR_CELL_SIZE=2,FAR_CELL_SIZE=8;
const colors={
  strand:[.78,.7,.5],
  woestijn:[.83,.56,.27],
  gebergte:[.46,.49,.5],
  bos:[.27,.48,.25],
  grasland:[.48,.61,.32],
};
// Kleur van de rand van het startgebied, zodat de naad ook van kleur vloeiend is.
const edgeColors={zee:colors.strand,zand:[.93,.84,.6],duin:[.83,.8,.52],gras:[.42,.66,.33],rots:[.52,.55,.58]};

function groundColor(x,z,seed){
  const far=colors[proceduralBiome(x,z,seed)]||colors.grasland;
  const {ex,ez,weight}=starterSeam(x,z);
  if(weight>=1)return far;
  const near=edgeColors[starterSurface(ex,ez)];
  return far.map((channel,i)=>near[i]+(channel-near[i])*weight);
}

function setMatrix(buffer,index,x,y,z,sx,sy,sz){
  const offset=index*16;
  buffer.fill(0,offset,offset+16);
  buffer[offset]=sx;buffer[offset+5]=sy;buffer[offset+10]=sz;buffer[offset+15]=1;
  buffer[offset+12]=x;buffer[offset+13]=y;buffer[offset+14]=z;
}

export function buildWorldChunks(B,scene,waveAt){
  const chunks=new Map();
  let centerKey;
  const landMaterial=new B.StandardMaterial('Procedurale biomen',scene);
  landMaterial.diffuseColor=B.Color3.White();landMaterial.specularColor=B.Color3.Black();
  const waterMaterial=new B.StandardMaterial('Procedurale zee',scene);
  waterMaterial.diffuseColor=B.Color3.White();waterMaterial.specularColor=B.Color3.Black();
  const featureMaterials={
    trunk:new B.StandardMaterial('Boomstammen',scene),
    leaves:new B.StandardMaterial('Boomkruinen',scene),
    cactus:new B.StandardMaterial('Cactussen',scene),
    rock:new B.StandardMaterial('Woestijnrotsen',scene),
  };
  featureMaterials.trunk.diffuseColor=B.Color3.FromHexString('#68472b');
  featureMaterials.leaves.diffuseColor=B.Color3.FromHexString('#39733b');
  featureMaterials.cactus.diffuseColor=B.Color3.FromHexString('#3d8060');
  featureMaterials.rock.diffuseColor=B.Color3.FromHexString('#746b5f');
  for(const material of Object.values(featureMaterials))material.specularColor=B.Color3.Black();

  function instanceMesh(name,material,items,animated=false){
    if(!items.length)return null;
    const mesh=B.MeshBuilder.CreateBox(name,{size:1},scene);
    mesh.material=material;mesh.isPickable=false;
    const matrices=new Float32Array(items.length*16),instanceColors=new Float32Array(items.length*4);
    items.forEach((item,index)=>{
      setMatrix(matrices,index,item.x,item.y,item.z,item.sx,item.sy,item.sz);
      instanceColors.set([...item.color,1],index*4);
    });
    mesh.thinInstanceSetBuffer('matrix',matrices,16,!animated);
    mesh.thinInstanceSetBuffer('color',instanceColors,4,true);
    mesh.freezeWorldMatrix();
    return {mesh,matrices};
  }

  function createChunk(cx,cz,seed,cellSize){
    const terrain=[],water=[];
    const local=cellSize===NEAR_CELL_SIZE;
    for(let z=cz*CHUNK_SIZE;z<(cz+1)*CHUNK_SIZE;z+=cellSize){
      for(let x=cx*CHUNK_SIZE;x<(cx+1)*CHUNK_SIZE;x+=cellSize){
        const px=x+cellSize/2-1,pz=z+cellSize/2-1;
        if(isStarterTile(px,pz))continue;
        const height=coastHeight(px,pz);
        if(Number.isFinite(height)){
          const shade=proceduralVariation(px,pz,seed);
          terrain.push({x:px,y:(height-3)/2,z:pz,sx:cellSize,sy:height+3,sz:cellSize,
            color:groundColor(px,pz,seed).map(channel=>Math.min(1,channel*shade))});
        }else{
          water.push({x:px,y:-.4,z:pz,sx:cellSize,sy:.8,sz:cellSize,color:[.035,.33,.46]});
        }
      }
    }
    const features={trunk:[],leaves:[],cactus:[],rock:[]};
    const minX=cx*CHUNK_SIZE,maxX=minX+CHUNK_SIZE,minZ=cz*CHUNK_SIZE,maxZ=minZ+CHUNK_SIZE;
    const placed=proceduralTreesIn(minX,maxX,minZ,maxZ,seed);
    for(let z=Math.floor(minZ/32)-1;z<=Math.floor(maxZ/32);z++){
      for(let x=Math.floor(minX/32)-1;x<=Math.floor(maxX/32);x++){
        const feature=proceduralFeature(x,z,seed);
        if(feature&&feature.x>=minX&&feature.x<maxX&&feature.z>=minZ&&feature.z<maxZ)placed.push(feature);
      }
    }
    for(const feature of placed){
      if(isStarterFeature(feature))continue;
      const ground=coastHeight(feature.x,feature.z);
      if(!Number.isFinite(ground))continue;
      // Elke boom een eigen tint: van lichtgroen loof tot donkere naalden.
      const tint=.82+proceduralHash(Math.round(feature.x*8),Math.round(feature.z*8),seed)/0x100000000*.34;
      for(const {kind,x,z,bottom,top,hx,hz} of proceduralSolids(feature,ground)){
        const color=kind==='leaves'?[tint*.96,tint,tint*.9]:[1,1,1];
        features[kind].push({x,y:(bottom+top)/2,z,sx:hx*2,sy:top-bottom,sz:hz*2,color});
      }
    }
    const land=instanceMesh('Terreinchunk',landMaterial,terrain);
    const waves=instanceMesh('Zeechunk',waterMaterial,water,local);
    const objects=Object.entries(features).map(([kind,items])=>instanceMesh(kind,featureMaterials[kind],items)).filter(Boolean);
    return {land,waves,waterCoords:local?water:[],objects,cellSize};
  }

  function disposeChunk(chunk){
    chunk.land?.mesh.dispose();chunk.waves?.mesh.dispose();
    for(const object of chunk.objects)object.mesh.dispose();
  }

  return {
    update(position,t,seed){
      const cx=Math.floor(position.x/CHUNK_SIZE),cz=Math.floor(position.z/CHUNK_SIZE);
      const key=cx+','+cz;
      if(key!==centerKey){
        centerKey=key;
        const required=new Set();
        for(let dx=-2;dx<=2;dx++)for(let dz=-2;dz<=2;dz++){
          const x=cx+dx,z=cz+dz,id=x+','+z;
          const cellSize=Math.max(Math.abs(dx),Math.abs(dz))<=1?NEAR_CELL_SIZE:FAR_CELL_SIZE;
          required.add(id);
          const current=chunks.get(id);
          if(current?.cellSize===cellSize)continue;
          if(current)disposeChunk(current);
          chunks.set(id,createChunk(x,z,seed,cellSize));
        }
        for(const [id,chunk] of chunks){
          if(!required.has(id)){disposeChunk(chunk);chunks.delete(id);}
        }
      }
      for(const chunk of chunks.values()){
        if(!chunk.waves||!chunk.waterCoords.length)continue;
        chunk.waterCoords.forEach((point,index)=>{
          const wave=waveAt(point.x,point.z,t);
          chunk.waves.matrices[index*16+13]=wave-.4;
        });
        chunk.waves.mesh.thinInstanceBufferUpdated('matrix');
      }
    },
    clear(){
      centerKey=undefined;
      for(const chunk of chunks.values())disposeChunk(chunk);
      chunks.clear();
    },
  };
}
