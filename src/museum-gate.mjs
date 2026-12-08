// De Museumpoort: een oranje ring vlak naast de Maanpoort die naar de Plaza op quizthespire.com leidt.
// Daar staan de poorten naar de andere 3D-spellen (Spire Museum: After Hours en Museum 76), en een poort terug naar Getij.
// Even hoog en even ver van de kust als de Maanpoort, met anderhalve meter lucht tussen de twee ringen (8 m breed).
export const MUSEUM_GATE = Object.freeze({x:9.5,y:5,z:32});
export const MUSEUM_URL = 'https://quizthespire.com/plaza?from=getij';

// Enkel op aarde, en net zo dichtbij als bij de Maanpoort: binnen 4,5 m opzij en 2,5 m in de hoogte.
export function nearMuseumGate(p){
  if(p.realm==='maan')return false;
  return Math.hypot(p.x-MUSEUM_GATE.x,p.z-MUSEUM_GATE.z)<4.5&&Math.abs(p.y-MUSEUM_GATE.y)<2.5;
}

// Wie via een museumdeur binnenkomt, krijgt een welkom dat de weg terug wijst.
export function museumWelcome(search){
  const from=new URLSearchParams(search).get('from');
  return ['plaza','museum','museum76'].includes(from)?'Welkom van de Plaza. De oranje poort naast de Maanpoort brengt je terug (G).':'';
}
