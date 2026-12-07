export const PERSON_HEIGHT=1.8;
export const SWIMMER_HEIGHT=.5;

const palette={
  skin:[.83,.6,.44],hair:[.24,.15,.13],eye:[.11,.11,.14],
  shirt:[.86,.24,.14],trim:[.98,.83,.44],pants:[.2,.3,.43],shoe:[.16,.19,.26],
  helmet:[.83,.89,.92],visor:[.22,.52,.65]
};

// Eén mesh met vertexkleuren per persoonstype, klaar om goedkoop te instantiëren.
export function voxelPerson(B,scene,name,pose,colors={}){
  const swatch={...palette,...colors}, parts=[];
  function block(kind,w,h,d,x,y,z,pitch=0,roll=0){
    const mesh=B.MeshBuilder.CreateBox(name+' '+kind,{width:w,height:h,depth:d},scene);
    mesh.position.set(x,y,z);
    mesh.rotation.set(pitch,0,roll);
    const data=new Float32Array(mesh.getTotalVertices()*4);
    const color=swatch[kind];
    for(let i=0;i<data.length;i+=4){data.set(color,i);data[i+3]=1;}
    mesh.setVerticesData(B.VertexBuffer.ColorKind,data);
    parts.push(mesh);
  }
  if(pose==='buried'){
    for(const side of [-1,1]){
      block('pants',.17,.54,.19,side*.17,.1,.02,.4,side*.17);
      block('shoe',.18,.17,.29,side*.22,.36,.15,.24,side*.14);
    }
  }else if(pose==='swim'){
    block('shirt',.46,.3,.35,0,-.015,0,.26);
    block('trim',.22,.12,.08,0,.075,.19);
    block('skin',.29,.29,.27,0,.34,.03);
    block('hair',.3,.085,.29,0,.455,.015);
    for(const side of [-1,1]){
      block('eye',.041,.039,.025,side*.065,.36,.17);
      block('skin',.115,.42,.13,side*.31,.19,.09,-.28,side*.65);
      block('skin',.13,.14,.12,side*.407,.36,.14);
    }
  }else{
    const astronaut=pose==='astronaut';
    const short=pose==='child';
    block('shirt',.46,.58,.29,0,1.02,0);
    block('pants',.41,.2,.26,0,.69,0);
    block('trim',astronaut?.35:.26,.118,.043,0,1.105,.161);
    block('eye',.1,.07,.045,-.104,1.16,.177);
    if(astronaut){
      block('helmet',.38,.35,.37,0,1.618,0);
      block('visor',.32,.19,.07,0,1.63,.197);
      block('helmet',.3,.41,.18,0,1.025,-.203);
    }else{
      block('skin',.3,.32,.28,0,1.597,0);
      block('hair',.315,.096,.294,0,1.751,-.01);
      block('hair',.3,.15,.064,0,1.665,-.145);
      block('skin',.07,.06,.055,0,1.58,.154);
      for(const side of [-1,1])block('eye',.045,.04,.022,side*.062,1.628,.145);
    }
    for(const side of [-1,1]){
      block('pants',.17,.53,.2,side*.112,.385,0);
      block('shoe',.174,.139,.31,side*.112,.08,.063);
      const raised=side===-1&&(short||pose==='signal');
      block('shirt',.146,.23,.18,side*.26,1.19,0,0,side*(raised?.54:.17));
      block(astronaut?'helmet':'skin',.122,.37,.144,side*(raised?.37:.32),raised?1.37:.91,.035,0,side*(raised?.66:.15));
      block(astronaut?'helmet':'skin',.125,.135,.145,side*(raised?.464:.33),raised?1.559:.7,.05);
    }
  }
  const person=B.Mesh.MergeMeshes(parts,true);
  person.name=name;
  const material=new B.StandardMaterial(name+' kleuren',scene);
  material.diffuseColor=B.Color3.White();material.specularColor=B.Color3.Black();
  person.material=material;person.isPickable=false;
  return person;
}
