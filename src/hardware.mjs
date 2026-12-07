const el = id => document.getElementById(id);
const pilotURL = './api/hardware/pilot';
const formatHeight = new Intl.NumberFormat('nl-BE', { maximumFractionDigits: 2 });
let hardware = null;
let measurement = null;
let pendingAction = '';
let actionVersion = 0;

function show(id, text) {
  const node = el(id);
  if (node.textContent !== text) node.textContent = text;
}

function render() {
  const valid = measurement?.status === 'ontvangen';
  const battery = valid && Number.isFinite(measurement.battery_percent) ? measurement.battery_percent : null;
  const height = valid && Number.isFinite(measurement.height_m) ? measurement.height_m : null;
  show('measurement', valid ? 'Telemetrie ontvangen' : measurement?.status === 'uitgeschakeld'
    ? 'De telemetrie-ontvanger staat uit.' : 'Geen recente telemetrie.');
  show('battery', battery === null ? '—' : battery + '%');
  show('height', height === null ? '—' : formatHeight.format(height) + ' m');

  const enabled = typeof hardware?.connected === 'boolean';
  const pilotStatus = enabled ? hardware.killed ? 'Noodstop vergrendeld · motorstatus onbekend'
    : hardware.kill_tested ? 'Grondtest bevestigd'
    : hardware.connected ? 'SDK-verbinding actief' : 'Tello-piloot staat klaar'
    : 'Hardwarebediening is hier niet beschikbaar.';
  show('pilot-status', pilotStatus);
  el('connect').disabled = !enabled || !!pendingAction || hardware.connected || hardware.killed;
  el('test-kill').disabled = !enabled || !!pendingAction || !hardware.connected || hardware.killed ||
    hardware.flying || height === null || Math.abs(height) > .1;
  el('kill').disabled = !enabled || pendingAction === 'kill';
}

async function get(url) {
  const response = await fetch(url, { cache: 'no-store', signal: AbortSignal.timeout(2000) });
  return response.ok ? response.json() : null;
}

async function poll() {
  const version = actionVersion;
  const [values, pilot] = await Promise.allSettled([get('./api/hardware/telemetry'), get(pilotURL)]);
  measurement = values.status === 'fulfilled' ? values.value : null;
  if (version === actionVersion && !pendingAction) hardware = pilot.status === 'fulfilled' ? pilot.value : null;
  render();
  setTimeout(poll, 350);
}

async function command(action) {
  if (pendingAction && (action !== 'kill' || pendingAction === 'kill')) return;
  const version = ++actionVersion;
  pendingAction = action;
  show('feedback', action === 'kill' ? 'Noodstopverzoek wordt verzonden…' : 'Wachten op antwoord…');
  render();
  try {
    const response = await fetch(pilotURL, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action }),
      signal: AbortSignal.timeout(4000),
    });
    const result = await response.json();
    if (version !== actionVersion) return;
    hardware = result.status || result;
    show('feedback', response.ok ? action === 'kill' ? 'Noodstop vergrendeld op de server. Controleer het toestel.' : 'Opdracht bevestigd.'
      : result.error || 'Opdracht geweigerd.');
  } catch {
    if (version === actionVersion) show('feedback', 'Geen bevestiging van de server. Controleer de status op het toestel.');
  } finally {
    if (version === actionVersion) { pendingAction = ''; render(); }
  }
}

for (const action of ['connect', 'test-kill', 'kill']) el(action).addEventListener('click', () => command(action));
poll();
