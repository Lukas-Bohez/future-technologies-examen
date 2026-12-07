import test from 'node:test';
import assert from 'node:assert/strict';
import {BALLOON,BIRD,DRONE_RADIUS,avoidHazards,balloonsNear,beachSite,beachSitesNear,birdsNear,siteBalloonAt} from './hazards.mjs';
import {balloonKids} from './hazards-view.mjs';
import {DEFAULT_WORLD_SEED,proceduralBiome} from './procedural-world.mjs';

const seed=DEFAULT_WORLD_SEED;
const allSites=[];
for(let rx=-8;rx<8;rx++)for(let rz=-8;rz<8;rz++){const s=beachSite(rx,rz,seed);if(s)allSites.push(s);}

test('procedurele stranden aan zee krijgen kustleven, het startvak niet dubbel',()=>{
  assert.ok(allSites.length>=20,'slechts '+allSites.length+' strandplekken in 256 vakken');
  for(const s of allSites){
    assert.equal(proceduralBiome(s.x,s.z,seed),'strand');
    assert.equal(proceduralBiome(s.x+s.sx*24,s.z+s.sz*24,seed),'zee','plek '+s.rx+','+s.rz+' ligt niet aan zee');
    assert.ok(!(Math.abs(s.x)<64&&s.z>-60&&s.z<124),'plek in het startvak');
  }
  assert.equal(beachSitesNear(0,30,seed).length,0,'rond het startstrand komen geen extra plekken');
});

test('ballonnen op een procedureel strand drijven naar zee en kinderen komen van landinwaarts',()=>{
  for(const site of allSites.slice(0,10)){
    const k=3, at=site.offset+k*9;
    const a=siteBalloonAt(site,k,at+1), b=siteBalloonAt(site,k,at+20);
    assert.ok(a&&b);
    assert.ok((b.x-a.x)*site.sx+(b.z-a.z)*site.sz>4,'ballon drijft niet naar zee');
    assert.ok(b.y>a.y+5,'ballon stijgt niet');
    const kids=balloonKids(at-9,[],[site]).filter(kid=>kid.site===site&&kid.k===k);
    assert.equal(kids.length,1);
    const kid=kids[0], launch={x:a.x,z:a.z};
    assert.ok(((kid.x-launch.x)*site.sx+(kid.z-launch.z)*site.sz)< -3,'kind start niet landinwaarts');
  }
});

test('rond een procedureel strand zijn ballonnen en een zwerm meeuwen in de lucht',()=>{
  const s=allSites[0];
  for(const t of [30,300,3000]){
    const balloons=balloonsNear(t,s.x,s.z,seed).filter(b=>b.site===s);
    const birds=birdsNear(t,s.x,s.z,seed).filter(b=>b.site===s);
    assert.ok(balloons.length>=1&&balloons.length<=16,balloons.length+' ballonnen op t='+t);
    assert.equal(birds.length,BIRD.perFlock);
    for(const b of birds)assert.ok(b.y>s.ground+5,'meeuw te laag');
  }
});

test('de stuurhulp ontwijkt ook ballonnen boven een procedureel strand',()=>{
  const s=allSites[2], k=5, t0=s.offset+k*9+2;
  const target=siteBalloonAt(s,k,t0+1.5);
  const p={x:target.x,y:target.y,z:target.z-7,vx:0,vy:0,vz:7};
  let closest=Infinity, dodged=false;
  for(let i=0;i<60;i++){
    const t=t0+i*.05;
    p.vx*=.8;p.vy*=.8;p.vz=p.vz*.8+7*.2;
    if(avoidHazards(p,t,.2,balloonsNear(t,p.x,p.z,seed),birdsNear(t,p.x,p.z,seed))==='ballon')dodged=true;
    p.x+=p.vx*.05;p.y+=p.vy*.05;p.z+=p.vz*.05;
    const b=siteBalloonAt(s,k,t);
    if(b)closest=Math.min(closest,Math.hypot(p.x-b.x,p.y-b.y,p.z-b.z));
  }
  assert.ok(dodged,'geen uitwijkmanoeuvre');
  assert.ok(closest>=BALLOON.radius+DRONE_RADIUS,'drone raakte de ballon: '+closest.toFixed(2)+' m');
});
