import { createFlightSafety } from './flight-safety.mjs';

export const sectors = ['A', 'B', 'C', 'D', 'E', 'F'];
export const faults = ['wind', 'regen', 'verbinding', 'batterij', 'verdwenen'];

export function newWorld(count = 64, random = Math.random) {
  if (![16, 64, 256, 1000].includes(count)) throw new RangeError('Ongeldige vlootgrootte');
  const safety = createFlightSafety();
  const hidden = Math.floor(random() * sectors.length);
  const columns = Math.ceil(Math.sqrt(count));
  const rows = Math.ceil(count / columns);
  const drones = Array.from({ length: count }, (_, id) => ({
    id, x: (id % columns + .5) / columns, z: (Math.floor(id / columns) + .5) / rows,
    altitude: 0, mode: 'grond', battery: 95, phase: (id * 2.4) % (2 * Math.PI),
  }));
  const state = { drones, elapsed: 0, running: false, stopped: false, fault: '', winner: '', searched: [], message: 'Klaar voor de eerste vlucht.' };
  function act(action, value) {
    if (action === 'stop') {
      safety.stop();
      state.stopped = true;
      state.message = 'Noodstop vergrendeld. Alle bereikbare toestellen landen.';
    } else if (action === 'start' && !state.stopped) {
      state.running = true;
      state.message = 'Zoek de fles. Kies een sector voordat de vloot hem doorzoekt.';
    } else if (action === 'fault' && faults.includes(value) && state.running && !state.stopped) {
      state.fault = value;
      state.message = 'Storing actief: ' + value;
    } else if (action === 'search' && sectors.includes(value) && state.running && !state.stopped && !state.winner) {
      if (state.searched.includes(value)) return;
      state.searched.push(value);
      if (value === sectors[hidden]) state.winner = 'Publiek vindt de fles in ' + value;
      state.message = state.winner || 'Sector ' + value + ' is leeg.';
    }
  }
  function tick(dt) {
    if (!state.running) return;
    const previous = state.elapsed;
    state.elapsed += dt;
    for (const d of drones) {
      d.battery = Math.max(0, d.battery - dt * .04);
      if (state.fault === 'batterij' && d.id === 0) d.battery = 15;
      const decision = safety.evaluate(d.id, {
        altitude: d.altitude, batteryPercent: d.battery, windMps: state.fault === 'wind' ? 8 : 2,
        raining: state.fault === 'regen', linkAgeSeconds: state.fault === 'verbinding' && d.id === 0 ? 3 : 0,
        missing: state.fault === 'verdwenen' && d.id === 0,
      }, dt);
      d.mode = decision.mode;
      if (d.mode === 'unknown') continue;
      d.altitude = d.mode === 'ready' ? Math.min(3, d.altitude + dt) : decision.altitude;
      if (d.mode === 'ready') d.phase += dt * .55;
    }
    // Each sector has one designated scout. Its virtual inspection completes
    // in the scheduled time slot if that scout is still flying.
    const slot = Math.floor(state.elapsed / 6);
    if (!state.winner && slot > Math.floor(previous / 6) && (slot - 1) % 6 === hidden
      && drones[hidden].mode === 'ready') {
      state.winner = 'Vloot vindt de fles in ' + sectors[hidden];
      state.message = state.winner;
    }
  }
  return { state, act, tick };
}
