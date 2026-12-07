import { Swarm, type SwarmOptions } from "./swarm.ts";
import { World } from "./world.ts";

/** Vaste tijdstap: 50 Hz, zoals een flight controller zijn positielus draait. */
export const DT = 1 / 50;

/** Wereld + zwerm samen, met een vaste tijdstap los van de framerate. */
export class Simulation {
  readonly world: World;
  readonly swarm: Swarm;
  private acc = 0;

  constructor(opts: Omit<SwarmOptions, "world"> & { seed?: number }) {
    this.world = new World(opts.seed ?? 1);
    this.swarm = new Swarm({ ...opts, world: this.world });
  }

  /** Voer zoveel vaste stappen uit als nodig voor `elapsed` seconden. Geeft het aantal stappen terug. */
  advance(elapsed: number, maxSteps = 6): number {
    this.acc = Math.min(this.acc + elapsed, maxSteps * DT);
    let steps = 0;
    while (this.acc >= DT) {
      this.tick();
      this.acc -= DT;
      steps++;
    }
    return steps;
  }

  tick(): void {
    this.world.step(DT);
    this.swarm.step(DT);
  }

  /** Simuleer `seconds` seconden in één keer (voor tests). */
  run(seconds: number): void {
    const steps = Math.round(seconds / DT);
    for (let k = 0; k < steps; k++) this.tick();
  }
}
