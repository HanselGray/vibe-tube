import type { Fx, FxEnv, FxFactory } from './engine';

// Antique map: the chart's instruments.
//   The compass is a dial laid on the chart in the lower right corner, over the page. Its
//   needle is a magnet on a pivot and the pointer is the iron: the needle shows where
//   the pointer lies from the middle of the window, swinging round on a spring with a
//   little overshoot, so moving round the page turns it through the full circle. With no
//   pointer on the page it swings back to north. Scrolling turns the sheet under it, so
//   it lags. The dial never takes a click and fades while the pointer is over it. It
//   moves up when the miniplayer takes the corner.
//   A press on empty paper takes a sounding: the lead makes one ring, and the depth is
//   written in italics, dark while the ink is wet, then pale, then gone. The depth is
//   the distance to the nearest card, so the water is shallow near land. Soundings are
//   drawn on the canvas, in ink lines only.

const PULL = 80; // spring towards the pointer's bearing, 1/s²
const DRAG = 9; // damping, 1/s: one clear overshoot, then rest
const TURN = 0.011; // torque per px/s of scrolling
const LIFE = 7; // seconds a sounding stays on the paper
const DRY = 1.3; // seconds until its ink is dry
const MARKS = 8;
const FRACTION = ['', '¼', '½', '¾'];
const FONT = `italic 15px 'EB Garamond', Georgia, serif`;

interface Mark { x: number; y: number; age: number; text: string }

const COMPASS =
  '<div class="mapcompass" aria-hidden="true"><i></i>' +
  '<svg class="mapneedle" viewBox="-60 -60 120 120" focusable="false">' +
  '<path class="mn-s" d="M-4.2 0L0 41L4.2 0Z"/><path class="mn-n" d="M-4.2 0L0-41L4.2 0Z"/><circle class="mn-s" r="3.4"/></svg></div>';
const wrap = (a: number) => (a > Math.PI ? a - Math.PI * 2 : a < -Math.PI ? a + Math.PI * 2 : a);

const fx: FxFactory = (env: FxEnv): Fx => {
  const { ctx } = env;
  const root = document.documentElement;
  const marks: Mark[] = Array.from({ length: MARKS }, () => ({ x: 0, y: 0, age: LIFE, text: '' }));
  let next = 0;
  let angle = 0.5, spin = 0, aim = 0; // the needle starts a little off north; `aim` is where it is pulled
  let shown = NaN; // the angle the element was last given, in tenths of a degree
  let page = location.href;
  // The canvas is as wide as the page without its scrollbar, but its bitmap is as wide
  // as the window: `sx` maps real CSS pixels onto it.
  let cw = 0, sx = 1, R = 0, cx = 0, cy = 0, near = false, lift = -1;
  let ink = '';

  // map.css places and sizes the dial, and hides it on a narrow window.
  document.body.insertAdjacentHTML('beforeend', COMPASS);
  const dial = document.body.lastElementChild as HTMLElement;
  const needleEl = dial.lastElementChild as SVGSVGElement;

  function measure() {
    cw = root.clientWidth || env.w;
    sx = env.w / cw;
    // The miniplayer takes the same corner: the dial moves up to sit over it.
    const mini = env.rects('.phost.mini')[0];
    const up = mini ? Math.round(env.h - mini.top) : 0;
    if (up !== lift) dial.style.setProperty('--mc-lift', `${(lift = up)}px`);
    const b = dial.getBoundingClientRect();
    R = dial.clientWidth / 2;
    cx = b.left + b.width / 2;
    cy = b.top + b.height / 2;
    ink = env.color('--ink');
  }
  measure();

  function needle(dt: number): boolean {
    const p = env.pointer;
    let over = false;
    if (p.inside) {
      // The bearing is taken from the middle of the window, not from the dial in its corner,
      // so a pointer circling the page turns the needle through the full circle. Clockwise
      // from north. Right over the middle there is no bearing: keep the last.
      const mx = p.x - cw / 2, my = p.y - env.h / 2;
      if (Math.hypot(mx, my) > 12) aim = Math.atan2(mx, -my);
      over = Math.hypot(p.x - cx, p.y - cy) < R * 1.3;
    } else aim = 0;
    if (over !== near) dial.classList.toggle('near', (near = over));
    const off = wrap(aim - angle);
    const pull = PULL * off - DRAG * spin + Math.max(-3000, Math.min(3000, env.scrollV)) * TURN;
    spin += pull * dt;
    angle = wrap(angle + spin * dt);
    // Written only when it shows: a tenth of a degree is under a tenth of a pixel at the tip.
    const deg = Math.round(angle * 572.958);
    if (deg !== shown) needleEl.style.transform = `rotate(${(shown = deg) / 10}deg)`;
    return Math.abs(spin) > 0.02 || Math.abs(off) > 0.003; // under a fifth of a degree from rest: nothing left to see
  }

  function soundings(dt: number): boolean {
    let live = false;
    const top = scrollY;
    ctx.font = FONT;
    ctx.textBaseline = 'middle';
    ctx.fillStyle = ink;
    ctx.strokeStyle = ink;
    ctx.lineWidth = 1;
    for (const m of marks) {
      if (m.age >= LIFE) continue;
      m.age += dt;
      live = true;
      const y = m.y - top;
      if (y < -40 || y > env.h + 40) continue;
      const wet = Math.max(0, 1 - m.age / DRY), out = Math.min(1, (LIFE - m.age) / 1.6);
      const a = (0.46 + 0.42 * wet) * Math.max(0, out);
      if (wet > 0) {
        // The ring the lead makes: it spreads fast, slows and is gone as the ink dries.
        ctx.globalAlpha = 0.34 * wet * wet;
        ctx.beginPath();
        ctx.arc(m.x, y, 4 + 26 * (1 - wet * wet), 0, Math.PI * 2);
        ctx.stroke();
      }
      ctx.globalAlpha = a;
      ctx.beginPath();
      ctx.arc(m.x, y, 1.5, 0, Math.PI * 2);
      ctx.fill();
      // The depth is written to the right of the mark, or to the left at the page's right edge.
      const left = m.x > cw - 44;
      ctx.textAlign = left ? 'right' : 'left';
      ctx.fillText(m.text, m.x + (left ? -6 : 6), y - 1);
    }
    ctx.globalAlpha = 1;
    return live;
  }

  return {
    frame(_env, dt) {
      if (location.href !== page) {
        // Another page: the old soundings belong to the old one.
        page = location.href;
        for (const m of marks) m.age = LIFE;
      }
      const w = root.clientWidth;
      if ((w && w !== cw) || (env.rects('.phost.mini').length > 0) !== lift > 0) measure(); // a scrollbar or the miniplayer came or went
      const swinging = R > 0 && needle(dt);
      ctx.save();
      ctx.scale(sx, 1);
      const drying = soundings(dt);
      ctx.restore();
      return swinging || drying;
    },
    resize: measure,
    restyle: measure,
    dispose() {
      dial.remove();
    },
    tap(_env, x, y) {
      // Fathoms: one for every few pixels of open paper around the lead.
      let open = 240;
      for (const b of env.rects('.card, .phost')) {
        const dx = Math.max(b.left - x, 0, x - b.right), dy = Math.max(b.top - y, 0, y - b.bottom);
        open = Math.min(open, Math.hypot(dx, dy));
      }
      const depth = 1 + open / 5;
      const m = marks[next];
      next = (next + 1) % MARKS;
      m.x = x;
      m.y = y + scrollY;
      m.age = 0;
      m.text = depth < 10 ? `${Math.floor(depth)}${FRACTION[Math.floor((depth % 1) * 4)]}` : `${Math.round(depth)}`;
      // The lead going over the side knocks the needle, harder when it is close.
      if (R > 0) spin += (x < cx ? -1 : 1) * 5 / (1 + Math.hypot(x - cx, y - cy) / 220);
    }
  };
};
export default fx;
