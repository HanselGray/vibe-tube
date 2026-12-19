// Filler thumbnails generated from the video id: no image requests at all.
// The same id always gets the same hue, pattern and monogram. The markup only carries
// a hue (--h) and tone classes (t0 background, t1 shape, t2 line); styles/base.css turns those
// into quiet colours for each theme.

function hash(s: string): number {
  let x = 2166136261;
  for (let i = 0; i < s.length; i++) {
    x ^= s.charCodeAt(i);
    x = Math.imul(x, 16777619);
  }
  return x >>> 0;
}

function seeded(seed: number) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const esc = (s: string) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const f1 = (n: number) => n.toFixed(1);
const W = 160, H = 90;
const FONT = `font-family="system-ui,-apple-system,'Segoe UI',Roboto,sans-serif"`;
const cache = new Map<string, string>();

export type ArtStyle = 'art' | 'chart' | 'map' | 'xmas' | 'term';

/** Returns trusted SVG markup (the only external text, the title, is escaped). */
export function thumbArt(id: string, title = '', style: ArtStyle = 'art'): string {
  const key = style + id + '\u0000' + title;
  const hit = cache.get(key);
  if (hit) return hit;
  const svg = (GENERATORS[style] ?? pattern)(id, title);
  if (cache.size > 600) cache.clear();
  cache.set(key, svg);
  return svg;
}

const GENERATORS: Record<ArtStyle, (id: string, title: string) => string> = { art: pattern, chart, map, xmas, term };

const open = (cls: string, hue: number) =>
  `<svg class="${cls}" style="--h:${hue}" viewBox="0 0 ${W} ${H}" preserveAspectRatio="xMidYMid slice" aria-hidden="true" focusable="false">`;

function pattern(id: string, title: string): string {
  const r = seeded(hash(id));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const hue = Math.floor(r() * 360);
  const parts: string[] = [`<rect class="t0" width="${W}" height="${H}"/>`];

  const wave = (base: number, amp: number, freq: number, phase: number) => {
    let d = `M0 ${H}`;
    for (let x = 0; x <= W; x += 8) d += ` L${x} ${f1(base + amp * Math.sin(x * freq + phase))}`;
    return d + ` L${W} ${H}Z`;
  };
  const blob = (cx: number, cy: number, R: number, n = 7) => {
    const pts = Array.from({ length: n }, (_, i) => {
      const t = (i / n) * Math.PI * 2, rad = R * rr(0.78, 1.12);
      return [cx + Math.cos(t) * rad, cy + Math.sin(t) * rad];
    });
    const mid = (p: number[], q: number[]) => `${f1((p[0] + q[0]) / 2)} ${f1((p[1] + q[1]) / 2)}`;
    let d = 'M' + mid(pts[n - 1], pts[0]);
    for (let i = 0; i < n; i++) d += ` Q${f1(pts[i][0])} ${f1(pts[i][1])} ${mid(pts[i], pts[(i + 1) % n])}`;
    return d + 'Z';
  };

  switch (hash(id + '#kind') % 7) {
    case 0: { // a sun over two hills
      parts.push(`<circle class="t2" cx="${f1(rr(45, 115))}" cy="${f1(rr(34, 48))}" r="${f1(rr(13, 19))}" fill-opacity=".55"/>`);
      parts.push(`<path class="t1" d="${wave(62, 6, rr(0.03, 0.05), rr(0, 6))}" fill-opacity=".6"/>`);
      parts.push(`<path class="t1" d="${wave(74, 5, rr(0.04, 0.07), rr(0, 6))}"/>`);
      break;
    }
    case 1: // three discs
      for (let i = 0; i < 3; i++)
        parts.push(`<circle class="t1" cx="${f1(rr(10, W - 10))}" cy="${f1(rr(5, H - 5))}" r="${f1(rr(16, 36))}" fill-opacity="${(0.4 + i * 0.25).toFixed(2)}"/>`);
      break;
    case 2: // layered waves
      for (let i = 0; i < 3; i++)
        parts.push(`<path class="t1" d="${wave(40 + i * 15, rr(4, 8), rr(0.025, 0.055), rr(0, 6))}" fill-opacity="${(0.35 + i * 0.3).toFixed(2)}"/>`);
      break;
    case 3: { // thin rings
      const cx = f1(rr(30, 130)), cy = f1(rr(20, 70));
      parts.push(`<circle class="t2" cx="${cx}" cy="${cy}" r="${f1(rr(5, 9))}" fill-opacity=".7"/>`);
      for (let R = 20; R < 150; R += 16) parts.push(`<circle class="s1" cx="${cx}" cy="${cy}" r="${R}" fill="none" stroke-width="1.2"/>`);
      break;
    }
    case 4: { // diagonal bands
      const bands: string[] = [];
      for (let x = -120; x < 260; x += 30) bands.push(`<rect class="t1" x="${x}" y="-60" width="${r() < 0.5 ? 6 : 14}" height="220" fill-opacity="${rr(0.4, 0.9).toFixed(2)}"/>`);
      parts.push(`<g transform="rotate(${Math.round(rr(20, 60))} ${W / 2} ${H / 2})">${bands.join('')}</g>`);
      break;
    }
    case 5: // one soft shape and a small one
      parts.push(`<path class="t1" d="${blob(rr(50, 110), rr(30, 60), rr(28, 38))}"/>`);
      parts.push(`<path class="t2" d="${blob(rr(20, 140), rr(12, 78), rr(7, 12), 6)}" fill-opacity=".6"/>`);
      break;
    default: { // dot grid with a corner
      parts.push(`<path class="t1" d="M${rr(70, 120).toFixed(0)} ${H} L${W} ${rr(5, 35).toFixed(0)} L${W} ${H}Z"/>`);
      for (let y = 9; y < H; y += 12) for (let x = 8; x < W; x += 12) parts.push(`<circle class="t2" cx="${x}" cy="${y}" r="1" fill-opacity=".45"/>`);
    }
  }

  const letter = esc(((title.trim().match(/[\p{L}\p{N}]/u) || ['L'])[0]).toUpperCase());
  parts.push(`<text class="t2" x="10" y="${H - 10}" font-size="19" font-weight="600" ${FONT}>${letter}</text>`);
  return open('art', hue) + parts.join('') + `</svg>`;
}

// Office worker mode: the same seed draws a chart from a security team's tracker.
const SEV = ['#c00000', '#ed7d31', '#ffc000', '#5b9bd5', '#a5a5a5']; // critical, high, medium, low, info
const CHART_TITLES = ['Findings by severity', 'Alerts per day', 'ATT&CK coverage', 'Failed logins per hour', 'Noisiest rules', 'Days to remediate', 'CVSS score distribution'];
const SEV_NAMES = ['Critical', 'High', 'Medium', 'Low', 'Info'] as const;

/** A stable made-up finding for a video: an id and a severity, used by office mode. */
export function findingOf(id: string): { ref: string; level: number; label: (typeof SEV_NAMES)[number] } {
  const h = hash(id + '#finding');
  const level = [0, 1, 1, 2, 2, 2, 3, 3, 4][h % 9];
  return { ref: 'FND-' + String(h % 10000).padStart(4, '0'), level, label: SEV_NAMES[level] };
}

function chart(id: string, _title: string): string {
  const r = seeded(hash(id));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const kind = hash(id + '#kind') % 7;
  const parts: string[] = [`<rect class="c0" width="${W}" height="${H}"/>`];
  const x0 = 16, x1 = W - 8, y0 = 20, y1 = H - 12; // plot area
  const pw = x1 - x0, ph = y1 - y0;
  const axes = () => {
    for (let i = 0; i <= 3; i++) parts.push(`<path class="c1" d="M${x0} ${f1(y0 + (ph * i) / 3)}H${x1}" stroke-width="${i === 3 ? 0.9 : 0.4}"/>`);
  };
  const walk = (n: number, lo = 0.2, hi = 0.95) => {
    let v = rr(0.35, 0.7);
    const drift = rr(-0.04, 0.08);
    return Array.from({ length: n }, () => (v = Math.max(lo, Math.min(hi, v + drift + rr(-0.18, 0.18)))));
  };
  const line = (vals: number[]) => vals.map((v, i) => `${i ? 'L' : 'M'}${f1(x0 + (pw * i) / (vals.length - 1))} ${f1(y1 - v * ph)}`).join(' ');

  switch (kind) {
    case 0: { // severity donut with the total in the middle and a legend
      const cx = 56, cy = y0 + ph / 2 + 1, R = ph / 2 + 3;
      const w = [rr(0.2, 0.8), rr(0.8, 2), rr(1.5, 3), rr(1, 3)], sum = w.reduce((p, q) => p + q, 0);
      let t = -Math.PI / 2;
      w.forEach((v, i) => {
        const t2 = t + (v / sum) * Math.PI * 2;
        parts.push(`<path class="cs" d="M${cx} ${f1(cy)} L${f1(cx + R * Math.cos(t))} ${f1(cy + R * Math.sin(t))} A${f1(R)} ${f1(R)} 0 ${t2 - t > Math.PI ? 1 : 0} 1 ${f1(cx + R * Math.cos(t2))} ${f1(cy + R * Math.sin(t2))}Z" fill="${SEV[i]}" stroke-width=".8"/>`);
        parts.push(`<rect x="110" y="${27 + i * 12}" width="5" height="5" fill="${SEV[i]}"/><text class="c3" x="119" y="${32 + i * 12}" font-size="5.5" ${FONT}>${SEV_NAMES[i]}</text>`);
        t = t2;
      });
      parts.push(`<circle class="c0" cx="${cx}" cy="${f1(cy)}" r="${f1(R * 0.56)}"/><text class="c3" x="${cx}" y="${f1(cy + 3.5)}" text-anchor="middle" font-size="10" font-weight="700" ${FONT}>${Math.round(rr(18, 240))}</text>`);
      break;
    }
    case 1: { // alerts per day, the critical share stacked on top
      axes();
      const n = 7, slot = pw / n, vals = walk(n, 0.3, 0.9);
      vals.forEach((v, i) => {
        const x = x0 + slot * i + slot * 0.2, bw = slot * 0.6, crit = v * rr(0.08, 0.3);
        parts.push(`<rect x="${f1(x)}" y="${f1(y1 - v * ph)}" width="${f1(bw)}" height="${f1(v * ph)}" fill="${SEV[3]}"/>`);
        parts.push(`<rect x="${f1(x)}" y="${f1(y1 - v * ph)}" width="${f1(bw)}" height="${f1(crit * ph)}" fill="${SEV[0]}"/>`);
      });
      break;
    }
    case 2: { // technique heat map: tactics across, techniques down
      const cols = 9, rows = 5, cw = (W - 20) / cols, ch = (H - 30) / rows;
      for (let i = 0; i < cols; i++) for (let j = 0; j < rows; j++) {
        const v = r();
        const fill = v < 0.3 ? '' : v < 0.55 ? '#f8cbad' : v < 0.8 ? '#f4914e' : '#c00000';
        parts.push(`<rect ${fill ? `fill="${fill}"` : 'class="c4"'} x="${f1(10 + i * cw + 0.6)}" y="${f1(20 + j * ch + 0.6)}" width="${f1(cw - 1.2)}" height="${f1(ch - 1.2)}"/>`);
      }
      break;
    }
    case 3: { // one series against a red alert threshold
      axes();
      const vals = walk(10, 0.1, 0.95), th = rr(0.6, 0.8);
      parts.push(`<path d="${line(vals)}" fill="none" stroke="${SEV[3]}" stroke-width="1.6" stroke-linejoin="round"/>`);
      vals.forEach((v, i) => v > th && parts.push(`<circle cx="${f1(x0 + (pw * i) / 9)}" cy="${f1(y1 - v * ph)}" r="2" fill="${SEV[0]}"/>`));
      parts.push(`<path d="M${x0} ${f1(y1 - th * ph)}H${x1}" stroke="${SEV[0]}" stroke-width=".9" stroke-dasharray="3 2"/>`);
      break;
    }
    case 4: { // ranked horizontal bars
      const n = 5, slot = ph / n;
      const vals = walk(n).sort((p, q) => q - p);
      parts.push(`<path class="c1" d="M${x0 + 22} ${y0}V${y1}" stroke-width=".9"/>`);
      vals.forEach((v, i) => {
        parts.push(`<rect class="c2" x="${x0 - 4}" y="${f1(y0 + slot * i + slot * 0.36)}" width="${f1(rr(12, 22))}" height="2.6" rx="1.3"/>`);
        parts.push(`<rect x="${x0 + 22}" y="${f1(y0 + slot * i + slot * 0.2)}" width="${f1(v * (pw - 22))}" height="${f1(slot * 0.6)}" fill="${i === 0 ? SEV[1] : SEV[3]}"/>`);
      });
      break;
    }
    case 5: { // remediation time falling towards a target line
      axes();
      const vals = walk(9).sort((p, q) => q - p).map((v, i) => Math.max(0.12, v - i * 0.03 + rr(-0.05, 0.05)));
      parts.push(`<path d="${line(vals)} L${x1} ${y1} L${x0} ${y1}Z" fill="${SEV[3]}" fill-opacity=".35"/>`);
      parts.push(`<path d="${line(vals)}" fill="none" stroke="#2e75b6" stroke-width="1.4"/>`);
      parts.push(`<path d="M${x0} ${f1(y1 - 0.3 * ph)}H${x1}" stroke="#70ad47" stroke-width=".9" stroke-dasharray="3 2"/>`);
      break;
    }
    default: { // score histogram, coloured by severity band
      axes();
      const n = 10, slot = pw / n, peak = rr(4, 8);
      for (let i = 0; i < n; i++) {
        const v = Math.max(0.06, Math.exp(-((i - peak) ** 2) / 7) * rr(0.7, 0.95));
        parts.push(`<rect x="${f1(x0 + slot * i + 1)}" y="${f1(y1 - v * ph)}" width="${f1(slot - 2)}" height="${f1(v * ph)}" fill="${i >= 9 ? SEV[0] : i >= 7 ? SEV[1] : i >= 4 ? SEV[2] : SEV[3]}"/>`);
      }
    }
  }

  parts.push(`<text class="c3" x="${W / 2}" y="12" text-anchor="middle" font-size="7.5" font-family="Calibri,Carlito,'Segoe UI',Arial,sans-serif">${esc(CHART_TITLES[kind])}</text>`);
  return open('art chart', 0) + parts.join('') + `</svg>`;
}

// Antique chart mode: the same seed draws a scrap of a nineteenth-century travel chart.
// A coast in ink, washes in bands around a red point of origin, a graticule and a
// double neatline. Classes: m0 paper, mi ink line, mg graticule, w1..w5 washes,
// mo origin, mt text, mc cartouche.
function map(id: string, title: string): string {
  const r = seeded(hash(id));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const parts: string[] = [`<rect class="m0" width="${W}" height="${H}"/>`];

  // A closed coast through points at seeded radii. The same shape scaled about the
  // origin gives the bands of equal travel time.
  const land = (cx: number, cy: number, R: number, n: number, squash: number) => {
    const radii = Array.from({ length: n }, () => rr(0.6, 1.15));
    return (k: number, ox = cx, oy = cy) => {
      const pts = radii.map((q, i) => {
        const t = (i / n) * Math.PI * 2;
        const x = cx + Math.cos(t) * R * q, y = cy + Math.sin(t) * R * q * squash;
        return [ox + (x - ox) * k, oy + (y - oy) * k];
      });
      const mid = (p: number[], q: number[]) => `${f1((p[0] + q[0]) / 2)} ${f1((p[1] + q[1]) / 2)}`;
      let d = 'M' + mid(pts[n - 1], pts[0]);
      for (let i = 0; i < n; i++) d += ` Q${f1(pts[i][0])} ${f1(pts[i][1])} ${mid(pts[i], pts[(i + 1) % n])}`;
      return d + 'Z';
    };
  };

  const ax = rr(46, 78), ay = rr(36, 52);
  const main = land(ax, ay, rr(36, 46), 11, 0.62);
  const ox = ax + rr(-14, 14), oy = ay + rr(-7, 7); // the origin, somewhere inland
  const order = hash(id + '#wash') % 2 ? [5, 4, 3, 2, 1] : [4, 5, 3, 2, 1];
  parts.push(`<path class="w${order[0]}" d="${main(1)}"/>`);
  [0.78, 0.56, 0.36, 0.18].forEach((k, i) => parts.push(`<path class="w${order[i + 1]} mi" d="${main(k, ox, oy)}" stroke-width=".25" stroke-dasharray="1 1.2"/>`));
  parts.push(`<path class="mi" d="${main(1)}" fill="none" stroke-width=".7"/>`);
  // A second land across the water, and an island or two.
  const far = land(ax > 62 ? rr(8, 22) : rr(136, 152), rr(24, 62), rr(16, 24), 8, 0.9);
  parts.push(`<path class="w${order[0]} mi" d="${far(1)}" stroke-width=".7"/><path class="w${order[1]} mi" d="${far(0.55)}" stroke-width=".25" stroke-dasharray="1 1.2"/>`);
  for (let i = 0; i < 2; i++) parts.push(`<ellipse class="w${order[0]} mi" cx="${f1(rr(96, 126))}" cy="${f1(rr(16, 74))}" rx="${f1(rr(1.5, 4))}" ry="${f1(rr(1, 2.5))}" stroke-width=".5"/>`);

  // Graticule over everything, as on a printed sheet.
  for (let x = 20; x < W; x += 24) parts.push(`<path class="mg" d="M${x} 5V${H - 5}" stroke-width=".3"/>`);
  for (let y = 22; y < H; y += 22) parts.push(`<path class="mg" d="M5 ${y}H${W - 5}" stroke-width=".3"/>`);

  // Towns, and the origin with its rings.
  for (let i = 0; i < 4; i++) {
    const t = rr(0, Math.PI * 2), d = rr(8, 26), x = ox + Math.cos(t) * d, y = oy + Math.sin(t) * d * 0.6;
    parts.push(`<circle class="mi m0" cx="${f1(x)}" cy="${f1(y)}" r=".9" stroke-width=".4"/><path class="mi" d="M${f1(x + 2)} ${f1(y)}h${f1(rr(5, 11))}" stroke-width=".45" stroke-opacity=".55"/>`);
  }
  parts.push(`<circle class="mo" cx="${f1(ox)}" cy="${f1(oy)}" r="3.2" fill="none" stroke-width=".4"/><circle class="mo" cx="${f1(ox)}" cy="${f1(oy)}" r="1.4" stroke-width="0"/>`);

  // Neatline: two rules with degree ticks between them.
  let ticks = '';
  for (let x = 20; x < W; x += 24) ticks += `M${x} 2.5v2.5M${x} ${H - 5}v2.5`;
  for (let y = 22; y < H; y += 22) ticks += `M2.5 ${y}h2.5M${W - 5} ${y}h2.5`;
  parts.push(`<path class="m0" fill-rule="evenodd" d="M0 0H${W}V${H}H0ZM5 5V${H - 5}H${W - 5}V5Z"/>`);
  parts.push(`<rect class="mi" x="2.5" y="2.5" width="${W - 5}" height="${H - 5}" fill="none" stroke-width=".9"/><rect class="mi" x="5" y="5" width="${W - 10}" height="${H - 10}" fill="none" stroke-width=".35"/><path class="mi" d="${ticks}" stroke-width=".4"/>`);

  // The cartouche: the title in spaced capitals.
  const t = title.trim();
  const name = (t.length > 20 ? t.slice(0, 19).trimEnd() + '…' : t || 'Chart').toUpperCase();
  const bx = ax > 62 ? 9 : W - 9 - 74;
  parts.push(`<rect class="mc mi" x="${bx}" y="${H - 27}" width="74" height="18" stroke-width=".5"/><rect class="mi" x="${bx + 1.5}" y="${H - 25.5}" width="71" height="15" fill="none" stroke-width=".25"/>`);
  parts.push(`<text class="mt" x="${bx + 37}" y="${H - 15.6}" text-anchor="middle" font-size="4.6" letter-spacing=".7" font-weight="600" font-family="'Playfair Display','EB Garamond',Georgia,serif">${esc(name)}</text>`);
  return open('art map', 0) + parts.join('') + `</svg>`;
}

/** A hue and a letter for a channel avatar, stable per channel. */
// Christmas: each thumbnail is a small printed card, as cut in lino and pulled in three
// inks. One motif, a ruled border and a door number as on an advent calendar. The inks
// come from styles/skins/xmas.css (classes v0 to v3 pick the paper).
function xmas(id: string, _title: string): string {
  const r = seeded(hash(id));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const parts: string[] = [`<rect class="p0" width="${W}" height="${H}"/>`];
  const spark = (x: number, y: number, s: number, cls = 'p2') =>
    `<path class="${cls}" d="M${f1(x)} ${f1(y - s)}l${f1(s * 0.26)} ${f1(s * 0.74)}L${f1(x + s)} ${f1(y)}l${f1(-s * 0.74)} ${f1(s * 0.26)}L${f1(x)} ${f1(y + s)}l${f1(-s * 0.26)} ${f1(-s * 0.74)}L${f1(x - s)} ${f1(y)}l${f1(s * 0.74)} ${f1(-s * 0.26)}z"/>`;
  // Snow, kept away from the middle where the motif sits.
  for (let i = 0; i < 12; i++) {
    const x = rr(8, W - 8), y = rr(8, H - 8);
    if (Math.abs(x - 80) < 30 && Math.abs(y - 46) < 30) continue;
    parts.push(`<circle class="p1" cx="${f1(x)}" cy="${f1(y)}" r="${f1(rr(0.6, 1.3))}" fill-opacity=".5"/>`);
  }
  const kind = hash(id + '#kind') % 9;
  let m = '';
  switch (kind) {
    case 0: // a fir with a garland and a star
      m = `<path class="p1" d="M0-29 10-15H5l10 14H8l12 16h-40l12-16h-7l10-14h-5z"/><rect class="p3" x="-3" y="15" width="6" height="7"/>` +
        `<path class="s2" d="M-7-7q7 5 15-2M-12 7q12 7 25-2"/>` +
        `<circle class="p3" cx="-4" cy="-13" r="1.7"/><circle class="p3" cx="6" cy="1" r="1.7"/><circle class="p3" cx="-8" cy="11" r="1.7"/><circle class="p3" cx="11" cy="10" r="1.7"/>` + spark(0, -33, 5);
      break;
    case 1: { // an eight-point star, as knitted on a jumper
      for (let k = 0; k < 8; k++) m += `<path class="${k % 2 ? 'p2' : 'p1'}" transform="rotate(${k * 45})" d="M0 0 4.2-10 0-27-4.2-10z"/>`;
      for (let k = 0; k < 8; k++) m += `<circle class="p3" transform="rotate(${k * 45 + 22.5})" cx="0" cy="-21" r="1.5"/>`;
      m += `<rect class="p0" x="-2.6" y="-2.6" width="5.2" height="5.2" transform="rotate(45)"/>`;
      break;
    }
    case 2: { // a snow crystal
      for (let k = 0; k < 6; k++) m += `<path class="s1" transform="rotate(${k * 60})" d="M0 0v-27M0-9l-6-6M0-9l6-6M0-18l-5-5M0-18l5-5"/>`;
      m += `<circle class="p2" r="3.2"/>`;
      break;
    }
    case 3: // a bauble
      m = `<circle class="s2" cx="0" cy="-27" r="3"/><rect class="p2" x="-4" y="-25" width="8" height="5" rx="1"/><circle class="p1" cy="0" r="20"/>` +
        `<path class="s3" d="M-19-3l4.75 5 4.75-5 4.75 5 4.75-5 4.75 5 4.75-5 4.75 5 4.75-5"/><path class="s0" d="M-17-10h34M-16 10h32"/>` +
        [-10, -5, 0, 5, 10].map((x) => `<circle class="p2" cx="${x}" cy="15" r="1.3"/>`).join('');
      break;
    case 4: // a candle
      m = `<circle class="p2" cy="-17" r="17" fill-opacity=".16"/><circle class="p2" cy="-17" r="10" fill-opacity=".22"/>` +
        `<path class="p2" d="M0-27c5 6 5 11 0 14-5-3-5-8 0-14z"/><path class="s3" d="M0-13v3"/>` +
        `<rect class="p1" x="-6" y="-10" width="12" height="28" rx="1.5"/><path class="p0" d="M-6-4c2 3 4 3 4 0v-6h-4z" fill-opacity=".25"/>` +
        `<ellipse class="p3" cy="19" rx="15" ry="3.6"/>`;
      break;
    case 5: { // holly
      const leaf = 'M0 0Q-5-9-12-7Q-11-13-19-14Q-18-8-27-8Q-22-3-28 3Q-20 2-18 9Q-12 4-8 9Q-5 3 0 0z';
      m = `<path class="p1" transform="rotate(-18)" d="${leaf}"/><path class="p1" transform="scale(-1 1) rotate(-18)" d="${leaf}"/>` +
        `<path class="s0" d="M-4-1-23-3M4-1l19-2"/>` +
        `<circle class="p3" cx="0" cy="3" r="4.6"/><circle class="p3" cx="-5" cy="-5" r="4.6"/><circle class="p3" cx="5" cy="-5" r="4.6"/><circle class="p1" cx="-6.300" cy="-6.500" r="1" fill-opacity=".7"/>`;
      m = `<g transform="translate(0 6)">${m}</g>`;
      break;
    }
    case 6: // a parcel
      m = `<rect class="p1" x="-18" y="-4" width="36" height="24" rx="1"/><rect class="p1" x="-21" y="-12" width="42" height="7" rx="1"/>` +
        `<rect class="p3" x="-3.500" y="-12" width="7" height="32"/><path class="p3" d="M0-12c-6-13-19-11-15-3 2 4 10 4 15 3zM0-12c6-13 19-11 15-3-2 4-10 4-15 3z"/><circle class="p2" cy="-12" r="2.6"/>`;
      break;
    case 7: // a bell
      m = `<circle class="s2" cy="-27" r="3"/><path class="p1" d="M0-25c-10 0-14 8-14 18v8l-5 8h38l-5-8v-8c0-10-4-18-14-18z"/>` +
        `<path class="s3" d="M-14 1h28"/><circle class="p2" cy="12" r="3.600"/>`;
      break;
    default: { // a moon over a wood
      const hill = (base: number, amp: number, freq: number, phase: number, cls: string, op: string) => {
        let d = `M-80 44`;
        for (let x = -80; x <= 80; x += 8) d += ` L${x} ${f1(base + amp * Math.sin(x * freq + phase))}`;
        return `<path class="${cls}" d="${d} L80 44Z" fill-opacity="${op}"/>`;
      };
      const fir = (x: number, y: number, s: number) => `<path class="p1" transform="translate(${f1(x)} ${f1(y)}) scale(${f1(s)})" d="M0-14 5-6H2.500L7 1h-14l4.500-7H-5z"/>`;
      m = `<circle class="p2" cx="${f1(rr(24, 44))}" cy="-22" r="9"/>` + hill(16, 4, rr(0.03, 0.05), rr(0, 6), 'p3', '.55') + fir(rr(-50, -30), 15, 1.3) + fir(rr(-22, -8), 17, 1) + fir(rr(4, 18), 15, 1.5) + hill(26, 3, rr(0.04, 0.06), rr(0, 6), 'p1', '1');
    }
  }
  const scale = kind === 8 ? 1 : rr(1.02, 1.16);
  parts.push(`<g transform="translate(80 ${kind === 8 ? 46 : 47}) scale(${f1(scale)})">${m}</g>`);
  if (kind !== 8) parts.push(spark(rr(20, 36), rr(30, 42), 3.2), spark(rr(122, 138), rr(54, 70), 2.6));
  parts.push(`<rect class="fr" x="4.500" y="4.500" width="${W - 9}" height="${H - 9}" rx="2.500"/>`);
  parts.push(`<text class="p2 no" x="11" y="17" font-size="7.500">No. ${1 + (hash(id + '#door') % 24)}</text>`);
  return open(`art xc v${hash(id + '#ink') % 4}`, 0) + parts.join('') + `</svg>`;
}

// Terminal: each thumbnail is one pane of a system monitor. A legend row with a name
// taken from the title, then a graph. Colours come from styles/skins/term.css.
function term(id: string, title: string): string {
  const r = seeded(hash(id));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const parts: string[] = [`<rect class="k0" width="${W}" height="${H}"/>`];
  const kind = hash(id + '#kind') % 5;
  const base = 83, top = 21;
  // One column of a graph: green at the bottom, amber in the middle, coral at the top.
  const column = (x: number, w: number, h: number) => {
    const cut = [[0, 26, 'kg'], [26, 46, 'ka'], [46, 99, 'kc']] as const;
    for (const [lo, hi, cls] of cut) if (h > lo) parts.push(`<rect class="${cls}" x="${f1(x)}" y="${f1(base - Math.min(h, hi))}" width="${f1(w)}" height="${f1(Math.min(h, hi) - lo)}"/>`);
  };
  switch (kind) {
    case 0: { // load over time
      for (const y of [37, 57]) parts.push(`<path class="kd" d="M6 ${y}h148" stroke-dasharray="1 3"/>`);
      let h = rr(12, 40);
      for (let i = 0; i < 38; i++) {
        h = Math.max(4, Math.min(60, h + rr(-11, 11)));
        column(6 + i * 3.9, 3, h);
      }
      break;
    }
    case 1: { // a spectrum
      const peak = rr(2, 11);
      for (let i = 0; i < 14; i++) {
        const h = Math.max(5, 58 * Math.exp(-((i - peak) ** 2) / 22) * rr(0.55, 1) + rr(0, 8));
        column(8 + i * 10.4, 7.4, h);
        parts.push(`<rect class="kx" x="${f1(8 + i * 10.4)}" y="${f1(base - h - 4)}" width="7.400" height="1.400"/>`);
      }
      break;
    }
    case 2: // activity by day
      for (let c = 0; c < 22; c++)
        for (let row = 0; row < 7; row++) {
          const v = r();
          parts.push(`<rect class="${v < 0.45 ? 'kq' : v < 0.7 ? 'kg lo' : v < 0.9 ? 'kg' : 'ka'}" x="${f1(8 + c * 6.6)}" y="${f1(top + row * 9)}" width="5.200" height="7.400" rx="1"/>`);
        }
      break;
    case 3: { // a signal on a scope
      parts.push(`<path class="kd" d="M6 52h148" stroke-dasharray="2 3"/>`);
      const wave = (a1: number, f: number, a2: number, g: number, ph: number) => {
        let d = '';
        for (let x = 6; x <= 154; x += 2) d += `${x === 6 ? 'M' : 'L'}${x} ${f1(52 + a1 * Math.sin(x * f + ph) + a2 * Math.sin(x * g + ph * 2))}`;
        return d;
      };
      parts.push(`<path class="kl" d="${wave(rr(8, 14), rr(0.05, 0.09), rr(3, 7), rr(0.15, 0.3), rr(0, 6))}"/>`);
      parts.push(`<path class="kt" d="${wave(rr(12, 22), rr(0.04, 0.08), rr(4, 9), rr(0.12, 0.26), rr(0, 6))}"/>`);
      break;
    }
    default: { // a block figure between two meters
      const cell = 8.6, cols = 7, x0 = 80 - (cols * cell) / 2;
      for (let y = 0; y < 7; y++)
        for (let x = 0; x < 4; x++) {
          if (r() < 0.48) continue;
          const cls = r() < 0.22 ? 'ka' : 'kg';
          for (const cx of x === cols - 1 - x ? [x] : [x, cols - 1 - x]) parts.push(`<rect class="${cls}" x="${f1(x0 + cx * cell)}" y="${f1(top + y * cell)}" width="${cell - 1}" height="${cell - 1}"/>`);
        }
      for (const x of [10, 128])
        for (let i = 0; i < 7; i++) {
          parts.push(`<rect class="kq" x="${x}" y="${f1(top + 1 + i * cell)}" width="22" height="4"/><rect class="${i % 3 === 1 ? 'ka' : 'kt'}" x="${x}" y="${f1(top + 1 + i * cell)}" width="${f1(rr(4, 22))}" height="4"/>`);
        }
    }
  }
  const mono = `font-family="ui-monospace,Menlo,Consolas,monospace"`;
  const name = esc((title.trim().toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '_').replace(/^_+|_+$/g, '') || 'video').slice(0, 20));
  parts.push(`<path class="kd" d="M0 15.500h${W}"/>`);
  parts.push(`<text class="kn" x="7" y="11" font-size="7.500" ${mono}>${name}</text>`);
  parts.push(`<text class="kx" x="${W - 7}" y="11" font-size="7.500" text-anchor="end" ${mono}>${['load', 'spectrum', 'activity', 'signal', 'sprite'][kind]}</text>`);
  return open('art tm', 0) + parts.join('') + `</svg>`;
}

export function avatarArt(id: string, title = ''): { hue: number; letter: string } {
  return { hue: hash(id || title) % 360, letter: ((title.trim().replace(/^@/, '').match(/[\p{L}\p{N}]/u) || ['?'])[0]).toUpperCase() };
}
