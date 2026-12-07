import {FOREST_RINGS} from './coast.mjs';
import {crossedRing} from './sea-physics.mjs';

export const TRAINING_ROUTES={
  bos:{
    realm:'',gates:FOREST_RINGS.slice(0,4),
    rescue:{x:2,y:4.9,z:74,name:'Wandelaar in nood'},
    approach:'Vlieg naar het bospad achter het strand.'
  },
  grot:{
    realm:'maan',gates:[
      {x:0,y:-3,z:22,radius:1.85},
      {x:10,y:-3,z:30,radius:1.85,yaw:Math.PI/2}
    ],
    rescue:{x:16,y:-4.65,z:30,name:'Astronaut in nood'},
    approach:'Vlieg door de maanpoort en daal af bij de blauwe bakens.'
  }
};

export function advanceTraining(training,previous,p){
  const route=TRAINING_ROUTES[training?.Kind];
  if(route&&!training.Complete&&p.realm===route.realm&&crossedRing(route.gates[training.Passed],previous,p)){
    training.Passed++;
  }
}
