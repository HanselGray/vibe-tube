import { hash, seeded, esc, f1, W, H, open, keyword, sigil, span, type ArtMeta } from './core';

// Antique chart mode: every thumbnail is a sheet from a nineteenth-century passage chart,
// and the sheet is about the video.
//   The title    names the sheet: its key word in the cartouche, the opening words as the note.
//   The length   is the passage: a dotted course out of the red port with a cross stroke per
//                unit of time, a ship where the video ends, and a scale bar under the title
//                that measures the same units.
//   The channel  is the publisher: its mark is stamped in red in a corner, the same on
//                every sheet of one channel.
// Classes: m0 paper, mi ink line, mf ink fill, mg graticule, w1..w5 washes, mo port,
// mr course, mt text, mc cartouche, mcart the cartouche group, mseal the stamp.

type Pt = [number, number];
const SERIF = `font-family="'EB Garamond',Georgia,'Times New Roman',serif"`;
const DISPLAY = `font-family="'Playfair Display','EB Garamond',Georgia,serif"`;
// The cartouche sits in the top left of the design. The sheet is then mirrored or turned
// over, so it ends up in any corner but the bottom right, where the duration chip is.
const CW = 66, CX = 8, CY = 8;
// Scale units in seconds. The one picked puts two to five cross strokes on the course.
const UNITS = [5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 18000, 36000, 86400];

const unitLabel = (s: number) => (s < 60 ? `${s} sec.` : s < 3600 ? `${Math.round(s / 60)} min.` : `${+(s / 3600).toFixed(1)} h.`);
// Rough width of a string in ems: wide scripts count double.
const ems = (s: string, latin: number) => {
  let w = 0;
  for (const ch of s) w += /[\u1100-\u11ff\u2e80-\u9fff\uac00-\ud7af\uf900-\ufaff\uff00-\uffef]/.test(ch) ? 1 : ch === ' ' ? 0.28 : latin;
  return w;
};
/** Cuts to `max` characters (not UTF-16 units), with an ellipsis. */
const clip = (s: string, max: number) => {
  const chars = [...s];
  return chars.length > max ? chars.slice(0, max - 1).join('').trimEnd() + '…' : s;
};

export function map(id: string, title: string, meta: ArtMeta): string {
  const r = seeded(hash(id + '#map'));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const comp = Math.floor(r() * 6);
  const turn = r();
  const mx = turn >= 0.4 && turn < 0.75, fy = turn >= 0.75;
  const X = (x: number) => (mx ? W - x : x), Y = (y: number) => (fy ? H - y : y);
  const P = (x: number, y: number) => `${f1(X(x))} ${f1(Y(y))}`;
  const wash = [1, 2, 3, 4, 5];
  for (let i = 4; i > 0; i--) {
    const j = Math.floor(r() * (i + 1));
    [wash[i], wash[j]] = [wash[j], wash[i]];
  }

  // A land is a closed curve through points at seeded radii. A centre far off the sheet
  // gives a coast, a centre on it an island.
  const land = (cx: number, cy: number, R: number, n: number, squash: number, lo = 0.62, hi = 1.14) => {
    const v: Pt[] = Array.from({ length: n }, (_, i) => {
      const q = rr(lo, hi), t = (i / n) * Math.PI * 2;
      return [cx + Math.cos(t) * R * q, cy + Math.sin(t) * R * q * squash];
    });
    const path = (k = 1, ox = cx, oy = cy) => {
      const p = v.map(([x, y]): Pt => [ox + (x - ox) * k, oy + (y - oy) * k]);
      const mid = (a: Pt, b: Pt) => P((a[0] + b[0]) / 2, (a[1] + b[1]) / 2);
      let d = 'M' + mid(p[n - 1], p[0]);
      for (let i = 0; i < n; i++) d += `Q${P(p[i][0], p[i][1])} ${mid(p[i], p[(i + 1) % n])}`;
      return d + 'Z';
    };
    const inside = (x: number, y: number, pad = 0) => {
      // A positive `pad` widens the land by about that much, a negative one narrows it.
      const dx = x - cx, dy = y - cy, len = Math.hypot(dx, dy) || 1, k = Math.max(0, 1 - pad / len);
      const px = cx + dx * k, py = cy + dy * k;
      let hit = false;
      for (let i = 0, j = n - 1; i < n; j = i++)
        if (v[i][1] > py !== v[j][1] > py && px < ((v[j][0] - v[i][0]) * (py - v[i][1])) / (v[j][1] - v[i][1]) + v[i][0]) hit = !hit;
      return hit;
    };
    /** The point of the coast nearest to a target. The curve passes through the middle of each side. */
    const near = (tx: number, ty: number): Pt => {
      let best: Pt = v[0], bd = Infinity;
      for (let i = 0; i < n; i++) {
        const a = v[i], b = v[(i + 1) % n], m: Pt = [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2], d = (m[0] - tx) ** 2 + (m[1] - ty) ** 2;
        if (d < bd) (bd = d), (best = m);
      }
      return best;
    };
    return { path, inside, near, cx, cy, R };
  };
  type Land = ReturnType<typeof land>;

  // ---- the six sheets: the lands, the port, the bands' centre and the course's waypoints
  const lands: Land[] = [];
  let port: Pt, way: Pt[], band: Pt, rhumb: Pt | null = null, river = false, isles = 2;
  const j = (n: number) => rr(-n, n);
  if (comp === 0) {
    // An island, with another land across the water.
    lands.push(land(106 + j(5), 47 + j(4), rr(27, 32), 11, 0.66), land(16 + j(8), 88, rr(22, 27), 9, 0.8));
    port = lands[0].near(150, 52);
    way = [[146, 56 + j(3)], [136, 76], [104 + j(6), 80], [70, 72 + j(3)], lands[1].near(40, 66)];
    band = [lands[0].cx + 6, lands[0].cy];
  } else if (comp === 1) {
    // A coast down one side.
    lands.push(land(178, 45 + j(10), rr(62, 68), 15, 1, 0.9, 1.1));
    port = lands[0].near(100, 44 + j(12));
    way = [[92, 52 + j(4)], [72, 64 + j(4)], [48, 70 + j(3)], [24, 62], [16, 47 + j(4)]];
    band = [port[0] + 26, port[1]];
    isles = 3;
  } else if (comp === 2) {
    // A strait between two lands.
    lands.push(land(80 + j(8), 127, rr(60, 63), 15, 1, 0.93, 1.07), land(112 + j(10), -35, rr(60, 63), 15, 1, 0.93, 1.07));
    port = lands[0].near(56, 66);
    way = [[port[0] + 8, port[1] - 11], [88, 49 + j(2)], [108, 47 + j(2)], [130, 49 + j(2)], [145, 44]];
    band = [port[0] + 8, port[1] + 24];
    isles = 1;
  } else if (comp === 3) {
    // An archipelago.
    const at: Pt[] = [[92, 20], [130, 34], [142, 66], [100, 64], [56, 50], [24, 68], [88, 82]];
    for (const [x, y] of at) lands.push(land(x + j(3), y + j(2), rr(6.5, 9.5), 8, 0.74, 0.7, 1.15));
    port = lands[0].near(100, 30);
    way = [[111, 33], [117, 51 + j(2)], [84, 47 + j(2)], [76, 64], [44, 62 + j(2)], [38, 80]];
    band = [lands[0].cx, lands[0].cy];
    isles = 0;
  } else if (comp === 4) {
    // A river mouth.
    lands.push(land(96 + j(8), 152, rr(94, 99), 18, 1, 0.94, 1.05));
    port = lands[0].near(100, 55);
    way = [[port[0] - 3, port[1] - 13], [118, 38 + j(3)], [138, 28], [146, 17]];
    band = [port[0] + 4, port[1] + 30];
    river = true;
  } else {
    // Open sea, with rhumb lines.
    lands.push(land(154, 89, rr(30, 34), 10, 0.9, 0.8, 1.1));
    port = lands[0].near(124, 62);
    way = [[112, 62 + j(3)], [88, 66 + j(3)], [62, 55 + j(3)], [44, 62 + j(3)], [23, 51], [15, 44]];
    band = [lands[0].cx - 4, lands[0].cy - 4];
    rhumb = [96 + j(8), 34 + j(5)];
    isles = 1;
  }

  // ---- the course, as a smooth line through the waypoints, sampled
  const knots: Pt[] = [port, ...way];
  const line: Pt[] = [];
  for (let i = 0; i < knots.length - 1; i++) {
    const a = knots[Math.max(0, i - 1)], b = knots[i], c = knots[i + 1], d = knots[Math.min(knots.length - 1, i + 2)];
    for (let s = 0; s < 10; s++) {
      const t = s / 10, t2 = t * t, t3 = t2 * t;
      line.push([
        0.5 * (2 * b[0] + (c[0] - a[0]) * t + (2 * a[0] - 5 * b[0] + 4 * c[0] - d[0]) * t2 + (3 * b[0] - a[0] - 3 * c[0] + d[0]) * t3),
        0.5 * (2 * b[1] + (c[1] - a[1]) * t + (2 * a[1] - 5 * b[1] + 4 * c[1] - d[1]) * t2 + (3 * b[1] - a[1] - 3 * c[1] + d[1]) * t3)
      ]);
    }
  }
  line.push(knots[knots.length - 1]);
  const along = [0];
  for (let i = 1; i < line.length; i++) along.push(along[i - 1] + Math.hypot(line[i][0] - line[i - 1][0], line[i][1] - line[i - 1][1]));
  const total = along[along.length - 1];
  /** The point at a distance along the course, and the direction there. */
  const at = (dist: number): [Pt, Pt] => {
    let i = 1;
    while (i < line.length - 1 && along[i] < dist) i++;
    const a = line[i - 1], b = line[i], seg = along[i] - along[i - 1] || 1, t = Math.min(1, Math.max(0, (dist - along[i - 1]) / seg));
    return [[a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t], [(b[0] - a[0]) / seg, (b[1] - a[1]) / seg]];
  };
  const nearCourse = (x: number, y: number, d: number) => line.some((p) => Math.abs(p[0] - x) < d && Math.abs(p[1] - y) < d);

  const dur = meta.duration && meta.duration > 0 ? meta.duration : 0;
  const sailed = meta.live ? total * rr(0.4, 0.62) : dur ? Math.min(total, 14 + span(dur) * 96) : 0;
  let unit = UNITS[0];
  for (const u of UNITS) if (dur / u >= 2) unit = u;
  const step = dur ? sailed / (dur / unit) : 0; // one unit of time, in sheet units

  // ---- the cartouche's box, known before the sea is filled so that nothing important hides under it
  const scaled = dur > 0 && !meta.live;
  const ch = scaled ? 29 : meta.live ? 24.5 : 19.5;
  const inCart = (x: number, y: number, pad = 0) => x < CX + CW + pad && y < CY + ch + pad;

  // ---- the publisher's stamp takes one of the two corners left by the cartouche and the duration
  // chip: the one further from the ship and the port, and off the land where it can be. It is
  // chosen now, so that islands and soundings keep out of it.
  const cells = sigil(meta.channel);
  let seal: Pt | null = null;
  if (cells.length) {
    const spots: Pt[] = fy ? [[19.5, 19.5], [W - 19.5, 19.5]] : mx ? [[19.5, 19.5], [19.5, H - 19.5]] : [[W - 19.5, 19.5], [19.5, H - 19.5]];
    const ship = at(sailed)[0];
    // Under the stamp, in order of harm: the ship or the port, land, the course. Otherwise the further corner.
    const clear = (q: Pt) => {
      const d = Math.min(Math.hypot(q[0] - X(ship[0]), q[1] - Y(ship[1])), Math.hypot(q[0] - X(port[0]), q[1] - Y(port[1])));
      const x = X(q[0]), y = Y(q[1]);
      return Math.min(d, 30) - (d < 15 ? 60 : 0) - (lands.some((l) => l.inside(x, y, 6)) ? 40 : 0) - (sailed > 0 && nearCourse(x, y, 9) ? 25 : 0);
    };
    seal = clear(spots[0]) >= clear(spots[1]) ? spots[0] : spots[1];
    // In the archipelago an island can lie in both corners: the one under the stamp is left off the sheet.
    if (comp === 3) for (let i = lands.length - 1; i > 0; i--) if (Math.hypot(X(lands[i].cx) - seal[0], Y(lands[i].cy) - seal[1]) < 24) lands.splice(i, 1);
  }
  /** True for a point of the design that lies under the stamp, or within `pad` of it. */
  const inSeal = (x: number, y: number, pad = 0) => seal !== null && Math.hypot(X(x) - seal[0], Y(y) - seal[1]) < 10.5 + pad;

  const parts: string[] = [`<rect class="m0" width="${W}" height="${H}"/>`];

  // Small islands, clear of the course.
  for (let i = 0, tries = 0; i < isles && tries < 30; tries++) {
    const x = rr(14, 146), y = rr(14, 78);
    if (nearCourse(x, y, 9) || inCart(x, y, 6) || inSeal(x, y, 5) || lands.some((l) => l.inside(x, y, 9))) continue;
    lands.push(land(x, y, rr(2.2, 4.4), 6, 0.7, 0.7, 1.2));
    i++;
  }

  // Water lines along every coast, then the lands and the bands of equal travel time.
  for (const l of lands) {
    const big = l.R > 12;
    parts.push(`<path class="mi" fill="none" d="${l.path((l.R + (big ? 2.4 : 1.5)) / l.R)}" stroke-width=".28" stroke-opacity=".5"/>`);
    if (big) parts.push(`<path class="mi" fill="none" d="${l.path((l.R + 5.2) / l.R)}" stroke-width=".22" stroke-opacity=".28"/>`);
  }
  lands.forEach((l, i) => {
    const main = i === 0, big = l.R > 12;
    parts.push(`<path class="w${wash[main ? 0 : big ? 1 : 0]}" d="${l.path()}"/>`);
    if (main && comp !== 3)
      (l.R > 50 ? [0.9, 0.8, 0.69, 0.56] : [0.8, 0.6, 0.41, 0.23]).forEach((k, b) => parts.push(`<path class="w${wash[b + 1]} mi" d="${l.path(k, band[0], band[1])}" stroke-width=".25" stroke-dasharray="1 1.2"/>`));
    else if (l.R > 5) parts.push(`<path class="w${wash[(i % 4) + 1]} mi" d="${l.path(0.52)}" stroke-width=".25" stroke-dasharray="1 1.2"/>`);
    parts.push(`<path class="mi" fill="none" d="${l.path()}" stroke-width="${big ? 0.7 : 0.5}" stroke-linejoin="round"/>`);
  });

  if (river) {
    // The river runs inland from the port in two bank lines that close up.
    const left: string[] = [], right: string[] = [];
    const x0 = port[0], y0 = port[1], bend = rr(3, 6) * (r() < 0.5 ? -1 : 1);
    for (let s = 0; s <= 8; s++) {
      const t = s / 8, y = y0 + 1 + t * 34, x = x0 + Math.sin(t * 4.2) * bend + t * bend, wd = 2.6 * (1 - t) + 0.25;
      left.push(P(x - wd, y));
      right.push(P(x + wd, y));
    }
    parts.push(`<path class="m0" d="M${left.join('L')}L${right.reverse().join('L')}Z"/><path class="mi" fill="none" d="M${left.join('L')}M${right.join('L')}" stroke-width=".45"/>`);
  }

  // Rhumb lines from a point in the open sea. A sheet without a passage gets them too.
  if (!sailed && !rhumb) rhumb = way[way.length >> 1];
  if (rhumb) {
    let d = '';
    for (let i = 0; i < 16; i++) {
      const t = (i / 16) * Math.PI * 2;
      d += `M${P(rhumb[0] + Math.cos(t) * 3, rhumb[1] + Math.sin(t) * 3)}L${P(rhumb[0] + Math.cos(t) * 190, rhumb[1] + Math.sin(t) * 190)}`;
    }
    parts.push(`<path class="mg" d="${d}" stroke-width=".3"/><circle class="mi" fill="none" cx="${f1(X(rhumb[0]))}" cy="${f1(Y(rhumb[1]))}" r="3" stroke-width=".3" stroke-opacity=".6"/>`);
  }

  // Graticule over everything, as on a printed sheet.
  let grat = '';
  for (let x = 20; x < W; x += 24) grat += `M${x} 5V${H - 5}`;
  for (let y = 22; y < H; y += 22) grat += `M5 ${y}H${W - 5}`;
  parts.push(`<path class="mg" d="${grat}" stroke-width=".3"/>`);

  // Soundings in the water, and a few towns on the main land.
  const leads: Pt[] = [];
  for (let i = 0, tries = 0; i < 9 && tries < 40; tries++) {
    const x = rr(12, 148), y = rr(13, 80);
    if (inCart(x, y, 4) || nearCourse(x, y, 4) || inSeal(x, y, 3) || lands.some((l) => l.inside(x, y, 4)) || leads.some((q) => Math.abs(q[0] - x) < 9 && Math.abs(q[1] - y) < 6)) continue;
    leads.push([x, y]);
    parts.push(`<text class="mt" x="${f1(X(x))}" y="${f1(Y(y) + 1)}" text-anchor="middle" font-size="3" font-style="italic" fill-opacity=".62" ${SERIF}>${Math.floor(rr(3, 48))}</text>`);
    i++;
  }
  for (let i = 0, tries = 0; i < 3 && tries < 24; tries++) {
    const x = band[0] + j(24), y = band[1] + j(16);
    if (x < 10 || x > 142 || y < 10 || y > 80 || inCart(x, y, 3) || !lands[0].inside(x, y, -3.5) || Math.hypot(x - port[0], y - port[1]) < 7) continue;
    const len = rr(5, 10) * (mx ? -1 : 1);
    parts.push(`<circle class="mi m0" cx="${f1(X(x))}" cy="${f1(Y(y))}" r=".9" stroke-width=".4"/><path class="mi" d="M${f1(X(x) + (mx ? -2 : 2))} ${f1(Y(y))}h${f1(len)}" stroke-width=".45" stroke-opacity=".5"/>`);
    i++;
  }

  // The passage: a dotted course out of the port, a cross stroke per unit, a ship at the end.
  if (sailed > 0) {
    const cut = (from: number, to: number) => {
      let d = 'M' + P(...at(from)[0]);
      for (let i = 0; i < line.length; i++) if (along[i] > from && along[i] < to) d += 'L' + P(line[i][0], line[i][1]);
      return d + 'L' + P(...at(to)[0]);
    };
    if (meta.live) parts.push(`<path class="mr" d="${cut(sailed, total)}" stroke-width=".7" stroke-dasharray=".1 3.2" stroke-linecap="round" stroke-opacity=".55"/>`);
    parts.push(`<path class="mr" d="${cut(0, sailed)}" stroke-width=".95" stroke-dasharray=".1 2.3" stroke-linecap="round"/>`);
    if (scaled && step > 2.4) {
      let ticks = '';
      for (let k = 1; k * step < sailed - 2.5; k++) {
        const [p, dir] = at(k * step);
        ticks += `M${P(p[0] - dir[1] * 2, p[1] + dir[0] * 2)}L${P(p[0] + dir[1] * 2, p[1] - dir[0] * 2)}`;
      }
      if (ticks) parts.push(`<path class="mi" d="${ticks}" stroke-width=".55"/>`);
    }
    const [end, dir] = at(sailed);
    const west = (mx ? -dir[0] : dir[0]) < 0;
    parts.push(
      `<g transform="translate(${P(end[0], end[1])})${west ? ' scale(-1 1)' : ''}">` +
        `<path class="mf mh" stroke-width="1.1" stroke-linejoin="round" paint-order="stroke" d="M-3.4.5H3.6L2.3 2.6H-2.4ZM.2-4.2C2.4-3 3.2-1.4 3.1-.2H.2ZM-.5-3.3V-.2H-2.9C-2.6-1.6-1.8-2.7-.5-3.3Z"/></g>`
    );
  }
  parts.push(`<circle class="mr" cx="${f1(X(port[0]))}" cy="${f1(Y(port[1]))}" r="3.2" stroke-width=".45"/><circle class="mo" cx="${f1(X(port[0]))}" cy="${f1(Y(port[1]))}" r="1.5" stroke-width="0"/>`);

  // Neatline: two rules with degree ticks between them.
  let ticks = '';
  for (let x = 20; x < W; x += 24) ticks += `M${x} 2.5v2.5M${x} ${H - 5}v2.5`;
  for (let y = 22; y < H; y += 22) ticks += `M2.5 ${y}h2.5M${W - 5} ${y}h2.5`;
  parts.push(`<path class="m0" fill-rule="evenodd" d="M0 0H${W}V${H}H0ZM5 5V${H - 5}H${W - 5}V5Z"/>`);
  parts.push(`<rect class="mi" x="2.5" y="2.5" width="${W - 5}" height="${H - 5}" fill="none" stroke-width=".9"/><rect class="mi" x="5" y="5" width="${W - 10}" height="${H - 10}" fill="none" stroke-width=".35"/><path class="mi" d="${ticks}" stroke-width=".4"/>`);

  // The publisher's stamp: the channel's mark as lozenges in a ring, in red ink, a little askew.
  if (seal) {
    const [sx, sy] = seal;
    const cr = seeded(hash(meta.channel + '#stamp'));
    const frame = Math.floor(cr() * 3), tilt = (cr() - 0.5) * 22;
    const ring = (rad: number, sw: number) =>
      frame === 0
        ? `<circle r="${rad}" stroke-width="${sw}"/>`
        : `<path d="${Array.from({ length: frame === 1 ? 8 : 4 }, (_, i) => {
            const n = frame === 1 ? 8 : 4, t = ((i + (frame === 1 ? 0.5 : 0)) / n) * Math.PI * 2, q = rad * (frame === 1 ? 1.04 : 1.24);
            return (i ? 'L' : 'M') + f1(Math.cos(t) * q) + ' ' + f1(Math.sin(t) * q);
          }).join('')}Z" stroke-width="${sw}"/>`;
    let loz = '';
    const pitch = frame === 2 ? 1.75 : 2.15, half = pitch / 2;
    for (const [cx, cy] of cells) {
      const x = (cx - 2) * pitch, y = (cy - 2) * pitch;
      loz += `M${f1(x)} ${f1(y - half)}L${f1(x + half)} ${f1(y)}L${f1(x)} ${f1(y + half)}L${f1(x - half)} ${f1(y)}Z`;
    }
    parts.push(`<g class="mseal" transform="translate(${sx} ${sy}) rotate(${f1(tilt)})" fill="none">${ring(8.6, 0.55)}${ring(7.5, 0.25)}<path class="mseal-in" d="${loz}" stroke="none"/></g>`);
  }

  // The cartouche: the key word in spaced capitals, the opening words as a note, and the scale.
  const bx = mx ? W - CX - CW : CX, by = fy ? H - CY - ch : CY, mid = bx + CW / 2;
  const t = title.trim().replace(/\s+/g, ' ');
  const sheet = `Sheet ${1 + (hash(id) % 96)}`;
  const name = clip((keyword(t) || sheet).toUpperCase(), 14);
  const size = [...name].length <= 8 ? 5.8 : [...name].length <= 11 ? 5 : 4.4;
  // Spacing the letters breaks scripts that join them. Those have no capitals, which is how they are told apart here.
  const gap = name.toLowerCase() === name.toUpperCase() ? 0 : size * 0.14;
  const wide = ems(name, 0.7) * size + [...name].length * gap;
  // The note is the opening of the title. When the title opens with the key word itself, the note goes on from there.
  const kw = keyword(t);
  const after = kw && t.slice(0, kw.length).toLowerCase() === kw ? t.slice(kw.length).replace(/^[^\p{L}\p{N}]+/u, '') : '';
  const head = clip(after || t, 28);
  const note = t && head.toUpperCase() !== name ? head : kw ? sheet : 'Passage chart';
  const noteW = ems(note, 0.43) * 4.2;
  const fit = (w: number) => (w > CW - 6 ? ` textLength="${CW - 6}" lengthAdjust="spacingAndGlyphs"` : '');
  let cart =
    `<rect class="mc mi" x="${bx}" y="${by}" width="${CW}" height="${ch}" stroke-width=".5"/><rect class="mi" x="${bx + 1.4}" y="${by + 1.4}" width="${CW - 2.8}" height="${f1(ch - 2.8)}" fill="none" stroke-width=".25"/>` +
    `<text class="mt" x="${mid}" y="${f1(by + 8.6)}" text-anchor="middle" font-size="${size}" letter-spacing="${f1(gap)}" font-weight="600"${fit(wide)} ${DISPLAY}>${esc(name)}</text>` +
    `<text class="mt" x="${mid}" y="${f1(by + 14.6)}" text-anchor="middle" font-size="4.2" font-style="italic"${fit(noteW)} ${SERIF}>${esc(note)}</text>`;
  if (scaled) {
    // The bar measures the same units as the cross strokes on the course.
    const half = step > CW - 12;
    const seg = half ? step / 2 : step, n = Math.max(1, Math.min(4, Math.floor((CW - 14) / seg)));
    const boxes = n === 1 ? 2 : n, bw = seg * n, cell = bw / boxes, x0 = mid - bw / 2, y0 = by + 18.4;
    let fill = '';
    for (let i = 0; i < boxes; i += 2) fill += `M${f1(x0 + i * cell)} ${f1(y0)}h${f1(cell)}v1.5h${f1(-cell)}Z`;
    cart += `<path class="mf" d="${fill}"/><rect class="mi" x="${f1(x0)}" y="${f1(y0)}" width="${f1(bw)}" height="1.5" fill="none" stroke-width=".3"/>`;
    const label = unitLabel(Math.round((half ? unit / 2 : unit) * n));
    const lab = (x: number, s: string, anchor = 'middle') => `<text class="mt" x="${f1(x)}" y="${f1(y0 + 5.6)}" text-anchor="${anchor}" font-size="3.6" ${SERIF}>${s}</text>`;
    cart += bw > 15 ? lab(x0, '0') + lab(x0 + bw, label) : lab(mid, label);
  } else if (meta.live) {
    cart += `<path class="mi" d="M${bx + 8} ${f1(by + 19)}h9M${bx + CW - 17} ${f1(by + 19)}h9" stroke-width=".3"/><text class="mt" x="${mid}" y="${f1(by + 20.2)}" text-anchor="middle" font-size="3.8" font-style="italic" ${SERIF}>now under way</text>`;
  }
  parts.push(`<g class="mcart">${cart}</g>`);
  return open('art map', 0) + parts.join('') + `</svg>`;
}
