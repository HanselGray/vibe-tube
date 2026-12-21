import type { FxFactory, FxEnv } from './engine';

// Terminal: the fireworks of the ncurses demo programs (`firework` in ncurses-examples),
// played on the page's character grid. A press on empty background sends a rocket up
// from the status line to the pressed spot, where it bursts into `*`, `+` and `.` in
// one of the terminal's colours. The sparks are real bodies: gravity, air drag, wind
// from a fast pointer, a bounce off the player's top edge. The heavy ones outlive the
// burst, fall, and settle on the status line as a heap that slides like sand. A pointer
// swept through the heap kicks it back into the air, a full bottom row scrolls away as
// a full line does in a terminal. The heap is a visitor for a few seconds, not furniture:
// it lifts off and fades at the first movement after it has lain still for HOLD seconds,
// when the page scrolls and when the route changes, so it never stays on text somebody wants to read. One
// small rocket goes up when the look starts, as a hint; after that the page is still
// until the visitor presses.
//
// Everything is drawn in whole cells: positions are continuous, the picture is not.

const MAX = 320; // bodies alive at once
const STEP = 1 / 30; // the simulation's own pace, steady whatever the display rate
const ROW = 18; // cell height in px; the width is measured from the font
const CAP = 3; // the heap's height limit, in rows
const G = 900; // px/s²
const HOLD = 8; // seconds the heap may lie still before it leaves
const ROCKET = 1, SPARK = 2, EMBER = 3;
const GLYPHS = ['|', '*', '+', '.', 'o', ':', '.', "'"];
const WHITE = 6;

const fx: FxFactory = (env) => {
  const px = new Float32Array(MAX), py = new Float32Array(MAX), vx = new Float32Array(MAX), vy = new Float32Array(MAX);
  const age = new Float32Array(MAX), life = new Float32Array(MAX), goal = new Float32Array(MAX);
  const kind = new Uint8Array(MAX), ink = new Uint8Array(MAX), glyph = new Uint8Array(MAX), hops = new Uint8Array(MAX);
  let alive = 0, acc = 0, next = 0;
  let cw = 8.4, font = '', floor = 0, ncol = 0, filled = 0;
  let heap = new Uint8Array(0), high = new Uint8Array(0); // heap[col * CAP + row] = glyph + 1 | ink << 4
  let inks: string[] = [];
  let greeted = false, greetAt = -1, lastAuto = 0, sweep = 0;
  let restAt = 0, leaving = false, here = ''; // when the heap last moved, whether it is on its way out, and the page it fell on

  function layout(e: FxEnv) {
    font = `14px ${e.color('--font') || 'monospace'}`;
    e.ctx.font = font;
    cw = e.ctx.measureText('M').width || 8.4;
    floor = e.h - (parseFloat(e.color('--bottom-bar')) || 0);
    const n = Math.ceil(e.w / cw);
    if (n !== ncol) {
      // A new width is a new grid: keep the columns that still exist.
      const h2 = new Uint8Array(n * CAP), t2 = new Uint8Array(n);
      h2.set(heap.subarray(0, Math.min(heap.length, h2.length)));
      t2.set(high.subarray(0, Math.min(high.length, n)));
      heap = h2;
      high = t2;
      ncol = n;
      sweep = 0;
      filled = 0;
      for (let c = 0; c < n; c++) if (high[c]) filled++;
    }
  }
  function paint(e: FxEnv) {
    // The terminal's own colours: bright on the dark profile, the darker set on the light one.
    inks = [e.color('--accent'), e.color('--cyan'), e.color('--yellow'), e.dark ? '#ad7fa8' : '#75507b', e.color('--blue'), e.color('--danger'), e.color('--text')];
  }
  layout(env);
  paint(env);

  function spawn(k: number, x: number, y: number, dx: number, dy: number, c: number, g: number, ttl: number): number {
    if (alive >= MAX) return -1;
    while (kind[next]) next = (next + 1) % MAX;
    const i = next;
    kind[i] = k; px[i] = x; py[i] = y; vx[i] = dx; vy[i] = dy; ink[i] = c; glyph[i] = g; life[i] = ttl; age[i] = 0; hops[i] = 0;
    alive++;
    return i;
  }
  const kill = (i: number) => ((kind[i] = 0), alive--);

  function launch(e: FxEnv, x: number, y: number) {
    const col = Math.max(0, Math.min(ncol - 1, Math.floor(x / cw)));
    const from = floor - high[col] * ROW;
    const rise = from - y;
    const c = Math.floor(Math.random() * 6);
    if (rise < ROW * 2) return burst(e, x, Math.min(y, from - ROW), c);
    const i = spawn(ROCKET, x, from, 0, -Math.sqrt(2 * G * rise), c, 0, 9);
    if (i >= 0) goal[i] = y;
  }

  function burst(e: FxEnv, x: number, y: number, c: number) {
    const n = Math.round((20 + Math.random() * 10) * e.quality * Math.max(0.6, Math.min(1, e.w / 1400)));
    const turn = Math.random() * 6.283;
    for (let k = 0; k < n; k++) {
      const a = turn + (k / n) * 6.283 + (Math.random() - 0.5) * 0.3;
      const heavy = k % 3 === 0;
      const v = (heavy ? 120 : 190) + Math.random() * 170;
      spawn(heavy ? EMBER : SPARK, x, y, Math.cos(a) * v, Math.sin(a) * v - 60, Math.random() < 0.18 ? WHITE : c, heavy ? 3 + Math.floor(Math.random() * 4) : 1, heavy ? 7 : 0.8 + Math.random() * 0.7);
    }
    // A burst close to the heap throws its top layer.
    if (y > floor - ROW * 7) {
      const c0 = Math.floor(x / cw);
      for (let d = -6; d <= 6; d++) pop(c0 + d, d * 26 + (Math.random() - 0.5) * 40, -(260 - Math.abs(d) * 22));
    }
  }

  /** Takes the top cell of a column back into the air. */
  function pop(col: number, dx: number, dy: number) {
    if (col < 0 || col >= ncol || !high[col]) return;
    const cell = heap[col * CAP + --high[col]];
    heap[col * CAP + high[col]] = 0;
    if (!high[col]) filled--;
    spawn(EMBER, (col + 0.5) * cw, floor - (high[col] + 0.5) * ROW, dx, dy, cell >> 4, (cell & 15) - 1, 7);
  }

  /** An ember comes to rest. It slides to a lower neighbour first, as sand does. */
  function settle(i: number, col: number) {
    for (let n = 0; n < 3; n++) {
      const l = col > 0 && high[col - 1] < high[col], r = col < ncol - 1 && high[col + 1] < high[col];
      if (l && r) col += Math.random() < 0.5 ? -1 : 1;
      else if (l) col--;
      else if (r) col++;
      else break;
    }
    if (high[col] < CAP) {
      if (!filled) here = location.href;
      if (!high[col]) filled++;
      heap[col * CAP + high[col]++] = (glyph[i] + 1) | (ink[i] << 4);
    }
    kill(i);
    if (filled === ncol) {
      // The bottom row is full from edge to edge: it scrolls off.
      filled = 0;
      for (let c = 0; c < ncol; c++) {
        heap.copyWithin(c * CAP, c * CAP + 1, c * CAP + CAP);
        heap[c * CAP + CAP - 1] = 0;
        if (--high[c]) filled++;
      }
    }
  }

  function step(e: FxEnv) {
    const p = e.pointer, shift = e.scrollV * STEP * 0.85;
    const speed2 = p.inside ? p.vx * p.vx + p.vy * p.vy : 0;
    const windy = speed2 > 3600;
    const wx = Math.max(-1400, Math.min(1400, p.vx)), wy = Math.max(-1400, Math.min(1400, p.vy));
    const hosts = e.rects('.phost');
    for (let i = 0; i < MAX; i++) {
      const k = kind[i];
      if (!k) continue;
      age[i] += STEP;
      if (k === ROCKET) {
        vy[i] += G * STEP;
        py[i] += vy[i] * STEP;
        if (vy[i] >= -40 || py[i] <= goal[i]) {
          burst(e, px[i], py[i], ink[i]);
          kill(i);
        } else if (((age[i] / STEP) | 0) % 2 === 0) spawn(SPARK, px[i], py[i] + ROW, 0, 30, WHITE, 7, 0.3);
        continue;
      }
      if (age[i] > life[i]) {
        kill(i);
        continue;
      }
      const drag = k === EMBER ? 0.9 : 2.2;
      vx[i] -= vx[i] * drag * STEP;
      vy[i] += (G * (k === EMBER ? 0.75 : 0.4) - vy[i] * drag) * STEP;
      if (windy) {
        const dx = px[i] - p.x, dy = py[i] - p.y, d2 = dx * dx + dy * dy;
        if (d2 < 19600) {
          const f = (1 - d2 / 19600) * 5 * STEP;
          vx[i] += (wx - vx[i]) * f;
          vy[i] += (wy - vy[i]) * f * 0.6;
        }
      }
      const y0 = py[i];
      px[i] += vx[i] * STEP;
      py[i] += vy[i] * STEP - shift;
      const x = px[i], y = py[i];
      if (x < 0 || x >= e.w || y < -200) {
        kill(i);
        continue;
      }
      // The player: land on its top edge and bounce, never cross it.
      let gone = false;
      for (let h = 0; h < hosts.length; h++) {
        const b = hosts[h];
        if (x < b.left || x > b.right || y < b.top || y > b.bottom) continue;
        if (y0 <= b.top + 1 && vy[i] > 0) {
          py[i] = b.top - 1;
          vy[i] *= -0.35;
          vx[i] *= 0.7;
          if (vy[i] > -40) life[i] = Math.min(life[i], age[i] + 0.5); // at rest on the edge it burns out
        } else gone = true;
      }
      if (gone) {
        kill(i);
        continue;
      }
      const col = Math.floor(x / cw);
      if (py[i] >= floor - high[col] * ROW - ROW * 0.5) {
        if (k === SPARK) kill(i);
        else if (vy[i] > 150 && !hops[i]) {
          hops[i] = 1;
          py[i] = floor - high[col] * ROW - ROW * 0.5;
          vy[i] *= -0.32;
        } else settle(i, col);
      }
    }
  }

  function draw(e: FxEnv) {
    const ctx = e.ctx, hosts = e.rects('.phost');
    const dim = e.dark ? 0.62 : 0.72;
    ctx.font = font;
    ctx.textBaseline = 'alphabetic';
    let last = -1;
    for (let i = 0; i < MAX; i++) {
      const k = kind[i];
      if (!k) continue;
      // Snap to the cell grid, counted up from the status line.
      const x = Math.floor(px[i] / cw) * cw, row = Math.round((floor - py[i]) / ROW - 0.5);
      if (row < 0) continue;
      const y = floor - row * ROW;
      let hidden = false;
      for (let h = 0; h < hosts.length; h++) {
        const b = hosts[h];
        if (x + cw > b.left && x < b.right && y > b.top && y - ROW < b.bottom) hidden = true;
      }
      if (hidden) continue;
      let g = glyph[i], a = dim;
      if (k === SPARK && g === 1) {
        const f = age[i] / life[i];
        g = f < 0.4 ? 1 : f < 0.75 ? 2 : 3;
        a = dim * (1 - f * f * 0.7);
      } else if (k === SPARK) a = dim * (1 - age[i] / life[i]);
      if (ink[i] !== last) ctx.fillStyle = inks[(last = ink[i])];
      ctx.globalAlpha = a;
      ctx.fillText(GLYPHS[g], x, y - 5);
    }
    ctx.globalAlpha = dim * 0.8;
    for (let c = 0; c < ncol; c++) {
      for (let r = 0; r < high[c]; r++) {
        const cell = heap[c * CAP + r];
        if (cell >> 4 !== last) ctx.fillStyle = inks[(last = cell >> 4)];
        ctx.fillText(GLYPHS[(cell & 15) - 1], c * cw, floor - r * ROW - 5);
      }
    }
    ctx.globalAlpha = 1;
  }

  /** A spot for a rocket nobody asked for: upper half, clear of the player. */
  function auto(e: FxEnv) {
    const hosts = e.rects('.phost');
    for (let n = 0; n < 5; n++) {
      const x = e.w * (0.1 + Math.random() * 0.8), y = e.h * (0.22 + Math.random() * 0.3);
      let clear = true;
      for (const b of hosts) if (x > b.left - 150 && x < b.right + 150 && y > b.top - 150 && y < b.bottom + 60) clear = false;
      if (clear) return launch(e, x, y);
    }
  }

  return {
    frame(e, dt, t) {
      if (greetAt < 0) greetAt = t + 1.4;
      if (!greeted && t >= greetAt) {
        greeted = true;
        lastAuto = t;
        auto(e);
      } else if (greeted && !alive && t - lastAuto > 120 && (e.pointer.inside || e.scrollV)) {
        // Rarely, and only while somebody is here, another one.
        lastAuto = t;
        auto(e);
      }
      // A pointer swept through the heap kicks its top layer up.
      const p = e.pointer;
      if (p.inside && filled && p.y > floor - (CAP + 1) * ROW && p.y < floor + ROW) {
        const s = Math.hypot(p.vx, p.vy);
        if (s > 260) {
          const c = Math.floor(p.x / cw), lift = Math.min(520, 140 + s * 0.25);
          for (let d = -1; d <= 1; d++) pop(c + d, p.vx * 0.3 + (Math.random() - 0.5) * 60, -lift * (0.7 + Math.random() * 0.5));
        }
      }
      // The heap leaves when it has lain still long enough, when the page scrolls under it
      // and when the visitor goes to another page. Once it starts to leave it goes entirely.
      // The loop sleeps while the heap lies still, so the clock is read on the next frame:
      // the first pointer move or scroll after HOLD seconds sends it off.
      if (alive || !filled) restAt = t;
      if (!filled) leaving = false;
      else {
        if (t - restAt > HOLD || Math.abs(e.scrollV) > 80 || location.href !== here) leaving = true;
        for (let n = 0; leaving && n < 8 && filled; n++) {
          while (!high[sweep]) sweep = (sweep + 1) % ncol;
          const cell = heap[sweep * CAP + --high[sweep]];
          heap[sweep * CAP + high[sweep]] = 0;
          if (!high[sweep]) filled--;
          spawn(SPARK, (sweep + 0.5) * cw, floor - (high[sweep] + 0.5) * ROW - 1, 0, -160, cell >> 4, (cell & 15) - 1, 0.45);
          sweep = (sweep + 7) % ncol;
        }
      }
      acc = Math.min(acc + dt, STEP * 3);
      while (acc >= STEP) {
        acc -= STEP;
        if (alive) step(e);
      }
      draw(e);
      return alive > 0 || !greeted;
    },
    tap(e, x, y) {
      if (y < floor) launch(e, x, y);
    },
    resize: layout,
    restyle(e) {
      layout(e);
      paint(e);
    }
  };
};
export default fx;
