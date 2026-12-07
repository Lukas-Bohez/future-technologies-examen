import assert from 'node:assert/strict';
import test from 'node:test';
import { createFlightSafety } from './flight-safety.mjs';

const normal = { altitude: 3, batteryPercent: 80, windMps: 1, linkAgeSeconds: 0, raining: false };
for (const fault of [{ batteryPercent: 20 }, { linkAgeSeconds: 2 }, { windMps: 10 }, { raining: true }]) {
  test('Gecontroleerde landing bij ' + JSON.stringify(fault), () => {
    const controller = createFlightSafety();
    assert.equal(controller.evaluate(1, normal, 1).mode, 'ready');
    const landing = controller.evaluate(1, { ...normal, ...fault }, 1);
    assert.equal(landing.mode, 'landing');
    assert.equal(landing.altitude, 2.4);
    assert.equal(controller.evaluate(1, normal, 10).mode, 'landed');
    assert.equal(controller.evaluate(2, normal, 1).mode, 'ready');
  });
}
test('Noodstop voor de eerste vlucht blokkeert alle 1000 starts', () => {
  const controller = createFlightSafety();
  controller.stop();
  for (let id = 0; id < 1000; id++)
    assert.equal(controller.evaluate(id, { ...normal, altitude: 0 }, 1).mode, 'landed');
});
test('Verdwenen drone blijft onbekend tot telemetrie terugkeert', () => {
  const controller = createFlightSafety();
  assert.equal(controller.evaluate(1, null, 1).mode, 'unknown');
  assert.equal(controller.evaluate(1, normal, 1).mode, 'landing');
});
