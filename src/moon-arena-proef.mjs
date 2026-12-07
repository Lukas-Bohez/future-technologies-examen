// Proefwaarden voor sea_moon_arena_test.go: welke punten op welke tijden geraakt worden en
// wanneer een rechtdoor vliegende drone gewaarschuwd wordt. Zo blijven browser en server
// gelijk. Na een wijziging aan de arena: node src/write-moon-arena.mjs
import {arenaCollision,arenaForecast} from './moon-arena.mjs';

export function arenaSamples(){
  return [0,1.7,2.2,7.9,8.4,13.6,14.1,19.8,20.3,25.5].map(t=>{
    const hits=[];
    for(let x=-48;x<=-14;x+=2)for(let z=-14;z<=14;z+=2)if(arenaCollision(x,3,z,t))hits.push([x,z]);
    return {t,hits,forecast:arenaForecast(-44,3,0,6,0,0,t)};
  });
}