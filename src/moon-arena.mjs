export const MOON_ARENA={x:-31,z:0};
export const MOON_DANCERS=[{x:MOON_ARENA.x-12,z:MOON_ARENA.z-12},{x:MOON_ARENA.x-12,z:MOON_ARENA.z+12}];
const period=6;
const smooth=t=>{const x=Math.max(0,Math.min(1,t));return x*x*(3-2*x);};

export function arenaAt(time){
  const round=Math.floor(time/period), phase=time-round*period;
  const robotAttacks=round%2===0;
  const kind=robotAttacks?(round%4===0?'zwaard':'trap'):'staart';
  const lane=round%4<2?1:-1;
  const drive=smooth((phase-.9)/1.3)*(1-smooth((phase-3.1)/2));
  const swing=smooth((phase-1.6)/1.05);
  const threat=phase>=1.6&&phase<2.8;
  // De verdediger kiest de andere kant van de voorspelde aanvalsboog.
  const dodge=smooth((phase-1.05)/.75)*(1-smooth((phase-3.4)/1.3));
  const robot={x:MOON_ARENA.x-6+(robotAttacks?drive*3.1:-dodge*.8),
    z:MOON_ARENA.z+(robotAttacks?lane*drive:-lane*dodge*3.6)};
  const beast={x:MOON_ARENA.x+6-(robotAttacks?dodge*.8:drive*3.1),
    z:MOON_ARENA.z+(robotAttacks?-lane*dodge*3.6:lane*drive)};
  const spacing=5.8/Math.hypot(beast.x-robot.x,beast.z-robot.z);
  const sun={x:beast.x+(beast.x-robot.x)*spacing,z:beast.z+(beast.z-robot.z)*spacing};
  const source=robotAttacks?robot:beast;
  const strike={x:source.x+(robotAttacks?1:-1)*(2.1+swing*5.7),
    z:source.z+lane*Math.sin(Math.PI*swing)*(kind==='trap'?.7:1.75)};
  return {robot,beast,sun,strike,robotAttacks,kind,swing,threat,drive,dodge,lane,phase};
}

export function arenaCollision(x,y,z,time){
  if(y>=8.4||Math.abs(x-MOON_ARENA.x)>17||Math.abs(z-MOON_ARENA.z)>15)return false;
  const {robot,beast,sun,strike,threat}=arenaAt(time);
  return Math.hypot(x-robot.x,z-robot.z)<2.9||Math.hypot(x-beast.x,z-beast.z)<3.1||
    Math.hypot(x-sun.x,z-sun.z)<3.25||
    (threat&&Math.hypot(x-strike.x,z-strike.z)<2.65)||
    MOON_DANCERS.some(dancer=>Math.hypot(x-dancer.x,z-dancer.z)<2.6);
}

export function arenaLanding(x,y,z){
  if(Math.abs(x-MOON_ARENA.x)>17||Math.abs(z-MOON_ARENA.z)>15)return null;
  return {z:y>=9?Math.sign(z-MOON_ARENA.z||-1)*5:0,y:y<9?4.7:0};
}

export function arenaForecast(x,y,z,vx,vy,vz,time){
  if(Math.abs(x-MOON_ARENA.x)>31||Math.abs(z-MOON_ARENA.z)>29)return 0;
  for(let step=1;step<=8;step++){
    const ahead=step*.2;
    if(arenaCollision(x+vx*ahead,y+vy*ahead,z+vz*ahead,time+ahead))return ahead;
  }
  return 0;
}

export function dodgeArena(p,time){
  const {x,y,z,vx,vy,vz}=p;
  const warning=arenaForecast(x,y,z,vx,vy,vz,time);
  if(!warning)return 0;
  const climb=Math.max(vy,4.7);
  for(const direction of [1,-1]){
    const sideX=vz*direction*.75, sideZ=-vx*direction*.75;
    if(!arenaForecast(x,y,z,sideX,climb,sideZ,time)){
      Object.assign(p,{vx:sideX,vy:climb,vz:sideZ});
      return warning;
    }
  }
  Object.assign(p,{vx:0,vy:climb,vz:0});
  return warning;
}
