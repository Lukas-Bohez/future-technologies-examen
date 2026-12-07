/** Vluchtmodus van een drone. Getallen zodat ze in een Uint8Array passen. */
export const Mode = {
  Landed: 0,
  TakingOff: 1,
  Mission: 2,
  Hold: 3,
  ReturnHome: 4,
  Landing: 5,
  /** Motoren uit (kill switch of motordefect): de drone valt. */
  MotorsOff: 6,
  Crashed: 7,
  /** Geen telemetrie meer: we weten niet waar hij is. */
  Lost: 8,
} as const;
export type Mode = (typeof Mode)[keyof typeof Mode];

export const MODE_LABEL: Record<Mode, string> = {
  [Mode.Landed]: "geland",
  [Mode.TakingOff]: "stijgt op",
  [Mode.Mission]: "missie",
  [Mode.Hold]: "hangt stil",
  [Mode.ReturnHome]: "keert terug",
  [Mode.Landing]: "landt",
  [Mode.MotorsOff]: "motoren uit",
  [Mode.Crashed]: "neergestort",
  [Mode.Lost]: "vermist",
};

/** Waarom een drone een failsafe uitvoert. */
export const Reason = {
  None: 0,
  KillSwitch: 1,
  LandAll: 2,
  LinkLost: 3,
  BatteryLow: 4,
  BatteryCritical: 5,
  Wind: 6,
  Rain: 7,
  Gps: 8,
  MotorFailure: 9,
  PowerLoss: 10,
  MissionDone: 11,
} as const;
export type Reason = (typeof Reason)[keyof typeof Reason];

export const REASON_LABEL: Record<Reason, string> = {
  [Reason.None]: "",
  [Reason.KillSwitch]: "kill switch",
  [Reason.LandAll]: "iedereen landen",
  [Reason.LinkLost]: "verbinding weg",
  [Reason.BatteryLow]: "batterij: net genoeg om terug te keren",
  [Reason.BatteryCritical]: "batterij kritiek",
  [Reason.Wind]: "te veel wind",
  [Reason.Rain]: "regen",
  [Reason.Gps]: "GPS weg",
  [Reason.MotorFailure]: "motordefect",
  [Reason.PowerLoss]: "stroom weg",
  [Reason.MissionDone]: "missie klaar",
};

/** Hoe ernstig een failsafe is: een drone gaat nooit naar een minder strenge failsafe. */
export function severity(mode: Mode): number {
  switch (mode) {
    case Mode.Hold:
      return 1;
    case Mode.ReturnHome:
      return 2;
    case Mode.Landing:
      return 3;
    case Mode.MotorsOff:
      return 4;
    default:
      return 0;
  }
}

export const isAirborne = (m: Mode): boolean =>
  m === Mode.TakingOff || m === Mode.Mission || m === Mode.Hold || m === Mode.ReturnHome || m === Mode.Landing;
