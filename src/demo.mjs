import { newWorld, sectors } from './world.mjs';
const el = id => document.getElementById(id);
let world = newWorld(), snapshot = world.state, shared = false, connected = false;
let revision = '';
function command(action, value) {
  if (shared) {
    if (connected) fetch('./api/action', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({action,value,revision})})
      .then(r => { if (!r.ok) throw Error(); }).catch(() => { el('status').textContent='Opdracht niet bevestigd.'; });
  } else if (action === 'reset') { world = newWorld(Number(value)); snapshot = world.state; }
  else world.act(action,value);
}
for (const id of ['start','stop']) el(id).onclick = () => command(id);
el('reset').onclick = () => command('reset', el('count').value);
el('count').onchange = () => { if (!snapshot.running && !snapshot.stopped) command('reset',el('count').value); };
el('inject').onclick = () => command('fault',el('fault').value);
for (const sector of sectors) {
  const b = document.createElement('button'); b.textContent = sector;
  b.onclick = () => command('search',sector); el('sectors').append(b);
}
async function connect() {
  if (location.hostname.endsWith('github.io')) return;
  try {
    const res = await fetch('./api/room', { signal: AbortSignal.timeout(1500) });
    if (!res.ok || (await res.json()).type !== 'boswacht') return;
    const stream = new EventSource('./api/events');
    stream.onmessage = e => {
      const data = JSON.parse(e.data); snapshot=data.state; revision=data.revision;
      shared=connected=true; el('network').textContent='Gedeelde vlucht · '+data.clients+' scherm(en)';
    };
    stream.onerror = () => { connected=false; el('network').textContent='Verbinding onderbroken'; };
  } catch { /* Op statische hosting werkt de kaart lokaal. */ }
}

const canvas=el('map'), ctx=canvas.getContext('2d');
let width=0, height=0, backdrop;
function project(x,z,y=0) {
  return [width*.5+(x-z)*width*.425, height*.18+(x+z)*height*.33-y*height*.024];
}
function face(g, points, color) {
  g.beginPath(); points.forEach(([x,y],i)=>i?g.lineTo(x,y):g.moveTo(x,y));
  g.closePath(); g.fillStyle=color; g.fill();
}
function block(g,x,z,size,h,colors,base=0) {
  const a=project(x,z,base+h), b=project(x+size,z,base+h);
  const c=project(x+size,z+size,base+h), d=project(x,z+size,base+h);
  const bottom=project(x+size,z+size,base);
  face(g,[b,c,bottom,project(x+size,z,base)],colors[1]);
  face(g,[c,d,project(x,z+size,base),bottom],colors[2]); face(g,[a,b,c,d],colors[0]);
}
function resize() {
  width=canvas.clientWidth; height=canvas.clientHeight;
  const scale=Math.min(devicePixelRatio,2);
  canvas.width=Math.round(width*scale); canvas.height=Math.round(height*scale);
  ctx.setTransform(scale,0,0,scale,0,0);
  backdrop=document.createElement('canvas'); backdrop.width=canvas.width; backdrop.height=canvas.height;
  const g=backdrop.getContext('2d'); g.scale(scale,scale);
  block(g,0,0,1,.65,['#8eb57b','#6d875a','#506d53'],-.65);
  for(let i=0;i<18;i++) for(let j=0;j<18;j++){
    const seed=Math.abs(Math.sin(i*107+j*71)*157)%1;
    const path=i===8||j===9;
    if(path||seed>.78) block(g,i/18,j/18,1/18,.03,[path?'#dbc9a7':'#9dc284','#779369','#779369']);
    if(!path && seed>.68 && (i<2||j<2||i>15||j>15)){
      block(g,i/18,j/18,.015,.7,['#835c41','#75553d','#664a37']);
      block(g,i/18-.009,j/18-.009,.035,1.3,['#548451','#326448','#27523c'],.65);
    }
  }
  for(let i=0;i<6;i++) {
    const [x,y]=project((i%3+.5)/3,(Math.floor(i/3)+.5)/2);
    g.fillStyle='#194b36'; g.font='bold 17px monospace'; g.fillText(sectors[i],x,y);
  }
}
new ResizeObserver(resize).observe(canvas); resize();
const loading=el('map-loading');
let before=performance.now(), lastStatus=0;
function draw(now) {
  const dt=Math.min(.1,(now-before)/1000); before=now;
  if (!shared) world.tick(dt);
  ctx.clearRect(0,0,width,height); ctx.drawImage(backdrop,0,0,width,height);
  if (!loading.hidden) loading.hidden=true;
  let air=0, unknown=0;
  const dense=snapshot.drones.length>256;
  for(const d of snapshot.drones) {
    if(d.mode==='unknown') { unknown++; continue; }
    if(d.altitude>0) air++;
    const drift=d.altitude/3*.006;
    const [x,y]=project(d.x+Math.sin(d.phase)*drift,d.z+Math.cos(d.phase)*drift,d.altitude);
    ctx.fillStyle=d.mode==='landing'?'#d34821':'#173e40';
    const s=dense?1.6:2.7;
    ctx.fillRect(x-2*s,y-s/2,4*s,s); ctx.fillRect(x-s/2,y-s*1.1,s,2.2*s);
    ctx.fillStyle=d.altitude?'#fdf6cf':'#607c69'; ctx.fillRect(x-s/2,y-s/2,s,s);
  }
  if(now-lastStatus>140){
    el('fleet').value=snapshot.drones.length; el('air').value=air; el('unknown').value=unknown;
    el('status').textContent=shared&&!connected?'Verbinding met vluchtleiding onderbroken.':snapshot.message;
    el('count').disabled=snapshot.running||snapshot.stopped;
    el('start').disabled=snapshot.running||snapshot.stopped;
    el('inject').disabled=!snapshot.running||snapshot.stopped;
    for (const b of el('sectors').children) b.disabled=!snapshot.running||snapshot.stopped||!!snapshot.winner||snapshot.searched.includes(b.textContent);
    lastStatus=now;
  }
  requestAnimationFrame(draw);
}
requestAnimationFrame(draw);
connect();
