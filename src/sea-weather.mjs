export function weatherActive(weather,t){
  return weather.Kind==='regen'||(weather.Kind==='wind'&&t-weather.Since<18);
}

export function weatherStrength(weather,t){
  const age=Math.max(0,t-weather.Since);
  if(weather.Kind==='regen')return .65*Math.min(1,age/2);
  if(weather.Kind==='wind')return Math.max(0,Math.min(1,age/2,(18-age)/5));
  return 0;
}
