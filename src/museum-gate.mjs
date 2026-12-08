// De Museumpoort: een oranje ring naast de Maanpoort die naar het plein van het Spire Museum op quizthespire.com leidt.
// Daar staan de deuren naar de andere 3D-spellen (Spire Museum: After Hours en Museum 76), en een deur terug naar Getij.
export const MUSEUM_GATE = Object.freeze({x:16,y:5,z:32});
export const MUSEUM_URL = 'https://quizthespire.com/museum/walk?from=getij';

// Enkel op aarde, en net zo dichtbij als bij de Maanpoort: binnen 4,5 m opzij en 2,5 m in de hoogte.
export function nearMuseumGate(p){
  if(p.realm==='maan')return false;
  return Math.hypot(p.x-MUSEUM_GATE.x,p.z-MUSEUM_GATE.z)<4.5&&Math.abs(p.y-MUSEUM_GATE.y)<2.5;
}

// Wie via een museumdeur binnenkomt, krijgt een welkom dat de weg terug wijst.
export function museumWelcome(search){
  const from=new URLSearchParams(search).get('from');
  return from==='museum'||from==='museum76'?'Welkom uit het Spire Museum. De oranje Museumpoort naast de Maanpoort brengt je terug naar het plein (G).':'';
}
