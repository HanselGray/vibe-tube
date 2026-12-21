import type { Fx, FxFactory } from './engine';

// Office worker mode: the workbook is shared. While the visitor is working, two or three
// colleagues have a cell selected (a coloured outline with a name flag that shows for a
// moment after each move), wander from one empty cell to another on the sheet's own grid
// and step aside when the visitor's pointer comes close. A press on an empty cell selects
// it, with a fill handle. Every box rides a damped spring, so a move overshoots a little
// and settles.
//
// A few seconds after the visitor's last movement the colleagues fade out and the loop
// sleeps on an empty canvas. They may not stay: the engine keeps the last picture while it
// sleeps and nothing wakes it when the page changes (a card opened from the keyboard, or by
// a click without a pointer move), so a box left behind ended up over the video. On the
// next movement each colleague comes back to the cell it left, if that cell is still free.

const COLW = 88, ROWH = 22; // --colw and --rowh in office.css
const STIFF = 170, DAMP = 22; // spring: a little under critical damping
const ACTIVE_FOR = 4; // seconds the colleagues stay after the visitor's last movement
const FREE = 0.12; // a colleague takes a cell only when less than this share of it has something under it
const FLAG_FOR = 2; // seconds a name flag stays up after a move
const NAMES = ['Priya', 'Tomas', 'Mei'];
const LIGHT = ['#8764b8', '#c2500c', '#0e7c8c'], DARK = ['#b9a0ee', '#f0a060', '#5cc8d8'];
// Things with text or controls. A colleague takes only cells that are clear of them and leaves one that something loads into.
const BUSY = '.card, main :is(a, button, h1, h2, h3, p, span, b, strong, small, li, label, figure, input, select, textarea, .desc, .comments, .lpanel, .filters, .settings, .msg, .chipwrap, .chan, .tabs, .plhead)';
// Things a press belongs to. The visitor's own selection keeps off them.
const CONTROLS = 'main :is(a, button, input, select, textarea, .chipwrap)';
const PLAYER = '.phost';
const FONT = "600 10px Calibri, Carlito, 'Segoe UI', Arial, sans-serif";

/** A selection box. Positions are in sheet pixels, measured from the grid's origin, so a box scrolls with its cell. */
interface Box {
  c: number; r: number; cs: number; rs: number; // target cell and its extent in cells
  x: number; y: number; w: number; h: number; // where the box is now
  vx: number; vy: number; vw: number; vh: number;
  alpha: number; show: boolean;
  /** Dimmed while the cell has text or a control under it. */
  dim: number; over: boolean;
  next: number; again: number; flagUntil: number; flagW: number; flagDown: boolean;
  /** Has a cell to come back to after a rest. */
  parked: boolean;
}
const box = (): Box => ({ c: 0, r: 0, cs: 1, rs: 1, x: 0, y: 0, w: COLW, h: ROWH, vx: 0, vy: 0, vw: 0, vh: 0, alpha: 0, show: false, dim: 1, over: false, next: 0, again: 0, flagUntil: 0, flagW: 0, flagDown: false, parked: false });

/** Moves one value along its spring. Returns the new velocity. */
const pull = (pos: number, vel: number, to: number, dt: number) => vel + (-STIFF * (pos - to) - DAMP * vel) * dt;

function settle(b: Box, dt: number): boolean {
  const tx = b.c * COLW, ty = b.r * ROWH, tw = b.cs * COLW, th = b.rs * ROWH;
  b.vx = pull(b.x, b.vx, tx, dt); b.x += b.vx * dt;
  b.vy = pull(b.y, b.vy, ty, dt); b.y += b.vy * dt;
  b.vw = pull(b.w, b.vw, tw, dt); b.w += b.vw * dt;
  b.vh = pull(b.h, b.vh, th, dt); b.h += b.vh * dt;
  const da = (b.show ? 1 : 0) - b.alpha;
  b.alpha += Math.sign(da) * Math.min(Math.abs(da), dt * 4);
  const dd = (b.over ? 0.45 : 1) - b.dim;
  b.dim += Math.sign(dd) * Math.min(Math.abs(dd), dt * 3);
  const still = Math.abs(b.x - tx) + Math.abs(b.y - ty) + Math.abs(b.w - tw) + Math.abs(b.h - th) < 0.3 && Math.abs(b.vx) + Math.abs(b.vy) + Math.abs(b.vw) + Math.abs(b.vh) < 2;
  if (still) { b.x = tx; b.y = ty; b.w = tw; b.h = th; b.vx = b.vy = b.vw = b.vh = 0; }
  return !still || da !== 0 || dd !== 0;
}

const fx: FxFactory = (env) => {
  const peers = NAMES.map(box);
  const sel = box();
  let measured = false, wasActive = false, tapped = false, lastActive = -1e9, lastCheck = 0, page = location.href;
  let px = env.pointer.x, py = env.pointer.y;
  // The sheet as the page draws it: the grid's origin and the part of the window that shows cells.
  let gx = 0, gy = 0, left = 0, top = 0, right = 0, bottom = 0, kx = 1;
  // The cells that are in view whole.
  let c0 = 0, c1 = 0, r0 = 0, r1 = 0;

  function measure(): boolean {
    const main = env.rects('main')[0], rows = env.rects('.xl-rows')[0], cols = env.rects('.xl-cols')[0], tabs = env.rects('.xl-sheets')[0];
    if (!main || !rows || !cols || !tabs) return false;
    gx = Math.round(rows.right) - 1; // the first grid line, which the page draws one pixel wide
    gy = Math.round(main.top) - 1;
    left = rows.right; top = cols.bottom; right = tabs.right; bottom = tabs.top;
    // The canvas is as wide as the page without its scrollbar, and its bitmap as wide as the window with it.
    kx = tabs.width > 0 ? env.w / tabs.width : 1;
    // The first grid line sits under the edge of the headers, hence the two pixels.
    c0 = Math.ceil((left - gx - 2) / COLW); c1 = Math.floor((right - gx) / COLW) - 1;
    r0 = Math.ceil((top - gy - 2) / ROWH); r1 = Math.floor((bottom - gy) / ROWH) - 1;
    return right - left > COLW && bottom - top > ROWH * 3;
  }
  const count = () => Math.min(NAMES.length, env.w < 700 ? 1 : env.w < 1100 ? 2 : 3, env.quality < 0.5 ? 1 : 3);

  /** How much of a box lies under the listed boxes, as a share of its area. */
  function covered(list: DOMRect[], x: number, y: number, w: number, h: number, pad: number): number {
    let sum = 0;
    for (let i = 0; i < list.length; i++) {
      const o = list[i];
      const ix = Math.min(x + w, o.right + pad) - Math.max(x, o.left - pad), iy = Math.min(y + h, o.bottom + pad) - Math.max(y, o.top - pad);
      if (ix > 0 && iy > 0) sum += ix * iy;
    }
    return sum / (w * h);
  }
  const taken = (b: Box, c: number, r: number, cs: number, rs: number) => b.show && c < b.c + b.cs && c + cs > b.c && r < b.r + b.rs && r + rs > b.r;

  /**
   * Whether colleague `b` may take a cell range: in view whole, clear of the player, the
   * pointer, the visitor's selection and the others, and with next to nothing under it.
   * Returns the share that is covered, or -1 when the range is refused.
   */
  function fits(b: Box, c: number, r: number, cs: number, rs: number): number {
    if (c < c0 || c + cs - 1 > c1 || r < r0 || r + rs - 1 > r1) return -1;
    const x = gx + c * COLW, y = gy + r * ROWH, w = cs * COLW, h = rs * ROWH, p = env.pointer;
    if (covered(env.rects(PLAYER), x, y, w, h, 10) > 0) return -1;
    if (p.inside && p.x > x - 70 && p.x < x + w + 70 && p.y > y - 50 && p.y < y + h + 50) return -1;
    if (taken(sel, c, r, cs, rs)) return -1;
    for (let i = 0; i < peers.length; i++) if (peers[i] !== b && taken(peers[i], c - 1, r - 1, cs + 2, rs + 2)) return -1;
    const under = covered(env.rects(BUSY), x, y, w, h, 1);
    return under > FREE ? -1 : under;
  }

  /** Puts the name flag where it covers nothing: above the box, else below it, else nowhere. */
  function flag(b: Box, t: number) {
    const fw = b.flagW + 10, x = gx + (b.c + b.cs) * COLW + 1 - fw, y = gy + b.r * ROWH, h = b.rs * ROWH;
    const clear = (fy: number) => fy >= top && fy + 14 <= bottom && x >= left && covered(env.rects(BUSY), x, fy, fw, 14, 1) + covered(env.rects(PLAYER), x, fy, fw, 14, 6) === 0;
    const up = clear(y - 15), down = !up && clear(y + h + 1);
    b.flagDown = down;
    b.flagUntil = up || down ? t + FLAG_FOR : 0;
  }

  /**
   * Sends a colleague to a new cell. `near` keeps it close by (stepping aside from the
   * pointer). With `must` it may not stay where it is: it leaves the sheet when nothing is free.
   */
  function move(b: Box, t: number, near: boolean, must: boolean) {
    const here = b.show && b.c >= c0 && b.c <= c1 && b.r >= r0 && b.r <= r1;
    let best = Infinity, bc = b.c, br = b.r, bcs = 1, brs = 1;
    b.again = t + 0.35;
    for (let i = 0; i < 24; i++) {
      // Close by first, then anywhere on the sheet.
      const local = here && i < (near ? 16 : 10);
      const range = Math.random(), cs = range < 0.12 ? 2 : 1, rs = range > 0.86 ? 2 + Math.floor(Math.random() * 2) : 1;
      const c = local ? b.c + Math.round((Math.random() - 0.5) * 4) : c0 + Math.floor(Math.random() * (c1 - c0 + 1));
      const r = local ? b.r + Math.round((Math.random() - 0.5) * 8) : r0 + Math.floor(Math.random() * (r1 - r0 + 1));
      if (c === b.c && r === b.r) continue;
      const under = fits(b, c, r, cs, rs);
      if (under < 0) continue;
      const cost = under * 4 + Math.random() * 0.6 + (local ? 0 : 0.3);
      if (cost < best) { best = cost; bc = c; br = r; bcs = cs; brs = rs; }
    }
    if (best === Infinity) {
      // A full page: wait off the sheet and look again shortly.
      if (must) { b.show = false; b.parked = false; }
      b.next = t + 1.5;
      return;
    }
    if (!here) {
      // Out of sight: come in from the nearest edge of the sheet, not from across the page.
      b.x = bc * COLW; b.w = bcs * COLW; b.h = brs * ROWH; b.vx = b.vw = b.vh = 0;
      b.y = (b.show && b.r > r1 ? r1 + 2 : b.show && b.r < r0 ? r0 - 2 : br) * ROWH; b.vy = 0;
    }
    b.c = bc; b.r = br; b.cs = bcs; b.rs = brs; b.show = b.parked = true; b.over = false;
    flag(b, t);
    b.next = t + 2.5 + Math.random() * 4;
  }

  function draw(b: Box, color: string, t: number, name: string) {
    const { ctx } = env;
    let x = Math.round(gx + b.x), y = Math.round(gy + b.y), w = Math.round(b.w), h = Math.round(b.h);
    // In the first row and the first column the outline would lie half under the headers: keep it whole.
    const dx = Math.ceil(left) + 1 - x, dy = Math.ceil(top) + 1 - y;
    if (dx > 0 && dx < 4) { x += dx; w -= dx; }
    if (dy > 0 && dy < 4) { y += dy; h -= dy; }
    ctx.globalAlpha = b.alpha * b.dim * 0.07;
    ctx.fillStyle = color;
    ctx.fillRect(x, y, w, h);
    ctx.globalAlpha = b.alpha * b.dim * 0.9;
    ctx.strokeStyle = color;
    ctx.lineWidth = 2;
    ctx.strokeRect(x, y, w, h);
    if (!name) return;
    const up = Math.min(1, Math.max(0, (b.flagUntil - t) * 3));
    if (up <= 0) return;
    const fw = b.flagW + 10, fy = b.flagDown ? y + h + 1 : y - 15;
    ctx.globalAlpha = b.alpha * up;
    ctx.fillRect(x + w + 1 - fw, fy, fw, 14);
    ctx.fillStyle = env.dark ? '#1c1c1c' : '#ffffff';
    ctx.fillText(name, x + w + 1 - fw + 5, fy + 10.5);
  }

  const self: Fx = {
    frame(env, dt, t) {
      if (!measure()) return false;
      const { ctx, pointer: p } = env;
      const n = count();
      if (!measured) {
        measured = true;
        ctx.font = FONT;
        for (let i = 0; i < peers.length; i++) peers[i].flagW = ctx.measureText(NAMES[i]).width;
      }
      if (tapped || p.x !== px || p.y !== py || Math.abs(env.scrollV) > 2) lastActive = t;
      tapped = false; px = p.x; py = p.y;
      const active = t - lastActive < ACTIVE_FOR;

      if (location.href !== page) {
        // Another page: nothing of the old one stays, and the colleagues find new cells once it has loaded.
        page = location.href;
        sel.show = false; sel.alpha = 0;
        for (let i = 0; i < peers.length; i++) {
          const b = peers[i];
          b.show = b.parked = false; b.alpha = 0; b.flagUntil = 0;
          b.next = t + 0.8 + i * 0.7 + Math.random() * 0.4;
        }
      } else if (active && !wasActive) {
        // The visitor is back: each colleague returns to its cell if that is still free, or looks for another.
        for (let i = 0; i < n; i++) {
          const b = peers[i];
          if (b.parked && fits(b, b.c, b.r, b.cs, b.rs) >= 0) {
            b.x = b.c * COLW; b.y = b.r * ROWH; b.w = b.cs * COLW; b.h = b.rs * ROWH; b.vx = b.vy = b.vw = b.vh = 0;
            b.show = true; b.over = false; b.dim = 1; b.flagUntil = 0;
            b.next = t + 1.5 + i + Math.random() * 3;
          } else {
            b.parked = false;
            b.next = t + 0.3 + i * 0.6 + Math.random() * 0.4;
          }
        }
      } else if (!active && wasActive) {
        // The visitor rests: everyone leaves, so the loop sleeps on an empty canvas.
        for (let i = 0; i < peers.length; i++) peers[i].show = false;
        sel.show = false;
      }
      wasActive = active;

      const check = t - lastCheck > 0.8;
      if (check) lastCheck = t;
      let moving = false;
      for (let i = 0; i < peers.length; i++) {
        const b = peers[i];
        if (i >= n) b.show = b.parked = false;
        else if (active) {
          const x = gx + b.x, y = gy + b.y;
          // The visitor's pointer is on this cell: step aside, with a push in the pointer's direction.
          const crowded = b.show && p.inside && t > b.again && p.x > x - 14 && p.x < x + b.w + 14 && p.y > y - 12 && p.y < y + b.h + 12;
          if (crowded) {
            b.vx += Math.max(-400, Math.min(400, p.vx * 0.25)); b.vy += Math.max(-400, Math.min(400, p.vy * 0.25));
            move(b, t, true, false);
          } else if (t >= b.next) move(b, t, false, b.over);
          else if (check && b.show) {
            // The page moved under it: off the player at once, and soon off anything with text.
            const tx = gx + b.c * COLW, ty = gy + b.r * ROWH, tw = b.cs * COLW, th = b.rs * ROWH;
            if (covered(env.rects(PLAYER), tx, ty, tw, th, 10) > 0) move(b, t, false, true);
            else if (b.c > c1 || b.r > r1 || b.c + b.cs <= c0 || b.r + b.rs <= r0) b.next = Math.min(b.next, t + 0.5); // scrolled out of sight
            else if (!b.over && covered(env.rects(BUSY), tx, ty, tw, th, 1) > FREE) { b.over = true; b.flagUntil = 0; b.next = Math.min(b.next, t + 0.4); }
          }
        }
        if (b.show || b.alpha > 0) moving = settle(b, dt) || moving;
      }
      // The visitor's own selection goes when something loads under it.
      if (check && sel.show && covered(env.rects(CONTROLS), gx + sel.c * COLW, gy + sel.r * ROWH, COLW, ROWH, 0) + covered(env.rects(PLAYER), gx + sel.c * COLW, gy + sel.r * ROWH, COLW, ROWH, 10) > 0.2) sel.show = false;
      if (sel.show || sel.alpha > 0) moving = settle(sel, dt) || moving;

      // Only the cell area takes paint, and never the player: a box on its way past is cut off at the player's frame.
      ctx.save();
      ctx.scale(kx, 1);
      ctx.beginPath();
      ctx.rect(left, top, right - left, bottom - top);
      const players = env.rects(PLAYER);
      for (let i = 0; i < players.length; i++) {
        const o = players[i];
        const ax = Math.max(left, o.left - 6), ay = Math.max(top, o.top - 6), bx = Math.min(right, o.right + 6), by = Math.min(bottom, o.bottom + 6);
        if (bx > ax && by > ay) ctx.rect(ax, ay, bx - ax, by - ay);
      }
      ctx.clip('evenodd');
      ctx.font = FONT;
      const palette = env.dark ? DARK : LIGHT;
      for (let i = 0; i < peers.length; i++) if (peers[i].alpha > 0) draw(peers[i], palette[i], t, NAMES[i]);
      if (sel.alpha > 0) {
        const accent = env.color('--accent') || '#107c41';
        draw(sel, accent, t, '');
        // The fill handle on the bottom right corner.
        const hx = Math.round(gx + sel.x) + Math.round(sel.w), hy = Math.round(gy + sel.y) + Math.round(sel.h);
        ctx.globalAlpha = sel.alpha;
        ctx.fillStyle = env.color('--bg') || '#ffffff';
        ctx.fillRect(hx - 4, hy - 4, 8, 8);
        ctx.fillStyle = accent;
        ctx.fillRect(hx - 3, hy - 3, 6, 6);
      }
      ctx.restore();
      ctx.globalAlpha = 1;
      return moving || active;
    },
    tap(env, x, y) {
      if (!measure() || x < left || x > right || y < top || y > bottom) return;
      const c = Math.floor((x - gx) / COLW), r = Math.floor((y - gy) / ROWH);
      if (covered(env.rects(CONTROLS), gx + c * COLW, gy + r * ROWH, COLW, ROWH, 0) + covered(env.rects(PLAYER), gx + c * COLW, gy + r * ROWH, COLW, ROWH, 10) > 0.2) return;
      if (!sel.show && sel.alpha === 0) {
        // A first selection grows out of the pressed point.
        sel.x = x - gx; sel.y = y - gy; sel.w = sel.h = 0; sel.vx = sel.vy = sel.vw = sel.vh = 0;
      }
      sel.c = c; sel.r = r; sel.show = true;
      // A colleague in that cell gives it up.
      for (let i = 0; i < peers.length; i++) if (taken(peers[i], c, r, 1, 1)) peers[i].next = 0;
      tapped = true;
    }
  };
  return self;
};
export default fx;
