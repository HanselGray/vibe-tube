import type { FxEnv, FxFactory } from './engine';

// Christmas: snow with a little physics.
//   - The far snow is a CSS layer behind the page (styles/skins/xmas.css). It runs on the
//     compositor and never stops. What is drawn here is the near snow, the part that
//     answers the visitor. It fades in when the pointer moves, the page scrolls or the
//     background is pressed, and fades out HOLD seconds after the last of those. Then the
//     loop sleeps and only the bank stays on the canvas. A full-window canvas that
//     repaints every frame is not free, so it runs only while someone is there to see it.
//   - Flakes of three sizes fall at their own terminal speed and sway. A slow wind leans
//     the whole fall; a quick sweep of the pointer raises a gust, and the flakes close to
//     the pointer are carried along with it. Scrolling lifts or presses the fall.
//   - Flakes settle into a low bank along the bottom edge of the window, and on the top
//     edge of the miniplayer. Each is a height field: a landing adds a little, steep
//     slopes slide, and the snow packs down over time, so the bank finds a level and stays
//     under BANK_MAX. It sits above var(--bottom-bar); toasts are drawn over the canvas.
//   - The pointer ploughs through settled snow and kicks it up as powder, which falls
//     and settles again.
//   - A press on empty page background scoops a snowball out of the bank and throws it
//     in an arc to the spot. It bursts into powder there, pushes the flakes around it
//     away and leaves a mark that slides and melts.
// Everything lives in typed arrays sized once; a frame allocates nothing.

const COL = 3; // width of one column of a height field, px
const BANK_MAX = 14, BANK_MAX_NARROW = 9, SHELF_MAX = 6.5;
const REPOSE = 1.1; // steepest height step between two columns before snow slides
const PACK = 0.008; // share of its height a column loses per second
const G_BALL = 2600, G_PUFF = 520;
const FLAKES = 150, PUFFS = 160, BALLS = 3, SPLATS = 4, SHELF_COLS = 170;
const PLOUGH = 11; // radius of the pointer as it pushes through settled snow
const REACH = 95; // how far from the pointer a flake still feels it
const HOLD = 8, FADE_IN = 0.7, FADE_OUT = 2; // seconds: how long the near snow outlasts the visitor's last move, and its fades

const fx: FxFactory = (env) => {
  const { ctx } = env;
  // Flakes. The index picks the size class (i % 3), so each class is drawn as one path.
  const fxX = new Float32Array(FLAKES), fxY = new Float32Array(FLAKES), fVx = new Float32Array(FLAKES), fVy = new Float32Array(FLAKES);
  const fR = new Float32Array(FLAKES), fFall = new Float32Array(FLAKES), fPh = new Float32Array(FLAKES);
  // Powder: kicked-up snow and what a snowball bursts into.
  const pX = new Float32Array(PUFFS), pY = new Float32Array(PUFFS), pVx = new Float32Array(PUFFS), pVy = new Float32Array(PUFFS);
  const pR = new Float32Array(PUFFS), pLife = new Float32Array(PUFFS);
  // Snowballs in flight, and the marks they leave.
  const bX = new Float32Array(BALLS), bY = new Float32Array(BALLS), bVx = new Float32Array(BALLS), bVy = new Float32Array(BALLS), bT = new Float32Array(BALLS);
  const sX = new Float32Array(SPLATS), sY = new Float32Array(SPLATS), sAge = new Float32Array(SPLATS).fill(9), sRot = new Float32Array(SPLATS);
  const shelf = new Float32Array(SHELF_COLS);
  let bank = new Float32Array(0);
  let cols = 0, bankMax = BANK_MAX, baseY = 0, base = 0, wind = 0, lift = 0, settle = 0, trail = 0;
  let shelfX = 0, shelfY = 0, shelfN = 0, nextPuff = 0, nextSplat = 0;
  let snow = '', snowBank = '';
  let idle = 0, fade = 0, lastPx = -1, lastPy = -1;

  const rnd = (lo: number, hi: number) => lo + Math.random() * (hi - lo);

  function seedFlake(i: number, anywhere: boolean) {
    const k = i % 3;
    fxX[i] = rnd(-40, env.w + 40);
    fxY[i] = anywhere ? rnd(-20, baseY) : rnd(-50, -6);
    fR[i] = k === 0 ? rnd(0.8, 1.2) : k === 1 ? rnd(1.3, 1.8) : rnd(2, 2.7);
    fFall[i] = k === 0 ? rnd(24, 32) : k === 1 ? rnd(36, 48) : rnd(54, 70);
    fPh[i] = rnd(0, 6.28);
    fVx[i] = 0;
    fVy[i] = fFall[i];
  }
  const bankA = rnd(0, 6), bankB = rnd(0, 6);
  /** Sizes everything to the window. The snow that already lies and the flakes in the air stay where they are. */
  function layout() {
    const w = env.w;
    baseY = env.h - (parseFloat(env.color('--bottom-bar')) || 0);
    bankMax = w < 600 ? BANK_MAX_NARROW : BANK_MAX;
    base = Math.max(0.3, Math.min(1.5, (w * env.h) / (1400 * 900))) * 84;
    const n = Math.ceil(w / COL) + 1;
    if (n !== cols) {
      const old = bank, had = cols;
      bank = new Float32Array(n);
      // Snow that fell before the visitor arrived: a low, uneven bank.
      for (let i = 0; i < n; i++) {
        const x = i * COL;
        bank[i] = i < had ? Math.min(old[i], bankMax) : Math.max(1, bankMax * (0.36 + 0.17 * Math.sin(x * 0.009 + bankA) + 0.09 * Math.sin(x * 0.031 + bankB)));
      }
      cols = n;
    }
    shelfN = 0;
  }
  function paint() {
    snow = env.color('--snow') || '#f1e9d9';
    snowBank = env.color('--snow-bank') || '#e9e2d2';
  }

  function puff(x: number, y: number, vx: number, vy: number, r: number, life: number) {
    const i = nextPuff;
    nextPuff = (nextPuff + 1) % PUFFS;
    pX[i] = x; pY[i] = y; pVx[i] = vx; pVy[i] = vy; pR[i] = r; pLife[i] = life;
  }
  /** Adds snow to the bank around column `c`, less the nearer the bank is to its cap. */
  function drop(c: number, amount: number) {
    for (let k = -3; k <= 3; k++) {
      const i = c + k;
      if (i >= 0 && i < cols) bank[i] += amount * (0.24 - 0.06 * Math.abs(k)) * Math.max(0, 1 - bank[i] / bankMax);
    }
    settle = 24;
  }
  /** The most snow column `k` of the miniplayer's top edge holds: the ends are rounded off. */
  const shelfCap = (k: number) => Math.min(SHELF_MAX, 0.6 + Math.min(k, shelfN - 1 - k) * 0.9);
  function dropShelf(k: number, amount: number) {
    for (let j = -3; j <= 3; j++) {
      const i = k + j;
      if (i >= 0 && i < shelfN) shelf[i] = Math.min(shelfCap(i), shelf[i] + amount * (0.24 - 0.06 * Math.abs(j)));
    }
    settle = 24;
  }
  /** Snow slides off any step between two columns that is steeper than `repose`. */
  function slide(field: Float32Array, n: number, repose: number) {
    for (let i = 0; i < n - 1; i++) {
      const d = field[i] - field[i + 1];
      if (d > repose) { const m = (d - repose) * 0.3; field[i] -= m; field[i + 1] += m; }
      else if (d < -repose) { const m = (-d - repose) * 0.3; field[i] += m; field[i + 1] -= m; }
    }
  }
  /** True when (x, y) has just come down onto the miniplayer's top edge; the snow stays there. */
  function onShelf(x: number, y: number, fell: number, amount: number): boolean {
    if (!shelfN || x < shelfX || y > shelfY + 6 || y - fell > shelfY) return false;
    const k = ((x - shelfX) / COL) | 0;
    if (k >= shelfN || y < shelfY - shelf[k]) return false;
    dropShelf(k, amount);
    return true;
  }
  /** The miniplayer went away or moved: what lay on it falls. */
  function spill() {
    for (let k = 0; k < shelfN; k++) {
      if (fade > 0.5 && shelf[k] > 1.2 && k % 3 === 0) puff(shelfX + k * COL, shelfY - shelf[k] / 2, rnd(-25, 25), rnd(-20, 30), 1 + shelf[k] * 0.22, rnd(1.2, 2));
      shelf[k] = 0;
    }
    shelfN = 0;
  }
  function trackShelf() {
    const list = env.rects('.phost.mini');
    if (!list.length) return void (shelfN && spill());
    const b = list[0], n = Math.min(SHELF_COLS, Math.floor(b.width / COL));
    if (shelfN && (Math.abs(b.left - shelfX) > 1 || Math.abs(b.top - shelfY) > 1 || n !== shelfN)) spill();
    shelfX = b.left; shelfY = b.top; shelfN = n;
  }

  /** Pushes settled snow out of the pointer's way and throws it up as powder. */
  function plough(field: Float32Array, n: number, x0: number, floor: number) {
    const p = env.pointer;
    if (!p.inside || p.y < floor - bankMax - PLOUGH || p.y > floor + PLOUGH) return;
    const speed = Math.abs(p.vx) + Math.abs(p.vy);
    const from = Math.max(0, Math.floor((p.x - x0 - PLOUGH) / COL)), to = Math.min(n - 1, Math.ceil((p.x - x0 + PLOUGH) / COL));
    for (let i = from; i <= to; i++) {
      const dx = x0 + i * COL - p.x, under = Math.sqrt(Math.max(0, PLOUGH * PLOUGH - dx * dx));
      const keep = Math.max(0, floor - p.y - under), gone = field[i] - keep;
      if (gone <= 0.2 || under <= 0) continue;
      field[i] = keep;
      settle = 24;
      if (Math.random() < gone * 0.35) {
        const kick = Math.min(260, 60 + speed * 0.25);
        puff(x0 + i * COL, floor - keep - 1, p.vx * 0.25 + rnd(-40, 40), -rnd(0.3, 1) * kick, rnd(1, 1.4) + gone * 0.12, rnd(0.9, 1.6));
      }
    }
  }

  function burst(x: number, y: number) {
    const n = Math.round(22 * Math.max(0.5, env.quality));
    for (let k = 0; k < n; k++) {
      const a = rnd(0, 6.28), v = rnd(60, 280);
      puff(x, y, Math.cos(a) * v, Math.sin(a) * v - 90, rnd(1, 2.6), rnd(0.7, 1.5));
    }
    for (let i = 0; i < FLAKES; i++) {
      const dx = fxX[i] - x, dy = fxY[i] - y, d2 = dx * dx + dy * dy;
      if (d2 > 130 * 130 || d2 < 1) continue;
      const d = Math.sqrt(d2), push = (1 - d / 130) * 320;
      fVx[i] += (dx / d) * push;
      fVy[i] += (dy / d) * push;
    }
    sX[nextSplat] = x; sY[nextSplat] = y; sAge[nextSplat] = 0; sRot[nextSplat] = rnd(0, 6.28);
    nextSplat = (nextSplat + 1) % SPLATS;
  }

  layout();
  paint();
  for (let i = 0; i < FLAKES; i++) seedFlake(i, true);

  return {
    resize: layout,
    restyle: paint,
    tap(_env, x, y) {
      let slot = 0;
      for (let k = 1; k < BALLS; k++) if (bT[k] < bT[slot]) slot = k;
      // Thrown from the bank, from the side nearer the middle of the window.
      const w = env.w, from = Math.max(16, Math.min(w - 16, x + (x < w / 2 ? 1 : -1) * rnd(120, 260)));
      const c = Math.round(from / COL), y0 = baseY - (bank[c] || 0), rise = Math.max(40, y0 - y);
      const T = Math.max(0.42, 1.18 * Math.sqrt((2 * rise) / G_BALL));
      for (let k = -4; k <= 4; k++) if (c + k >= 0 && c + k < cols) bank[c + k] = Math.max(0, bank[c + k] - (5 - Math.abs(k)) * 0.9);
      settle = 24;
      idle = 0;
      bX[slot] = from; bY[slot] = y0; bT[slot] = T;
      bVx[slot] = (x - from) / T;
      bVy[slot] = (y - y0) / T - 0.5 * G_BALL * T;
    },
    frame(_env: FxEnv, dt: number, t: number) {
      const w = env.w, p = env.pointer;
      // The near snow is there while the visitor is: it outlasts the last move by HOLD seconds.
      const moved = p.inside && (p.x !== lastPx || p.y !== lastPy);
      lastPx = p.x;
      lastPy = p.y;
      idle = moved || Math.abs(env.scrollV) > 4 ? 0 : idle + dt;
      fade = idle < HOLD ? Math.min(1, fade + dt / FADE_IN) : Math.max(0, fade - dt / FADE_OUT);
      // Faded out, the flakes wait where they are, so nothing lands and the loop can sleep.
      const n = fade > 0 ? Math.min(FLAKES, Math.round(base * env.quality)) : 0;
      let live = 0;
      trackShelf();

      // Wind: a slow breath, plus a gust that rises fast with the pointer and dies slowly.
      const want = Math.sin(t * 0.13) * 10 + Math.sin(t * 0.31 + 1) * 5 + Math.max(-110, Math.min(110, p.vx * 0.05));
      wind += (want - wind) * Math.min(1, dt * (Math.abs(want) > Math.abs(wind) ? 3 : 0.7));
      lift += (Math.max(-150, Math.min(220, env.scrollV * 0.3)) - lift) * Math.min(1, dt * 4);
      const near = p.inside && (p.vx !== 0 || p.vy !== 0);
      const gx = Math.max(-1500, Math.min(1500, p.vx)) * dt * 7, gy = Math.max(-1500, Math.min(1500, p.vy)) * dt * 7;
      const ease = Math.min(1, dt * 2.6);

      for (let i = 0; i < n; i++) {
        const depth = 0.55 + (i % 3) * 0.225;
        fVx[i] += (wind * depth + Math.sin(t * 0.9 + fPh[i]) * 13 * depth - fVx[i]) * ease;
        fVy[i] += (fFall[i] - lift * depth - fVy[i]) * ease;
        if (near) {
          const dx = fxX[i] - p.x, dy = fxY[i] - p.y, d2 = dx * dx + dy * dy;
          if (d2 < REACH * REACH) {
            const f = 1 - d2 / (REACH * REACH);
            fVx[i] += gx * f;
            fVy[i] += gy * f;
          }
        }
        const fell = fVy[i] * dt;
        let x = fxX[i] + fVx[i] * dt, y = fxY[i] + fell;
        if (x < -40) x += w + 80;
        else if (x > w + 40) x -= w + 80;
        if (y < -60) y = -60;
        fxX[i] = x;
        fxY[i] = y;
        const c = (x / COL) | 0;
        if (fell > 0 && onShelf(x, y, fell, fR[i] * fR[i] * 3)) seedFlake(i, false);
        else if (y >= baseY - (c >= 0 && c < cols ? bank[c] : 0)) {
          if (c >= 0 && c < cols) drop(c, fR[i] * fR[i] * 2);
          seedFlake(i, false);
        }
      }

      // Settled snow: the pointer ploughs it, steep slopes slide, and it packs down.
      plough(bank, cols, 0, baseY);
      if (shelfN) plough(shelf, shelfN, shelfX, shelfY);
      const pack = 1 - PACK * dt;
      for (let i = 0; i < cols; i++) bank[i] *= pack;
      if (settle > 0) {
        settle--;
        slide(bank, cols, REPOSE);
        slide(shelf, shelfN, REPOSE * 0.5);
      }

      // Powder.
      const drag = Math.max(0, 1 - 1.9 * dt);
      for (let i = 0; i < PUFFS; i++) {
        if (pLife[i] <= 0) continue;
        live++;
        pLife[i] -= dt;
        pVx[i] = pVx[i] * drag + wind * 0.4 * dt;
        pVy[i] = pVy[i] * drag + G_PUFF * dt;
        const fell = pVy[i] * dt;
        pX[i] += pVx[i] * dt;
        pY[i] += fell;
        const c = (pX[i] / COL) | 0;
        if (fell > 0 && onShelf(pX[i], pY[i], fell, pR[i] * pR[i] * 1.5)) pLife[i] = 0;
        else if (pY[i] >= baseY - (c >= 0 && c < cols ? bank[c] : 0)) {
          if (c >= 0 && c < cols) drop(c, pR[i] * pR[i] * 1.2);
          pLife[i] = 0;
        }
      }

      // Snowballs.
      trail -= dt;
      const shed = trail <= 0;
      if (shed) trail = 0.035;
      for (let k = 0; k < BALLS; k++) {
        if (bT[k] <= 0) continue;
        live++;
        bT[k] -= dt;
        bVy[k] += G_BALL * dt;
        bX[k] += bVx[k] * dt;
        bY[k] += bVy[k] * dt;
        if (bT[k] <= 0) burst(bX[k], bY[k]);
        else if (shed) puff(bX[k] + rnd(-2, 2), bY[k] + rnd(-2, 2), bVx[k] * 0.1, bVy[k] * 0.1, rnd(0.8, 1.3), 0.3);
      }

      // Draw. Nothing goes over a docked player; the miniplayer is above the canvas anyway.
      const dock = env.rects('.phost.docked');
      const clipped = dock.length > 0;
      if (clipped) {
        ctx.save();
        ctx.beginPath();
        ctx.rect(0, 0, w, env.h);
        for (let k = 0; k < dock.length; k++) ctx.rect(dock[k].left, dock[k].top, dock[k].width, dock[k].height);
        ctx.clip('evenodd');
      }
      ctx.fillStyle = snow;
      for (let g = 0; g < 3; g++) {
        ctx.globalAlpha = (env.dark ? 0.3 + g * 0.14 : 0.36 + g * 0.15) * fade;
        ctx.beginPath();
        for (let i = g; i < n; i += 3) {
          const r = fR[i];
          if (g === 0) ctx.rect(fxX[i] - r, fxY[i] - r, r * 2, r * 2);
          else { ctx.moveTo(fxX[i] + r, fxY[i]); ctx.arc(fxX[i], fxY[i], r, 0, 6.2832); }
        }
        ctx.fill();
      }

      // Marks left by snowballs: they slide a little and melt.
      ctx.fillStyle = env.dark ? snowBank : snow;
      for (let k = 0; k < SPLATS; k++) {
        if (sAge[k] >= 2.4) continue;
        live++;
        sAge[k] += dt;
        const q = sAge[k] / 2.4, x = sX[k], y = sY[k] + 10 * q * q;
        ctx.globalAlpha = (env.dark ? 0.5 : 0.3) * (1 - q) * (1 - q);
        ctx.beginPath();
        ctx.arc(x, y, 7.5, 0, 6.2832);
        for (let j = 0; j < 6; j++) {
          const a = sRot[k] + j * 1.047 + (j % 2) * 0.3, d = 9 + (j % 3) * 2.5, bx = x + Math.cos(a) * d, by = y + Math.sin(a) * d;
          ctx.moveTo(bx + 3, by);
          ctx.arc(bx, by, 3.2 - (j % 3) * 0.7, 0, 6.2832);
        }
        ctx.fill();
      }

      // Powder, snowballs and the settled snow share the bank's colour.
      ctx.fillStyle = snowBank;
      ctx.strokeStyle = snow;
      ctx.lineWidth = 1;
      ctx.globalAlpha = env.dark ? 0.8 : 0.95;
      ctx.beginPath();
      for (let i = 0; i < PUFFS; i++) {
        if (pLife[i] <= 0) continue;
        const r = pR[i] * Math.min(1, pLife[i] * 3);
        ctx.moveTo(pX[i] + r, pY[i]);
        ctx.arc(pX[i], pY[i], r, 0, 6.2832);
      }
      for (let k = 0; k < BALLS; k++) {
        if (bT[k] <= 0) continue;
        ctx.moveTo(bX[k] + 5.5, bY[k]);
        ctx.arc(bX[k], bY[k], 5.5, 0, 6.2832);
      }
      ctx.fill();
      if (!env.dark) { ctx.globalAlpha = 0.5; ctx.stroke(); }

      ctx.globalAlpha = env.dark ? 0.86 : 0.96;
      ctx.beginPath();
      ctx.moveTo(0, baseY + 1);
      for (let i = 0; i < cols; i++) ctx.lineTo(i * COL, baseY - bank[i]);
      ctx.lineTo(w, baseY + 1);
      ctx.fill();
      if (!env.dark) { ctx.globalAlpha = 0.45; ctx.stroke(); }
      // The snow on the miniplayer goes with the near snow: the miniplayer can close or
      // move while the loop sleeps, and a drift left hanging in the air would be wrong.
      if (shelfN && fade > 0) {
        ctx.globalAlpha = (env.dark ? 0.86 : 0.96) * fade;
        ctx.beginPath();
        ctx.moveTo(shelfX, shelfY);
        for (let k = 0; k < shelfN; k++) ctx.lineTo(shelfX + k * COL + COL / 2, shelfY - shelf[k]);
        ctx.lineTo(shelfX + shelfN * COL, shelfY);
        ctx.fill();
        if (!env.dark) { ctx.globalAlpha = 0.45 * fade; ctx.stroke(); }
      }
      ctx.globalAlpha = 1;
      if (clipped) ctx.restore();
      return fade > 0 || live > 0 || settle > 0;
    }
  };
};
export default fx;
