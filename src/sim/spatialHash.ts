/**
 * Ruimtelijke hash: vindt buren in O(1) per drone in plaats van alle 1000 af te lopen.
 * Punten worden per cel in een gelinkte lijst bewaard (head/next), zonder allocaties per tick.
 */
export class SpatialHash {
  private readonly head: Int32Array;
  private next: Int32Array;
  private readonly mask: number;
  readonly cellSize: number;

  constructor(cellSize: number, capacity: number, tableBits = 12) {
    this.cellSize = cellSize;
    this.head = new Int32Array(1 << tableBits);
    this.mask = (1 << tableBits) - 1;
    this.next = new Int32Array(capacity);
  }

  private key(ix: number, iy: number, iz: number): number {
    return ((Math.imul(ix, 73856093) ^ Math.imul(iy, 19349663) ^ Math.imul(iz, 83492791)) >>> 0) & this.mask;
  }

  /** Bouw de hash opnieuw op voor `count` punten in `pos` (x,y,z per punt). */
  build(pos: Float32Array, count: number, include: (i: number) => boolean = () => true): void {
    if (this.next.length < count) this.next = new Int32Array(count);
    this.head.fill(-1);
    const s = 1 / this.cellSize;
    for (let i = 0; i < count; i++) {
      if (!include(i)) continue;
      const k = this.key(Math.floor(pos[i * 3] * s), Math.floor(pos[i * 3 + 1] * s), Math.floor(pos[i * 3 + 2] * s));
      this.next[i] = this.head[k];
      this.head[k] = i;
    }
  }

  /** Roept `visit(j)` op voor elk punt in de 27 cellen rond (x, y, z). Kan dubbels geven bij hash-botsingen niet: elke cel 1x. */
  query(x: number, y: number, z: number, visit: (j: number) => void): void {
    const s = 1 / this.cellSize;
    const cx = Math.floor(x * s);
    const cy = Math.floor(y * s);
    const cz = Math.floor(z * s);
    const seen = this.seenKeys;
    let n = 0;
    for (let dx = -1; dx <= 1; dx++)
      for (let dy = -1; dy <= 1; dy++)
        for (let dz = -1; dz <= 1; dz++) {
          const k = this.key(cx + dx, cy + dy, cz + dz);
          let dup = false;
          for (let m = 0; m < n; m++) if (seen[m] === k) dup = true;
          if (dup) continue;
          seen[n++] = k;
          for (let j = this.head[k]; j !== -1; j = this.next[j]) visit(j);
        }
  }

  private readonly seenKeys = new Int32Array(27);
}
