// Spelmeters en spelgrenzen voor het virtuele golfbassin.
export const tile = 2, clearance = 1.2;
export function wave(x,z,t) {
  const u=Math.round(x/tile)*tile, v=Math.round(z/tile)*tile;
  return Math.round((1.6*Math.sin(.11*u+.16*v-t*1.1)+.65*Math.sin(.24*u-.08*v-t*.7))*5)/5;
}
export function advancePilot(p, input, dt, t) {
  const clamp=(n,lo,hi)=>Math.max(lo,Math.min(hi,n));
  const len=Math.max(1,Math.hypot(input.x,input.z));
  p.x=clamp(p.x+input.x/len*dt*7,-24,24);
  p.z=clamp(p.z+input.z/len*dt*7,-24,24);
  const floor=wave(p.x,p.z,t);
  const requested=clamp(p.y+input.y*dt*4,-4,18);
  p.warning=requested-floor<clearance+.65;
  p.y=Math.max(requested,floor+clearance);
  p.gap=p.y-floor;
}
