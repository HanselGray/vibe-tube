import { hash, seeded, esc, f1, W, H, open, wordsOf, keyword, sigil, channelHue, span, type ArtMeta } from './core';

// Office worker mode: every thumbnail is a chart object embedded in a security team's
// findings tracker. The chart is about the video. Its title and its row labels come from
// the video's title, the block of formatted cells in the top left corner is the owning
// channel's mark, and the bullet bar along the bottom measures the length.
const SEV = ['#c00000', '#ed7d31', '#ffc000', '#5b9bd5', '#a5a5a5']; // critical, high, medium, low, info
const SEV_NAMES = ['Critical', 'High', 'Medium', 'Low', 'Info'] as const;
const CALIBRI = `font-family="Calibri,Carlito,'Segoe UI',Arial,sans-serif"`;
const GREEN = '#70ad47', DEEP = '#2e75b6';
const METRICS = ['by severity', 'alerts a day', 'coverage', 'failed logins', 'top rules', 'fix plan', 'open by tag', '7-day trend', 'CVSS scores', 'days to fix'];
// Words too common to label a row with.
const FILLER = new Set('a an and are as at be but by for from has have how i in is it its my of on or our that the this to was we what when why with you your vs ft feat official video full hd 4k'.split(' '));

/** A stable made-up finding for a video: an id and a severity, used by office mode. */
export function findingOf(id: string): { ref: string; level: number; label: (typeof SEV_NAMES)[number] } {
  const h = hash(id + '#finding');
  const level = [0, 1, 1, 2, 2, 2, 3, 3, 4][h % 9];
  return { ref: 'FND-' + String(h % 10000).padStart(4, '0'), level, label: SEV_NAMES[level] };
}

/** How wide a character is set in Calibri, in average lower-case letters. */
function wide(ch: string): number {
  const c = ch.codePointAt(0)!;
  if (c > 0x2e7f) return 2; // CJK, kana, hangul, emoji
  if (c > 0x2ff) return 1.2; // Greek, Cyrillic, Arabic and the rest
  if (ch === 'm' || ch === 'w' || ch === 'M' || ch === 'W') return 1.65;
  if (c >= 65 && c <= 90) return 1.25;
  if ('iljtfrI'.includes(ch)) return 0.6;
  return 1;
}
/** Cuts a label to a width counted in average Latin letters, so a row of w's fits as surely as a row of i's. */
function fit(s: string, max: number): string {
  let total = 0;
  for (const ch of s) total += wide(ch);
  if (total <= max) return s;
  let used = 1, out = ''; // one for the ellipsis
  for (const ch of s) {
    used += wide(ch);
    if (used > max) break;
    out += ch;
  }
  return out + '…';
}
const cap = (s: string) => {
  const [first = '', ...rest] = s;
  return first.toUpperCase() + rest.join('');
};
/** Up to `n` different words of the title that can name a row, in the title's order. */
function labels(title: string, n: number): string[] {
  const out: string[] = [];
  for (const w of wordsOf(title)) {
    if (FILLER.has(w) || out.includes(w) || (w.length < 2 && w.charCodeAt(0) < 0x2e80)) continue;
    out.push(w);
    if (out.length === n) break;
  }
  return out;
}
function runtime(d: number): string {
  if (d < 90) return `${Math.round(d)} s`;
  if (d < 5400) return `${Math.round(d / 60)} min`;
  return `${(d / 3600).toFixed(1)} h`;
}

export function chart(id: string, title: string, meta: ArtMeta): string {
  const r = seeded(hash(id));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const kind = Math.floor(r() * METRICS.length);
  const len = span(meta.duration);
  const measured = meta.live || len > 0;
  const parts: string[] = [`<rect class="c0" width="${W}" height="${H}"/>`];
  const text = (x: number, y: number, s: string, size: number, more = '') =>
    `<text class="c3" x="${f1(x)}" y="${f1(y)}" font-size="${size}" ${CALIBRI} ${more}>${esc(s)}</text>`;

  // Plot area. The bottom band belongs to the length bar when the length is known.
  const x0 = 8, x1 = W - 8, y0 = 21, y1 = measured ? 70 : 80;
  const pw = x1 - x0, ph = y1 - y0;
  const axes = () => {
    for (let i = 0; i <= 3; i++) parts.push(`<path class="c1" d="M${x0} ${f1(y0 + (ph * i) / 3)}H${x1}" stroke-width="${i === 3 ? 0.9 : 0.4}"/>`);
  };
  const walk = (n: number, lo = 0.2, hi = 0.95) => {
    let v = rr(0.35, 0.7);
    const drift = rr(-0.04, 0.08);
    return Array.from({ length: n }, () => (v = Math.max(lo, Math.min(hi, v + drift + rr(-0.18, 0.18)))));
  };
  const line = (vals: number[], ax = x0, aw = pw, ay = y1, ah = ph) => vals.map((v, i) => `${i ? 'L' : 'M'}${f1(ax + (aw * i) / (vals.length - 1))} ${f1(ay - v * ah)}`).join(' ');
  // Row labels: the title's own words, or grey bars when it has none.
  const names = labels(title, 5);
  const rowName = (i: number, x: number, y: number, max: number, more = '') =>
    names[i] ? text(x, y, fit(cap(names[i]), max), 6.3, more) : `<rect class="c2" x="${f1(x)}" y="${f1(y - 3.4)}" width="${f1(12 + ((i * 7) % 11))}" height="2.6" rx="1.3"/>`;
  // A longer video is a longer series.
  const points = (lo: number, hi: number) => Math.round(lo + (hi - lo) * (len || 0.45));

  switch (kind) {
    case 0: { // severity donut with the total in the middle and a legend
      const cx = 50, cy = y0 + ph / 2, R = ph / 2;
      const w = [rr(0.2, 0.8), rr(0.8, 2), rr(1.5, 3), rr(1, 3)], sum = w.reduce((p, q) => p + q, 0);
      let t = -Math.PI / 2;
      w.forEach((v, i) => {
        const t2 = t + (v / sum) * Math.PI * 2;
        parts.push(`<path class="cs" d="M${cx} ${f1(cy)} L${f1(cx + R * Math.cos(t))} ${f1(cy + R * Math.sin(t))} A${f1(R)} ${f1(R)} 0 ${t2 - t > Math.PI ? 1 : 0} 1 ${f1(cx + R * Math.cos(t2))} ${f1(cy + R * Math.sin(t2))}Z" fill="${SEV[i]}" stroke-width=".8"/>`);
        parts.push(`<rect x="100" y="${f1(y0 + 3 + i * 11)}" width="5" height="5" fill="${SEV[i]}"/>` + text(109, y0 + 8 + i * 11, SEV_NAMES[i], 6.3));
        t = t2;
      });
      parts.push(`<circle class="c0" cx="${cx}" cy="${f1(cy)}" r="${f1(R * 0.58)}"/>` + text(cx, cy + 3.4, String(Math.round(rr(18, 240))), 10, 'text-anchor="middle" font-weight="700"'));
      break;
    }
    case 1: { // alerts per day, the critical share stacked on top
      axes();
      const n = points(5, 14), slot = pw / n, vals = walk(n, 0.3, 0.92);
      vals.forEach((v, i) => {
        const x = x0 + slot * i + slot * 0.2, bw = slot * 0.6, crit = v * rr(0.08, 0.3);
        parts.push(`<rect x="${f1(x)}" y="${f1(y1 - v * ph)}" width="${f1(bw)}" height="${f1(v * ph)}" fill="${SEV[3]}"/>`);
        parts.push(`<rect x="${f1(x)}" y="${f1(y1 - v * ph)}" width="${f1(bw)}" height="${f1(crit * ph)}" fill="${SEV[0]}"/>`);
      });
      break;
    }
    case 2: { // technique heat map: one row per word of the title
      const rows = Math.max(3, Math.min(4, names.length)), cols = points(6, 11);
      const lx = names.length ? 46 : x0, cw = (x1 - lx) / cols, ch = ph / rows;
      for (let j = 0; j < rows; j++) {
        if (names.length) parts.push(rowName(j, x0, y0 + ch * j + ch / 2 + 2, 11));
        for (let i = 0; i < cols; i++) {
          const v = r();
          const fill = v < 0.3 ? '' : v < 0.55 ? '#f8cbad' : v < 0.8 ? '#f4914e' : '#c00000';
          parts.push(`<rect ${fill ? `fill="${fill}"` : 'class="c4"'} x="${f1(lx + i * cw + 0.5)}" y="${f1(y0 + j * ch + 0.5)}" width="${f1(cw - 1)}" height="${f1(ch - 1)}"/>`);
        }
      }
      break;
    }
    case 3: { // one series against a red alert threshold
      axes();
      const n = points(8, 22), vals = walk(n, 0.1, 0.95), th = rr(0.6, 0.8);
      parts.push(`<path d="${line(vals)}" fill="none" stroke="${SEV[3]}" stroke-width="1.6" stroke-linejoin="round"/>`);
      vals.forEach((v, i) => v > th && parts.push(`<circle cx="${f1(x0 + (pw * i) / (n - 1))}" cy="${f1(y1 - v * ph)}" r="2" fill="${SEV[0]}"/>`));
      parts.push(`<path d="M${x0} ${f1(y1 - th * ph)}H${x1}" stroke="${SEV[0]}" stroke-width=".9" stroke-dasharray="3 2"/>`);
      break;
    }
    case 4: { // ranked bars, one rule per word of the title
      const n = Math.max(3, Math.min(5, names.length)), slot = ph / n, bx = 46;
      const vals = walk(n).sort((p, q) => q - p);
      parts.push(`<path class="c1" d="M${bx} ${y0}V${y1}" stroke-width=".9"/>`);
      vals.forEach((v, i) => {
        parts.push(rowName(i, names[i] ? bx - 3 : bx - 26, y0 + slot * i + slot / 2 + 2, 11, 'text-anchor="end"'));
        parts.push(`<rect x="${bx}" y="${f1(y0 + slot * i + slot * 0.2)}" width="${f1(v * (x1 - bx))}" height="${f1(slot * 0.6)}" fill="${i === 0 ? SEV[1] : SEV[3]}"/>`);
      });
      break;
    }
    case 5: { // a plan: one task per word, as long as the video is long, with today marked
      const n = Math.max(3, Math.min(4, names.length)), slot = ph / n, bx = 46, tw = (x1 - bx) * (0.3 + 0.7 * (len || 0.6));
      for (let i = 0; i <= 6; i++) parts.push(`<path class="c1" d="M${f1(bx + ((x1 - bx) * i) / 6)} ${y0}V${y1}" stroke-width="${i ? 0.4 : 0.9}"/>`);
      const cuts = Array.from({ length: n - 1 }, () => rr(0.12, 0.88)).sort((p, q) => p - q);
      const today = rr(0.35, 0.8);
      for (let i = 0; i < n; i++) {
        const from = i ? cuts[i - 1] - rr(0.02, 0.1) : 0, to = i < n - 1 ? cuts[i] + rr(0, 0.08) : 1;
        const y = y0 + slot * i + slot * 0.24, h = slot * 0.52;
        parts.push(rowName(i, x0, y0 + slot * i + slot / 2 + 2, 11));
        parts.push(`<rect class="c4" x="${f1(bx + from * tw)}" y="${f1(y)}" width="${f1((to - from) * tw)}" height="${f1(h)}"/>`);
        if (from < today) parts.push(`<rect x="${f1(bx + from * tw)}" y="${f1(y)}" width="${f1((Math.min(to, today) - from) * tw)}" height="${f1(h)}" fill="${to <= today ? GREEN : SEV[3]}"/>`);
      }
      parts.push(`<path d="M${f1(bx + today * tw)} ${y0 - 1}V${y1}" stroke="${SEV[0]}" stroke-width=".9" stroke-dasharray="3 2"/>`);
      break;
    }
    case 6: { // a pivot table: one row per word, counts, a data bar and a total
      const n = Math.max(3, Math.min(4, names.length)), rh = ph / (n + 2), cx = [x0, 62, 90, 118, x1];
      parts.push(`<rect x="${x0}" y="${y0}" width="${pw}" height="${f1(rh)}" fill="#107c41"/>`);
      ['Tag', 'Open', 'Closed', 'Share'].forEach((h, i) => parts.push(`<text fill="#fff" x="${cx[i] + 2.5}" y="${f1(y0 + rh / 2 + 2)}" font-size="6.3" font-weight="700" ${CALIBRI}>${h}</text>`));
      let a = 0, b = 0;
      for (let j = 0; j < n; j++) {
        const y = y0 + rh * (j + 1), opened = Math.round(rr(1, 40)), closed = Math.round(rr(3, 90));
        a += opened; b += closed;
        if (j % 2) parts.push(`<rect class="c4" x="${x0}" y="${f1(y)}" width="${pw}" height="${f1(rh)}"/>`);
        parts.push(rowName(j, x0 + 2.5, y + rh / 2 + 2, 15));
        parts.push(text(cx[2] - 3, y + rh / 2 + 2, String(opened), 6.3, 'text-anchor="end"') + text(cx[3] - 3, y + rh / 2 + 2, String(closed), 6.3, 'text-anchor="end"'));
        parts.push(`<rect x="${cx[3] + 2}" y="${f1(y + rh * 0.22)}" width="${f1((closed / (opened + closed)) * (x1 - cx[3] - 4))}" height="${f1(rh * 0.56)}" fill="${GREEN}" fill-opacity=".75"/>`);
      }
      const ty = y0 + rh * (n + 1);
      parts.push(`<path class="c1" d="M${x0} ${f1(ty)}H${x1}" stroke-width=".9"/>`);
      parts.push(text(x0 + 2.5, ty + rh / 2 + 2, 'Total', 6.3, 'font-weight="700"') + text(cx[2] - 3, ty + rh / 2 + 2, String(a), 6.3, 'text-anchor="end" font-weight="700"') + text(cx[3] - 3, ty + rh / 2 + 2, String(b), 6.3, 'text-anchor="end" font-weight="700"'));
      for (let i = 1; i < 4; i++) parts.push(`<path class="c1" d="M${cx[i]} ${f1(y0 + rh)}V${f1(ty + rh)}" stroke-width=".4"/>`);
      break;
    }
    case 7: { // a row of sparkline cells per word, with the direction of the week
      const n = Math.max(3, Math.min(4, names.length)), rh = ph / n, sx = 50, sw = 66;
      for (let j = 0; j < n; j++) {
        const y = y0 + rh * j, vals = walk(points(7, 16), 0.1, 0.9), up = vals[vals.length - 1] > vals[0];
        parts.push(`<path class="c1" d="M${x0} ${f1(y + rh)}H${x1}" stroke-width=".4"/>`);
        parts.push(rowName(j, x0, y + rh / 2 + 2, 12));
        parts.push(`<path d="${line(vals, sx, sw, y + rh - 2, rh - 4)}" fill="none" stroke="${DEEP}" stroke-width="1.1" stroke-linejoin="round"/>`);
        parts.push(`<circle cx="${sx + sw}" cy="${f1(y + rh - 2 - vals[vals.length - 1] * (rh - 4))}" r="1.5" fill="${up ? SEV[0] : GREEN}"/>`);
        const ax = 128, ay = y + rh / 2;
        parts.push(`<path d="M${ax} ${f1(ay + (up ? 2.4 : -2.4))}h6l-3 ${up ? -4.8 : 4.8}z" fill="${up ? SEV[0] : GREEN}"/>`);
        parts.push(text(x1, ay + 2, `${up ? '+' : '-'}${Math.round(rr(2, 60))}%`, 6.3, 'text-anchor="end"'));
      }
      break;
    }
    case 8: { // score histogram, coloured by severity band
      axes();
      const n = 10, slot = pw / n, peak = rr(4, 8);
      for (let i = 0; i < n; i++) {
        const v = Math.max(0.06, Math.exp(-((i - peak) ** 2) / 7) * rr(0.7, 0.95));
        parts.push(`<rect x="${f1(x0 + slot * i + 1)}" y="${f1(y1 - v * ph)}" width="${f1(slot - 2)}" height="${f1(v * ph)}" fill="${i >= 9 ? SEV[0] : i >= 7 ? SEV[1] : i >= 4 ? SEV[2] : SEV[3]}"/>`);
      }
      break;
    }
    default: { // remediation time falling towards a target line
      axes();
      const vals = walk(points(7, 18)).sort((p, q) => q - p).map((v, i) => Math.max(0.12, v - i * 0.02 + rr(-0.05, 0.05)));
      parts.push(`<path d="${line(vals)} L${x1} ${y1} L${x0} ${y1}Z" fill="${SEV[3]}" fill-opacity=".35"/>`);
      parts.push(`<path d="${line(vals)}" fill="none" stroke="${DEEP}" stroke-width="1.4"/>`);
      parts.push(`<path d="M${x0} ${f1(y1 - 0.3 * ph)}H${x1}" stroke="${GREEN}" stroke-width=".9" stroke-dasharray="3 2"/>`);
    }
  }

  // The owner: the channel's mark as a block of formatted cells. The stylesheet colours them from the channel's hue (--h).
  const cells = sigil(meta.channel);
  if (cells.length) {
    const on = new Set(cells.map(([x, y]) => y * 5 + x));
    for (let i = 0; i < 25; i++)
      parts.push(`<rect class="${on.has(i) ? 'cm' : 'c4'}" x="${f1(6 + (i % 5) * 2.4)}" y="${f1(3.6 + Math.floor(i / 5) * 2.4)}" width="2.1" height="2.1"/>`);
  }
  // The chart title: the title's own word, then what is measured.
  // Cut to what fits beside the severity tag in the top right corner.
  const subject = fit(cap(keyword(title)), 26 - METRICS[kind].length);
  parts.push(text(cells.length ? 21.5 : 6, 12.4, subject ? `${subject}: ${METRICS[kind]}` : cap(METRICS[kind]), 7.2));

  // The length, as a bullet bar under the plot: three bands for short, medium and long.
  if (measured) {
    const bx = 38, bw = 74, by = 78.4;
    parts.push(text(x0, by + 5, meta.live ? 'Live' : runtime(meta.duration!), 6.6, 'font-weight="700"'));
    parts.push(`<rect class="c4" x="${bx}" y="${by}" width="${bw}" height="5.4"/><rect class="c5" x="${bx}" y="${by}" width="${f1(bw * 0.66)}" height="5.4"/><rect class="c6" x="${bx}" y="${by}" width="${f1(bw * 0.33)}" height="5.4"/>`);
    if (meta.live) parts.push(`<path d="M${bx} ${by + 2.7}H${bx + bw - 4}" stroke="${SEV[0]}" stroke-width="2.4" stroke-dasharray="4 2"/><path d="M${bx + bw - 4.5} ${by - 0.4}l5 3.1l-5 3.1z" fill="${SEV[0]}"/>`);
    else parts.push(`<rect class="c3" x="${bx}" y="${by + 1.3}" width="${f1(bw * len)}" height="2.8"/><rect class="c3" x="${f1(bx + bw * len - 0.7)}" y="${by - 1}" width="1.4" height="7.4"/>`);
  }
  return open('art chart', Math.max(0, channelHue(meta.channel))) + parts.join('') + `</svg>`;
}
