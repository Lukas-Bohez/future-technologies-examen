// Educational simulation only. All distances are metres, times are seconds.
// The limits are scenario assumptions, not specifications for a DJI aircraft.
export const limits = Object.freeze({
  reservePercent: 20,
  maxWindMps: 6,
  linkTimeoutSeconds: 2,
  descentMps: 0.6,
});

export function createFlightSafety() {
  let emergencyStop = false;
  const landings = new Map();

  return {
    // Latched for this session. A new session starts a new exercise.
    stop() { emergencyStop = true; },
    get stopped() { return emergencyStop; },

    // Call before applying any pilot or autonomous movement in each tick.
    // A missing aircraft has unknown position and unknown landing outcome.
    evaluate(id, telemetry, dt) {
      if (!Number.isFinite(dt) || dt < 0) throw new RangeError('Ongeldige tijdstap');
      if (!telemetry || telemetry.missing) {
        landings.set(id, 'telemetrie verloren');
        return { mode: 'unknown', altitude: null, reason: landings.get(id) };
      }
      const { altitude, batteryPercent, windMps, linkAgeSeconds, raining } = telemetry;
      if (![altitude, batteryPercent, windMps, linkAgeSeconds].every(Number.isFinite)
          || altitude < 0 || batteryPercent < 0 || batteryPercent > 100
          || windMps < 0 || linkAgeSeconds < 0 || typeof raining !== 'boolean') {
        landings.set(id, 'ongeldige telemetrie');
        return { mode: 'unknown', altitude: null, reason: landings.get(id) };
      }
      let reason = landings.get(id);
      if (emergencyStop) reason = 'noodstop';
      else if (!reason) {
        if (linkAgeSeconds >= limits.linkTimeoutSeconds) reason = 'verbinding weg';
        else if (batteryPercent <= limits.reservePercent) reason = 'batterijreserve';
        else if (raining || windMps >= limits.maxWindMps) reason = 'weerlimiet';
      }
      if (!reason) return { mode: 'ready', altitude, reason: null };
      landings.set(id, reason);
      const height = Math.max(0, altitude - limits.descentMps * dt);
      return { mode: height === 0 ? 'landed' : 'landing', altitude: height, reason };
    },
  };
}
