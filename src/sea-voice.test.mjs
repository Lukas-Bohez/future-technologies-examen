import assert from 'node:assert/strict';
import {test} from 'node:test';
import {flightVoice,isTurnPhrase} from './sea-voice.mjs';

test('Alleen de volledige trefzin telt als stemcommando',()=>{
  for(const transcript of ['Howest!', 'how west', ' Ho  West. '])assert.ok(isTurnPhrase(transcript));
  for(const transcript of ['','Ik studeer aan Howest','Hoe was het?','Stop'])assert.equal(isTurnPhrase(transcript),false);
});

test('De microfoon start lokaal na een klik en stopt zodra de vlucht eindigt',async t=>{
  let current, turns=0;
  class LocalRecognition {
    static async available(options){
      assert.deepEqual(options,{langs:['nl-NL'],processLocally:true});
      return 'available';
    }
    get processLocally(){return this.local;}
    set processLocally(value){this.local=value;}
    start(){
      assert.equal(this.processLocally,true);
      current=this;
    }
    abort(){this.aborted=true;}
  }
  const previous=new Map();
  for(const [key,value] of Object.entries({isSecureContext:true,SpeechRecognition:LocalRecognition})){
    previous.set(key,Object.getOwnPropertyDescriptor(globalThis,key));
    Object.defineProperty(globalThis,key,{value,configurable:true});
  }
  t.after(()=>{
    for(const [key,descriptor] of previous){
      if(descriptor)Object.defineProperty(globalThis,key,descriptor);
      else delete globalThis[key];
    }
  });
  const button={}, status={};
  const setEnabled=flightVoice(button,status,()=>turns++);
  const recognized={resultIndex:0,results:[[{transcript:'Howest!'}]]};
  await button.onclick();
  assert.equal(current,undefined);
  setEnabled(true);
  await button.onclick();
  current.onresult(recognized);
  assert.equal(turns,1);
  assert.equal(current.aborted,true);
  await button.onclick();
  setEnabled(false);
  assert.equal(current.aborted,true);
  current.onresult(recognized);
  assert.equal(turns,1);
});
