// Neemt de demovideo op met headless Chrome (DevTools-protocol) en codeert naar WebM in Chrome zelf.
// Geen ffmpeg nodig. Gebruik: node tools/record-demo.mjs <chrome.exe> <uitvoer.webm> [url]
import { spawn } from 'node:child_process';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const [chromePath, outFile, URL = 'https://lukas-bohez.github.io/future-technologies-examen/ocean.html'] = process.argv.slice(2);
const W = 1280, H = 720, PORT = 9333;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const profile = mkdtempSync(join(tmpdir(), 'getij-rec-'));
const chrome = spawn(chromePath, [
  '--headless=new', `--remote-debugging-port=${PORT}`, `--user-data-dir=${profile}`,
  `--window-size=${W},${H}`, '--hide-scrollbars', '--mute-audio', '--no-first-run',
  '--disable-background-timer-throttling', '--disable-renderer-backgrounding', '--disable-backgrounding-occluded-windows',
  '--enable-unsafe-swiftshader', 'about:blank',
], { stdio: 'ignore' });

let target;
for (let i = 0; i < 50 && !target; i++) {
  await sleep(200);
  try { target = (await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json()).find((t) => t.type === 'page'); } catch {}
}
if (!target) throw new Error('Chrome start niet');

const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((r) => ws.addEventListener('open', r));
let id = 0;
const pending = new Map();
const listeners = [];
ws.addEventListener('message', (ev) => {
  const m = JSON.parse(ev.data);
  if (m.id && pending.has(m.id)) { const p = pending.get(m.id); pending.delete(m.id); m.error ? p.reject(new Error(m.error.message)) : p.resolve(m.result); }
  else if (m.method) for (const l of listeners) l(m);
});
const send = (method, params = {}) => new Promise((resolve, reject) => { const i = ++id; pending.set(i, { resolve, reject }); ws.send(JSON.stringify({ id: i, method, params })); });
const js = async (expr) => {
  const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? r.exceptionDetails.text);
  return r.result.value;
};

await send('Page.enable');
await send('Runtime.enable');
await send('Emulation.setDeviceMetricsOverride', { width: W, height: H, deviceScaleFactor: 1, mobile: false });
await send('Page.navigate', { url: URL });
for (let i = 0; i < 100; i++) { await sleep(300); if (await js("!!document.getElementById('sea-loading')?.hidden")) break; }
await sleep(3000);

// Ondertitels bovenaan de pagina, zodat de stille video zichzelf uitlegt.
await js(`(() => {
  const d = document.createElement('div'); d.id = 'cap';
  d.style.cssText = 'position:fixed;left:50%;bottom:24px;transform:translateX(-50%);max-width:1100px;padding:12px 20px;border-radius:10px;background:rgba(9,30,40,.88);color:#fff;font:600 24px/1.35 system-ui,sans-serif;text-align:center;z-index:99;box-shadow:0 6px 24px rgba(0,0,0,.35)';
  document.body.append(d);
  window.cap = (t) => { d.textContent = t; d.style.display = t ? 'block' : 'none'; };
  window.key = (k, down) => window.dispatchEvent(new KeyboardEvent(down ? 'keydown' : 'keyup', { key: k, code: k === ' ' ? 'Space' : 'Key' + k.toUpperCase(), bubbles: true }));
  document.querySelector('#sea').scrollIntoView({ block: 'start' });
})()`);

const frames = [];
listeners.push(async (m) => {
  if (m.method !== 'Page.screencastFrame') return;
  frames.push({ t: m.params.metadata.timestamp, data: m.params.data });
  send('Page.screencastFrameAck', { sessionId: m.params.sessionId }).catch(() => {});
});
await send('Page.startScreencast', { format: 'jpeg', quality: 80, maxWidth: W, maxHeight: H, everyNthFrame: 1 });

const say = (t) => js(`cap(${JSON.stringify(t)})`);
const press = (k, down) => js(`key(${JSON.stringify(k)}, ${down})`);
const hold = async (k, ms) => { await press(k, true); await sleep(ms); await press(k, false); };
const tap = async (k) => { await press(k, true); await sleep(80); await press(k, false); await sleep(250); };
const status = () => js("[document.getElementById('alarm').textContent, document.getElementById('meter').textContent, document.getElementById('log').textContent].join(' / ')");
// De drone uit de scène lezen (het alarmlicht hangt aan de drone), om er gericht heen te vliegen.
const where = () => js("(() => { const p = BABYLON.EngineStore.LastCreatedScene.getMeshByName('Alarmlicht').parent.position; return {x: p.x, y: p.y, z: p.z}; })()");
async function flyTo(x, z, limit = 15000) {
  const t0 = Date.now(), held = new Set();
  const set = async (k, on) => { if (on !== held.has(k)) { await press(k, on); on ? held.add(k) : held.delete(k); } };
  while (Date.now() - t0 < limit) {
    const p = await where(), dx = x - p.x, dz = z - p.z;
    if (Math.hypot(dx, dz) < 1) break;
    // Loslaten op ruim 2 m: de drone remt geleidelijk af.
    await set('d', dx > 2.2); await set('q', dx < -2.2); await set('z', dz > 2.2); await set('s', dz < -2.2);
    if (Math.abs(dx) <= 2.2 && Math.abs(dz) <= 2.2) { for (const k of [...held]) await set(k, false); await sleep(600); if (Math.hypot(x - (await where()).x, z - (await where()).z) < 2.5) break; }
    await sleep(40);
  }
  for (const k of [...held]) await set(k, false);
  await sleep(700);
}

await say('Getij · één voxelwereld: zee, strand, bos en een vuurtoren');
await sleep(4000);
await js("(() => { const s = document.getElementById('size'); s.value = '1000'; s.dispatchEvent(new Event('change')); })()");
await say('1.000 drones. De oranje drone is de jouwe. Negen mensen wachten op hulp (rode bakens).');
await sleep(4500);
await js("document.getElementById('fly').click()");
await say('Eerst een veiligheidstest: houd A (dalen) ingedrukt boven de golven');
await press('a', true);
await sleep(4000);
console.log('golf:', await status());
await say('Te dicht bij een golf: het lampje flikkert en de drone houdt 1,2 m vrij');
await sleep(3500);
await press('a', false);
await say('Naar het strand: daar ligt een gewonde');
await hold('e', 900);
await flyTo(6, 42);
await say('Foto vanop grote hoogte (F)…');
await hold('e', 4200);
await tap('f');
console.log('hoog:', await status());
await sleep(3200);
await say('Te hoog: niet herkenbaar. Dalen met A…');
await press('a', true);
await sleep(4500);
await say('…maar nooit lager dan 3 m boven een hoofd. Nu de foto:');
await sleep(1500);
await press('a', false);
await tap('f');
console.log('strand:', await status());
await sleep(3500);
await say('Verder het bos in: een verdwaalde wandelaar');
await flyTo(14, 64);
await press('a', true); await sleep(2500); await press('a', false);
await tap('f');
console.log('bos:', await status());
await say('Gered! Bomen en de vuurtoren tellen ook mee voor de hoogtebeveiliging');
await sleep(4000);
await say('Storingsproef: een regenbui. Niet waterdicht, dus de drone keert terug naar het dek.');
await js("(() => { const s = document.getElementById('sea-fault'); s.value = 'regen'; s.dispatchEvent(new Event('change')); document.getElementById('trigger-fault').click(); })()");
await sleep(7000);
console.log('regen:', await status());
await say('Noodstop (spatie): alles bevriest, tot je een nieuwe oefening start');
await js("key(' ', true)");
await sleep(3500);
await say('Dezelfde veiligheidsregels gelden in Go voor een echte Tello EDU en DJI Mini · lukas-bohez.github.io/future-technologies-examen');
await sleep(5500);
await send('Page.stopScreencast');
await sleep(300);
console.log('frames:', frames.length, 'duur:', (frames.at(-1).t - frames[0].t).toFixed(1), 's');

// Coderen: de frames op hun oorspronkelijke tijdstip op een canvas tekenen en dat opnemen.
await send('Page.navigate', { url: 'about:blank' });
await sleep(500);
await js(`(() => {
  const c = document.createElement('canvas'); c.width = ${W}; c.height = ${H}; document.body.append(c);
  window.ctx = c.getContext('2d'); window.chunks = [];
  const rec = new MediaRecorder(c.captureStream(30), { mimeType: 'video/webm;codecs=vp9', videoBitsPerSecond: 1800000 });
  rec.ondataavailable = (e) => e.data.size && chunks.push(e.data);
  window.rec = rec;
  window.draw = (src) => new Promise((res) => { const im = new Image(); im.onload = () => { ctx.drawImage(im, 0, 0, ${W}, ${H}); res(); }; im.src = src; });
})()`);
await js(`draw('data:image/jpeg;base64,${frames[0].data}')`);
await js('rec.start(1000)');
const t0 = Date.now(), f0 = frames[0].t;
for (const f of frames) {
  const wait = (f.t - f0) * 1000 - (Date.now() - t0);
  if (wait > 0) await sleep(wait);
  await js(`draw('data:image/jpeg;base64,${f.data}')`);
}
await sleep(500);
const b64 = await js(`new Promise((res) => { rec.onstop = async () => { const b = new Blob(chunks, { type: 'video/webm' }); const buf = new Uint8Array(await b.arrayBuffer()); let s = ''; for (let i = 0; i < buf.length; i += 0x8000) s += String.fromCharCode(...buf.subarray(i, i + 0x8000)); res(btoa(s)); }; rec.stop(); })`);
writeFileSync(outFile, Buffer.from(b64, 'base64'));
console.log('geschreven:', outFile, (b64.length * 0.75 / 1e6).toFixed(1), 'MB');
ws.close();
chrome.kill();
