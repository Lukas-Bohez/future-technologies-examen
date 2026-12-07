import {test} from 'node:test';
import assert from 'node:assert/strict';
import {advancePilot,rescuePhotoScore,crossedRing,returnToDeck,wave,clearance} from './sea-physics.mjs';
import {cockpitScore} from './sea-camera.mjs';
import {coastHeight,flightBlocked,forestCourse,FOREST_RINGS,PEOPLE,RADIO,TREES} from './coast.mjs';
test('Aanhoudend dalen bij bewegende golven en tegelovergangen houdt vrije hoogte',()=>{
  const p={x:-20,z:0,y:5};let warnings=0;
  for(let n=0;n<2400;n++){
    const t=n/60;advancePilot(p,{x:Math.cos(t),z:Math.sin(t),y:-1},1/60,t);
    assert.ok(p.y-wave(p.x,p.z,t)>=clearance-1e-8);
    if(p.warning)warnings++;
  }
  assert.ok(warnings>1000);
});
test('De hoge tegel onder een rotor begrenst de romp al voor het midden oversteekt',()=>{
  const p={x:.8,z:.8,y:0};
  advancePilot(p,{x:0,z:0,y:-1},1/60,0);
  const crest=wave(1.5,1.5,0);
  assert.ok(crest>wave(p.x,p.z,0));
  assert.ok(p.y-.24-crest>=clearance-1e-8);
  assert.ok(Math.abs(p.gap-clearance)<1e-8);
});
test('De automatische terugkeer eindigt op het drijvende dek',()=>{
  const p={x:16,z:-12,y:4};
  for(let n=0;n<1500;n++){
    const time=n/60;
    if(returnToDeck(p,1/60,time)){
      assert.equal(p.x,0);assert.equal(p.z,0);
      assert.equal(p.y,wave(0,0,time)+.8);
      return;
    }
  }
  assert.fail('Terugkeer niet afgerond');
});
test('De automatische terugkeer verlaat de grot en klimt vóór de vuurtoren',()=>{
  for(const start of [{x:.3,z:66,y:7},{x:-35,z:47,y:7}]){
    const p={...start};
    let climbed=false,landed=false;
    for(let n=0;n<2400&&!landed;n++){
      landed=returnToDeck(p,.05,n*.05,[],()=>0);
      assert.equal(flightBlocked(p.x,p.y,p.z),false,JSON.stringify(p));
      climbed||=p.y>start.y+1;
    }
    assert.ok(landed,'de drone moet uitvliegen en landen');
    assert.equal(climbed,start.x<0);
  }
});
test('De drone vliegt in neusrichting, kantelt en remt geleidelijk af',()=>{
  const p={x:0,z:0,y:8};
  const dt=1/60;
  for(let n=0;n<60;n++) advancePilot(p,{x:0,z:0,y:0,yaw:1},dt,n*dt);
  assert.ok(p.yaw>1.5);
  advancePilot(p,{x:0,z:.5,y:0,yaw:0},dt,1);
  assert.ok(p.pitch>0&&p.pitch<.175);
  assert.ok(p.x>0&&Math.abs(p.z)<p.x);
  const {vx,pitch}=p;
  advancePilot(p,{x:0,z:0,y:0,yaw:0},dt,1+dt);
  assert.ok(p.vx>0&&p.vx<vx&&p.pitch>0&&p.pitch<pitch);
});

test('Automatisch keren remt de drone af en eindigt na een halve draai',()=>{
  const p={x:0,z:0,y:8,turnRemaining:Math.PI};
  const input={x:0,y:0,z:1};
  for(let n=0;p.turnRemaining&&n<60;n++)advancePilot(p,input,.05,n*.05,[],[],()=>0);
  assert.ok(Math.abs(p.yaw-Math.PI)<1e-8);
  assert.equal(p.z,0);
  advancePilot(p,input,.05,2,[],[],()=>0);
  assert.ok(p.z<0);
  p.turnRemaining=Math.PI;
  advancePilot(p,{...input,yaw:-1},.05,2.05,[],[],()=>0);
  assert.equal(p.turnRemaining,0);
  assert.ok(p.yaw<Math.PI);
});

test('Boost versnelt horizontaal en stopt bij loslaten',()=>{
  const normal={x:0,z:0,y:12}, boosted={...normal};
  const input={x:0,y:0,z:1};
  const dt=1/60;
  for(let n=0;n<60;n++){
    advancePilot(normal,input,dt,n*dt,[],[],()=>0);
    advancePilot(boosted,{...input,boost:true},dt,n*dt,[],[],()=>0);
  }
  assert.ok(boosted.vz>2*normal.vz);
  assert.equal(boosted.y,normal.y);
  for(let n=60;n<120;n++)advancePilot(boosted,input,dt,n*dt,[],[],()=>0);
  assert.ok(Math.abs(boosted.vz-7)<.3);
});

test('De hoogtebeveiliging volgt de vaste kust en de bewegende zee',()=>{
  const p={x:0,z:65,y:7};
  for(let n=0;n<200;n++)advancePilot(p,{x:0,z:0,y:-1},1/60,n/60);
  assert.ok(p.warning);
  assert.ok(p.y>=coastHeight(p.x,p.z)+.24+clearance);
});

test('De reddingsfoto gebruikt de kijkrichting en het verticale cockpitkader',()=>{
  const target=PEOPLE[0];
  const pose={x:0,y:7,z:0,yaw:0};
  assert.ok(Number.isFinite(rescuePhotoScore(pose,target,16/9,0)));
  assert.equal(rescuePhotoScore({...pose,yaw:Math.PI},target,16/9,0),Infinity);
  assert.equal(rescuePhotoScore({...pose,y:18},target,16/9,0),Infinity);
  assert.ok(Number.isFinite(rescuePhotoScore({...pose,y:10,pitch:.35},target,16/9,0)));
});

test('De cockpitfoto houdt rekening met de beeldverhouding en obstakels',()=>{
  const pilot={x:0,y:6,z:0,yaw:0};
  const target={x:5,y:5,z:9};
  assert.ok(Number.isFinite(cockpitScore(pilot,target,16/9,0,()=>0)));
  assert.equal(cockpitScore(pilot,target,.7,0,()=>0),Infinity);
  assert.equal(cockpitScore({x:-5,y:7,z:60},{x:0,y:7,z:66},16/9,0,()=>0),Infinity);
  assert.ok(Number.isFinite(cockpitScore({x:0,y:7,z:60},{x:0,y:6,z:68},16/9,0,()=>0)));
});

test('Een doel in beeld telt alleen binnen achttien meter vanaf de cockpitlens',()=>{
  const pilot={x:0,y:6,z:0,yaw:0};
  assert.ok(Number.isFinite(cockpitScore(pilot,{x:0,y:5,z:18},16/9,0,()=>0)));
  assert.equal(cockpitScore(pilot,{x:0,y:5,z:19},16/9,0,()=>0),Infinity);
  assert.equal(cockpitScore(pilot,{x:9,y:5,z:17},16/9,0,()=>0),Infinity);
});

test('De voorspelling waarschuwt vóór de huidige hoogtebeveiliging ingrijpt',()=>{
  const p={x:0,z:65,y:7.5,vy:-2};
  advancePilot(p,{x:0,z:0,y:-1},0,0);
  assert.ok(p.alertIn>0&&p.alertIn<=1.5);
  assert.equal(p.warning,false);
  assert.equal(p.intervening,false);
  assert.equal(p.y,7.5);

  for(let n=0;n<100;n++)advancePilot(p,{x:0,z:0,y:-1},1/60,n/60);
  assert.equal(p.intervening,true);
});

test('De eerste ring telt alleen als de drone echt door de opening vliegt',()=>{
  const ring=FOREST_RINGS[0];
  const from={x:ring.x,y:ring.y,z:ring.z-1};
  const to={x:ring.x,y:ring.y,z:ring.z+1};
  assert.equal(crossedRing(ring,from,to),true);
  assert.equal(crossedRing(ring,to,from),true);
  assert.equal(crossedRing(ring,{...from,x:3},{...to,x:3}),false);
  assert.equal(crossedRing(ring,{...from,z:ring.z},to),false);
});
test('Een gedraaide hoepel werkt in beide richtingen',()=>{
  const ring={x:10,y:6,z:20,radius:2.1,yaw:Math.PI/2};
  assert.equal(crossedRing(ring,{x:9,y:6,z:20},{x:11,y:6,z:20}),true);
  assert.equal(crossedRing(ring,{x:11,y:6,z:20},{x:9,y:6,z:20}),true);
  assert.equal(crossedRing(ring,{x:11,y:6,z:20},{x:12,y:6,z:20}),false);
});

test('Boshulp remt voor een stam op het vliegpad',()=>{
  const tree=TREES.find(item=>Math.abs(item.x)>10);
  const p={x:tree.x,y:coastHeight(tree.x,tree.z)+2,z:tree.z-3.5,vz:6};
  advancePilot(p,{x:0,z:1,y:0},.05,0);
  assert.equal(p.assisted,true);
  assert.ok(p.vz<6);
});

test('Een piloot blijft onder het dak en kan door de grot vliegen',()=>{
  const p={x:0,y:6.7,z:60.5,ring:2};
  for(let n=0;n<150;n++){
    advancePilot(p,{x:0,z:1,y:0},.02,n*.02);
    assert.equal(flightBlocked(p.x,p.y,p.z),false);
    assert.ok(p.y<9);
  }
  assert.ok(p.z>71);
  assert.ok(p.ring>=4);
});

test('Een mislukte klim gaat door het middelpunt van de grot niet door het dak',()=>{
  const p={x:0,y:6.7,z:66};
  for(let n=0;n<120;n++)advancePilot(p,{x:0,z:0,y:1},.02,n*.02);
  assert.ok(p.y<=9.08);
  assert.equal(flightBlocked(p.x,p.y,p.z),false);
});

test('Nieuwe ringconfiguraties houden alle doorgangen vrij',()=>{
  const p={x:0,y:7.3,z:73.8,ring:4,vz:5};
  advancePilot(p,{x:0,y:0,z:1},.05,0);
  assert.equal(p.ring,5);
  advancePilot(p,{x:0,y:0,z:0},.02,3.2);
  assert.equal(p.ring,0);
  assert.equal(p.course,2);
  assert.notDeepEqual(forestCourse(p.pattern),forestCourse(1));
  for(let pattern=1;pattern<=16;pattern++){
    for(const ring of forestCourse(pattern))assert.equal(flightBlocked(ring.x,ring.y,ring.z),false);
  }
});

test('De zendergrens houdt de piloot binnen bereik',()=>{
  const p={x:0,y:12,z:RADIO.z+RADIO.range-2,vz:6};
  for(let n=0;n<650;n++)advancePilot(p,{x:0,y:0,z:1},.02,n*.02);
  assert.ok(p.radioLimit);
  assert.ok(Math.hypot(p.x-RADIO.x,p.z-RADIO.z)<=RADIO.range+1e-8);
});

test('De golfbeveiliging houdt hoogte met een drone boven de piloot',()=>{
  const p={x:0,z:-10,y:1.44};
  const overhead={x:p.x,z:p.z,y:p.y+1.16};
  advancePilot(p,{x:0,z:0,y:-1},.05,.05,[],[overhead],()=>.2);
  assert.ok(p.trafficLimit);
  assert.ok(p.gap>=clearance-1e-8);
  assert.equal(p.vy,0);
});

test('Een piloot remt bij een drone recht voor zich',()=>{
  const p={x:0,y:10,z:13,vz:3};
  const traffic=[{x:0,y:10,z:14.8}];
  for(let n=0;n<12;n++)advancePilot(p,{x:0,y:0,z:1},.05,n*.05,PEOPLE,traffic);
  assert.ok(p.trafficLimit);
  assert.ok(traffic[0].z-p.z>=1.7);
});

test('Een windstoot heeft hogere golftoppen en dooft uit',()=>{
  const gust={Kind:'wind',Since:0};
  let crest=0;
  for(let x=-20;x<=20;x+=2)for(let z=-20;z<=20;z+=2)crest=Math.max(crest,wave(x,z,5,gust));
  assert.ok(crest>3);
  assert.equal(wave(4,-8,18,gust),wave(4,-8,18));
});
