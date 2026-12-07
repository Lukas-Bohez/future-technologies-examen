// Echte cijfers waarop de simulatie steunt. Bronnen staan in docs/veiligheid.md.
// Alle eenheden: meter, seconde, kilogram, watt(uur).

/** Een drone uit de DJI Mini-klasse: < 250 g, ongeveer handgroot, ~€250-500. */
export const DRONE = {
  massKg: 0.249,
  /** Normale modus. Sport-modus haalt ~16 m/s, maar die gebruiken we bewust niet in een zwerm. */
  maxSpeed: 12,
  missionSpeed: 7,
  maxAscent: 5,
  maxDescent: 3.5,
  /** Onder 5 m dalen we traag, zoals een precisielanding. */
  slowDescent: 0.8,
  maxTiltDeg: 35,
  /** Windweerstand "level 5" = 10,7 m/s volgens de fabrikant. */
  maxWind: 10.7,
  /** DJI Mini 3: 2453 mAh x 7,38 V ~ 18,1 Wh. */
  batteryWh: 18.1,
  /** Zweefvermogen zodat een volle batterij ~33 min zweven geeft (fabrikant: max. 38 min bij 21,6 km/u). */
  hoverPowerW: 33,
  /** Twee Mini-drones raken elkaar als hun centra dichter dan dit liggen (diagonaal ~0,25 m). */
  collisionRadius: 0.3,
} as const;

/** Regels van de simulatie. Strenger dan de wet waar dat de veiligheid helpt. */
export const RULES = {
  /** EU open categorie: max. 120 m boven de grond. Wij begrenzen lokaal lager. */
  legalMaxAltitude: 120,
  geofenceAltitude: 60,
  geofenceRadius: 110,
  /** C0 mag in principe over losse mensen, maar wij houden altijd afstand. */
  personBuffer: 6,
  /** Boven deze hoogte telt de afstand tot mensen niet meer mee (alleen bij landen). */
  personBufferCeiling: 30,
  separation: 3,
  /** In een lichtshow-formatie (precieze RTK-positie) mag het dichter. */
  showSeparation: 1.5,
  /**
   * Boven land vliegen drones enkel verticaal laag (opstijgen/landen in de afgezette zone).
   * Horizontaal over de kade gaat het via een corridor boven de mensen.
   */
  landTransitHeight: 32,
  obstacleClearance: 3,
  /** Smart RTH: terugkeren met deze marge op de energie die de terugweg kost. */
  rthEnergyMargin: 1.3,
  /** Onder dit percentage landen we meteen, waar we ook zijn. */
  batteryCriticalPct: 10,
  /** Minimaal batterijniveau om op te stijgen. */
  takeoffMinPct: 30,
  /** Verbinding: na 1 s stilhangen, na 3 s naar huis (of landen als dat niet lukt). */
  linkHoldAfter: 1,
  linkRthAfter: 3,
  /** Wind: boven 80% van de limiet 3 s lang -> naar huis; boven de limiet -> landen. */
  windWarnFraction: 0.8,
  windWarnSeconds: 3,
  /** Niet waterdicht: elke regen -> naar huis, zware regen -> meteen landen. */
  rainRth: 0.05,
  rainLand: 0.6,
  /** Opstijgen pas onder deze windsnelheid op 10 m hoogte. */
  takeoffMaxWind: 8,
} as const;

export const G = 9.81;
export const MAX_TILT_ACCEL = G * Math.tan((DRONE.maxTiltDeg * Math.PI) / 180);
/** Luchtweerstand zodat de drone bij maximale kanteling ~17 m/s haalt (realistisch voor een Mini). */
export const DRAG_K = MAX_TILT_ACCEL / (17 * 17);
