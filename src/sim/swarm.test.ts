import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { isAirborne, Mode, Reason } from "./modes.ts";
import { Simulation } from "./simulation.ts";
import { DRONE, RULES } from "./specs.ts";
import { GEOFENCE } from "./world.ts";

/** Zwerm in de lucht, klaar voor een test. */
function airborne(count: number, opts: { player?: boolean; seed?: number } = {}): Simulation {
  const sim = new Simulation({ count, ...opts });
  assert.equal(sim.swarm.testKillSwitch().ok, true);
  assert.equal(sim.swarm.takeoff().ok, true);
  sim.run(25 + count / 50);
  return sim;
}

const modes = (sim: Simulation) => [...sim.swarm.mode] as Mode[];
const all = (sim: Simulation, m: Mode) => modes(sim).every((x) => x === m);
const noneLost = (sim: Simulation) => {
  const s = sim.swarm.stats;
  assert.equal(s.ditched, 0, "geen enkele drone in zee");
  assert.equal(s.crashedOnLand, 0, "geen enkele drone neergestort");
  assert.equal(s.collisions, 0, "geen botsingen");
  assert.equal(s.personHits, 0, "niemand geraakt");
};

describe("eerste vlucht", () => {
  it("stijgt niet op voor de kill switch getest is", () => {
    const sim = new Simulation({ count: 10 });
    const r = sim.swarm.takeoff();
    assert.equal(r.ok, false);
    assert.match(r.problems.join(" "), /kill switch/i);
    assert.ok(all(sim, Mode.Landed));
  });

  it("weigert op te stijgen in regen of te veel wind", () => {
    const sim = new Simulation({ count: 10 });
    sim.swarm.testKillSwitch();
    sim.world.weather.rain = 0.3;
    assert.equal(sim.swarm.takeoff().ok, false);
    sim.world.weather.rain = 0;
    sim.world.weather.windSpeed = 12;
    assert.equal(sim.swarm.takeoff().ok, false);
  });

  it("kill switch-test kan niet terwijl er drones vliegen", () => {
    const sim = airborne(10);
    assert.equal(sim.swarm.testKillSwitch().ok, false);
  });
});

describe("kill switch", () => {
  it("zet in één tick de motoren van alle 1000 drones uit", () => {
    const sim = airborne(1000);
    assert.ok(modes(sim).some((m) => isAirborne(m)), "drones vliegen");
    sim.swarm.kill();
    sim.tick();
    for (const m of modes(sim)) assert.ok(!isAirborne(m), `geen drone meer onder controle in de lucht (modus ${m})`);
  });

  it("blijft vergrendeld: opnieuw opstijgen kan pas na inspectie", () => {
    const sim = airborne(5);
    sim.swarm.kill();
    sim.run(10);
    assert.equal(sim.swarm.takeoff().ok, false);
    sim.swarm.resetKill();
    assert.ok(sim.swarm.preflight().every((p) => !/Noodstop/.test(p)));
  });
});

describe("iedereen landen", () => {
  it("1000 drones landen op de kade: geen enkele in zee, geen botsing, nooit laag boven mensen", () => {
    const sim = airborne(1000);
    sim.run(20);
    sim.swarm.landEveryone();
    sim.run(150);
    assert.ok(all(sim, Mode.Landed), `alles geland: ${JSON.stringify(sim.swarm.counts())}`);
    noneLost(sim);
    assert.equal(sim.swarm.stats.overPeopleSeconds, 0);
  });
});

describe("verbinding weg", () => {
  it("eerst stilhangen, na 3 s terugkeren en veilig landen", () => {
    const sim = airborne(30);
    sim.swarm.linkOutage = 10;
    sim.run(1.6);
    assert.ok(modes(sim).every((m) => m === Mode.Hold), "na 1 s: stilhangen");
    sim.run(2.5);
    // Wie nog boven zijn eigen platform hing (net opgestegen), landt meteen; de rest keert terug.
    assert.ok(modes(sim).every((m) => m === Mode.ReturnHome || m === Mode.Landing), "na 3 s: terugkeren");
    assert.ok([...sim.swarm.reason].every((r) => r === Reason.LinkLost));
    sim.run(120);
    assert.ok(all(sim, Mode.Landed));
    noneLost(sim);
  });

  it("een korte onderbreking: stilhangen en daarna gewoon verder", () => {
    const sim = airborne(10);
    sim.swarm.linkOutage = 1.5;
    sim.run(1.4);
    assert.ok(modes(sim).every((m) => m === Mode.Hold));
    sim.run(2);
    assert.ok(modes(sim).every((m) => m === Mode.Mission));
  });
});

describe("batterij", () => {
  it("bijna leeg boven zee: keert tijdig terug en haalt de kade", () => {
    const sim = airborne(50);
    sim.swarm.setMission("search");
    sim.run(40);
    for (let i = 0; i < sim.swarm.n; i++) sim.swarm.batteryWh[i] = DRONE.batteryWh * 0.2;
    sim.run(200);
    assert.ok(all(sim, Mode.Landed), JSON.stringify(sim.swarm.counts()));
    noneLost(sim);
    assert.ok([...sim.swarm.reason].some((r) => r === Reason.BatteryLow || r === Reason.BatteryCritical));
  });
});

describe("golven", () => {
  it("geen drone komt in het water, ook niet bij hoge golven en een monstergolf", () => {
    const sim = airborne(60);
    sim.swarm.setMission("search");
    sim.world.weather.windSpeed = sim.world.weather.targetWind = 8;
    sim.run(30);
    sim.swarm.inject("rogueWave");
    let minClearance = Infinity;
    for (let k = 0; k < 60 * 50; k++) {
      sim.tick();
      for (let i = 0; i < sim.swarm.n; i++) {
        if (!isAirborne(sim.swarm.mode[i] as Mode)) continue;
        const x = sim.swarm.pos[i * 3], y = sim.swarm.pos[i * 3 + 1], z = sim.swarm.pos[i * 3 + 2];
        if (sim.world.isWater(x, z)) minClearance = Math.min(minClearance, y - sim.world.ocean.heightAt(x, z, sim.world.time));
      }
    }
    assert.ok(minClearance > 1, `minimale afstand tot het water: ${minClearance.toFixed(2)} m`);
    noneLost(sim);
  });

  it("de speler kan niet onder de golfgrens sturen", () => {
    const sim = airborne(5, { player: true });
    const s = sim.swarm;
    s.playerInput.z = 0.6;
    sim.run(12);
    s.playerInput.z = 0;
    s.playerInput.y = -1;
    let min = Infinity;
    for (let k = 0; k < 20 * 50; k++) {
      sim.tick();
      const [x, y, z] = [s.pos[0], s.pos[1], s.pos[2]];
      if (sim.world.isWater(x, z)) min = Math.min(min, y - sim.world.ocean.heightAt(x, z, sim.world.time));
    }
    assert.ok(min > 2, `speler bleef ${min.toFixed(2)} m boven het water`);
    assert.equal(s.mode[0], Mode.Mission);
  });
});

describe("weer", () => {
  it("storm: drones keren laag terug en landen, geen enkele in zee", () => {
    const sim = airborne(100);
    sim.swarm.inject("storm");
    sim.run(180);
    assert.ok(all(sim, Mode.Landed), JSON.stringify(sim.swarm.counts()));
    noneLost(sim);
    assert.ok([...sim.swarm.reason].some((r) => r === Reason.Wind));
  });

  it("regen: alle drones keren terug (niet waterdicht)", () => {
    const sim = airborne(40);
    sim.swarm.inject("rain");
    sim.run(150);
    assert.ok(all(sim, Mode.Landed));
    noneLost(sim);
  });
});

describe("storingen", () => {
  it("een drone verdwijnt: vluchtleiding ziet 'vermist' met laatst gekende positie", () => {
    const sim = airborne(20);
    sim.swarm.inject("vanish");
    sim.run(5);
    const lost = [...Array(sim.swarm.n).keys()].filter((i) => sim.swarm.visibleMode(i) === Mode.Lost);
    assert.equal(lost.length, 1);
    const i = lost[0];
    assert.ok(Number.isFinite(sim.swarm.lastKnown[i * 3]));
    // De andere drones vliegen gewoon verder.
    const others = [...Array(sim.swarm.n).keys()].filter((j) => j !== i);
    assert.ok(others.every((j) => sim.swarm.mode[j] === Mode.Mission));
  });

  it("motordefect: die drone valt, de rest blijft veilig en niemand wordt geraakt", () => {
    const sim = airborne(20);
    sim.swarm.inject("motorFailure");
    sim.run(10);
    assert.equal(modes(sim).filter((m) => m === Mode.Crashed).length, 1);
    assert.equal(sim.swarm.stats.personHits, 0);
    assert.equal(modes(sim).filter((m) => m === Mode.Mission).length, 19);
  });

  it("GPS weg: met een buur in de buurt keert de drone terug via coöperatieve positionering", () => {
    const sim = airborne(30);
    sim.swarm.gpsOk[3] = 0;
    sim.run(1);
    assert.equal(sim.swarm.mode[3], Mode.ReturnHome);
    assert.equal(sim.swarm.reason[3], Reason.Gps);
    sim.run(120);
    assert.equal(sim.swarm.mode[3], Mode.Landed);
  });
});

describe("grenzen", () => {
  it("de speler raakt niet buiten de geofence, hoe hard hij ook stuurt", () => {
    const sim = airborne(3, { player: true });
    const s = sim.swarm;
    s.playerInput.x = 1;
    s.playerInput.y = 1;
    let maxDist = 0;
    let maxAlt = 0;
    for (let k = 0; k < 60 * 50; k++) {
      sim.tick();
      maxDist = Math.max(maxDist, Math.hypot(s.pos[0] - GEOFENCE.x, s.pos[2] - GEOFENCE.z));
      maxAlt = Math.max(maxAlt, s.pos[1]);
    }
    assert.ok(maxDist < GEOFENCE.radius + 3, `max afstand ${maxDist.toFixed(1)} m`);
    assert.ok(maxAlt < RULES.geofenceAltitude + 2, `max hoogte ${maxAlt.toFixed(1)} m`);
  });

  it("dezelfde seed geeft exact dezelfde vlucht", () => {
    const a = airborne(50, { seed: 9 });
    const b = airborne(50, { seed: 9 });
    a.run(10);
    b.run(10);
    assert.deepEqual([...a.swarm.pos], [...b.swarm.pos]);
  });
});
