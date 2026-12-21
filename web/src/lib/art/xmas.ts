import { hash, seeded, esc, f1, W, H, open, wordsOf, keyword, sigil, span, type ArtMeta } from './core';

// Christmas: each thumbnail is a small holiday card cut in lino and pulled in three inks
// on one of four papers (classes v0 to v3, colours in styles/skins/xmas.css).
// The card is about the video:
//   - the subject, a word from the title, is cut out of a ribbon or a gift tag, so the
//     letters are bare paper as on a real block;
//   - the channel's mark is the printer's chop, the small seal a printmaker stamps in the
//     corner of every pull, so all cards of one channel carry the same seal;
//   - the length is the thing the picture counts: how much of the advent candle is left,
//     tiers on the fir, baubles on the garland, parcels in the pile, firs in the wood,
//     diamonds in the knitted band. Longer video, more of it.
// Nothing under the duration chip (bottom right) has to be read.

type Cells = [number, number][];
// Knitted when the channel is unknown: a plain snow crystal.
const PLAIN: Cells = [[2, 0], [1, 1], [3, 1], [0, 2], [2, 2], [4, 2], [1, 3], [3, 3], [2, 4]];
const MAX_LETTERS = 11;

// Long words that say nothing about a video. The shared keyword picks the longest word, so these win too often.
const DULL = new Set('through about after before under between without because every their there these those which while where would could should official video videos full episode remaster remastered lyrics lyric audio music'.split(' '));
const count = (w: string) => Array.from(w).length;

/** The word to letter: the title's keyword, unless it is a dull one or too long to fit, then the best of the rest. */
function subject(title: string): string {
  let w = keyword(title);
  if (DULL.has(w) || count(w) > MAX_LETTERS) {
    let best = '';
    for (const x of wordsOf(title)) if (!DULL.has(x) && count(x) <= MAX_LETTERS && count(x) >= 3 && count(x) > count(best)) best = x;
    w = best || Array.from(w).slice(0, MAX_LETTERS).join('');
  }
  return w.toUpperCase();
}

// Rough advance widths in em for display capitals, so a carrier can be sized to its word
// without measuring. For the scripts the estimate is good for (Latin, Greek, Cyrillic, CJK)
// `textLength` then pins the real text to that width in any font. Joined scripts such as
// Arabic are left to set themselves: stretching them breaks the joins.
function emOf(ch: string): number {
  const c = ch.codePointAt(0) ?? 0;
  if (c >= 0x2e80) return 1.04; // CJK, kana, hangul
  if (c >= 0x530) return 0.62;
  if ('IJ1'.includes(ch)) return 0.46;
  if ('MW'.includes(ch)) return 1;
  if (c >= 48 && c <= 57) return 0.64;
  return 0.76;
}
interface Fit { size: number; width: number; pin: boolean }
function fit(word: string, maxW: number, maxSize: number): Fit {
  let em = 0, pin = true, tall = false;
  for (const ch of word) {
    const c = ch.codePointAt(0) ?? 0;
    if (c >= 0x530 && c < 0x2e80) pin = false;
    else if (c >= 0x2e80) tall = true;
    em += emOf(ch);
  }
  // CJK fills its whole box, where capitals stop at cap height: set it smaller so it clears the cut rules.
  const size = Math.min(tall ? maxSize * 0.78 : maxSize, maxW / Math.max(em, 0.5));
  return { size, width: em * size, pin };
}
const letters = (word: string, cx: number, cy: number, f: Fit) =>
  `<text class="p0 xl" x="${f1(cx)}" y="${f1(cy + f.size * 0.36)}" font-size="${f1(f.size)}" text-anchor="middle"${f.pin ? ` textLength="${f1(f.width)}" lengthAdjust="spacingAndGlyphs"` : ''}>${esc(word)}</text>`;

/** A four-point star. With `rays` it is lit: the video is live. */
function star(x: number, y: number, s: number, cls = 'p2', rays = false): string {
  let out = `<path class="${cls}" d="M${f1(x)} ${f1(y - s)}l${f1(s * 0.26)} ${f1(s * 0.74)}L${f1(x + s)} ${f1(y)}l${f1(-s * 0.74)} ${f1(s * 0.26)}L${f1(x)} ${f1(y + s)}l${f1(-s * 0.26)} ${f1(-s * 0.74)}L${f1(x - s)} ${f1(y)}l${f1(s * 0.74)} ${f1(-s * 0.26)}z"/>`;
  if (rays) {
    let d = '';
    for (let k = 0; k < 8; k++) {
      const a = (k * Math.PI) / 4 + Math.PI / 8, c = Math.cos(a), n = Math.sin(a);
      d += `M${f1(x + c * s * 1.25)} ${f1(y + n * s * 1.25)}L${f1(x + c * s * 1.9)} ${f1(y + n * s * 1.9)}`;
    }
    out += `<path class="s2 ray" d="${d}"/>`;
  }
  return out;
}

/** Three small stars where the word would be, for a video without a title. */
const blank = (cx: number, cy: number) => star(cx - 11, cy, 2.6, 'p0') + star(cx, cy, 3.4, 'p0') + star(cx + 11, cy, 2.6, 'p0');

/** A ribbon banner with forked tails. The word is cut out of it. */
function ribbon(word: string, cx: number, cy: number, maxW: number, rot: number): string {
  const f = fit(word, maxW - 14, 12.5), bw = word ? Math.max(42, f.width + 14) : 46, h = 15;
  const x0 = cx - bw / 2, x1 = cx + bw / 2, t = cy - h / 2;
  return `<g transform="rotate(${f1(rot)} ${f1(cx)} ${f1(cy)})">` +
    `<path class="p3" d="M${f1(x0 + 5)} ${f1(t + 4)}H${f1(x0 - 9)}l4.500 ${h / 2}l-4.500 ${h / 2}H${f1(x0 + 5)}zM${f1(x1 - 5)} ${f1(t + 4)}H${f1(x1 + 9)}l-4.500 ${h / 2}l4.500 ${h / 2}H${f1(x1 - 5)}z"/>` +
    `<rect class="p1" x="${f1(x0)}" y="${f1(t)}" width="${f1(bw)}" height="${h}"/>` +
    `<path class="cut" d="M${f1(x0 + 2)} ${f1(t + 1.8)}H${f1(x1 - 2)}M${f1(x0 + 2)} ${f1(t + h - 1.8)}H${f1(x1 - 2)}"/>` +
    (word ? letters(word, cx, cy, f) : blank(cx, cy)) + `</g>`;
}

/** A gift tag hung by its top edge on a string from the frame. */
function hungTag(word: string, cx: number, top: number, maxW: number, rot: number): string {
  const f = fit(word, maxW - 12, 12.5), w = word ? Math.max(40, f.width + 12) : 44, h = 27;
  const x0 = cx - w / 2, x1 = cx + w / 2, hy = top + 5.5;
  return `<path class="s2 thin" d="M${f1(cx)} 4.500V${f1(hy)}"/>` +
    `<g transform="rotate(${f1(rot)} ${f1(cx)} ${f1(hy)})">` +
    `<path class="p1" d="M${f1(x0)} ${f1(top + 8)}L${f1(x0 + 8)} ${f1(top)}H${f1(x1 - 8)}L${f1(x1)} ${f1(top + 8)}V${f1(top + h)}H${f1(x0)}z"/>` +
    `<path class="cut" d="M${f1(x0 + 2)} ${f1(top + 8.8)}L${f1(x0 + 8.8)} ${f1(top + 2)}H${f1(x1 - 8.8)}L${f1(x1 - 2)} ${f1(top + 8.8)}V${f1(top + h - 2)}H${f1(x0 + 2)}z"/>` +
    `<circle class="p0" cx="${f1(cx)}" cy="${f1(hy)}" r="2"/><path class="s3 thin" d="M${f1(cx - 5)} ${f1(hy + 4.500)}q5 -5 10 0"/>` +
    (word ? letters(word, cx, top + 19.2, f) : blank(cx, top + 19.2)) + `</g>`;
}

/** A parcel tag, pointed at the left end, tied by a string to (ax, ay). */
function tiedTag(word: string, x: number, cy: number, maxW: number, rot: number, ax: number, ay: number): string {
  const f = fit(word, maxW - 19, 12.5), w = word ? Math.max(42, f.width + 19) : 48, h = 18;
  const t = cy - h / 2, b = cy + h / 2, x1 = x + w, mid = x + 11 + (w - 15) / 2;
  return `<path class="s2 thin" d="M${f1(x + 6)} ${f1(cy)}Q${f1((x + ax) / 2)} ${f1(Math.max(cy, ay) + 9)} ${f1(ax)} ${f1(ay)}"/>` +
    `<g transform="rotate(${f1(rot)} ${f1(x + 6)} ${f1(cy)})">` +
    `<path class="p1" d="M${f1(x)} ${f1(cy)}L${f1(x + 8)} ${f1(t)}H${f1(x1)}V${f1(b)}H${f1(x + 8)}z"/>` +
    `<path class="cut" d="M${f1(x + 2.600)} ${f1(cy)}L${f1(x + 9)} ${f1(t + 2)}H${f1(x1 - 2)}V${f1(b - 2)}H${f1(x + 9)}z"/>` +
    `<circle class="p0" cx="${f1(x + 6.500)}" cy="${f1(cy)}" r="1.900"/>` +
    (word ? letters(word, mid, cy, f) : blank(mid, cy)) + `</g>`;
}

/** The printer's chop: the channel's mark cut out of a small square seal. */
function chop(cells: Cells, x: number, y: number, rot: number): string {
  if (!cells.length) return '';
  let d = '';
  for (const [cx, cy] of cells) d += `M${f1(2 + cx * 2.4)} ${f1(2 + cy * 2.4)}h2.400v2.400h-2.400z`;
  return `<g transform="translate(${x} ${y}) rotate(${f1(rot)} 8 8)"><rect class="p3 halo" width="16" height="16" rx="2"/><path class="cm" d="${d}"/></g>`;
}

const fir = (x: number, y: number, s: number, cls = 'p1') =>
  `<path class="${cls}" transform="translate(${f1(x)} ${f1(y)}) scale(${f1(s)})" d="M0-15 5-7H2.500L7 1h-14l4.500-8H-5z"/>`;

export function xmas(id: string, title: string, meta: ArtMeta): string {
  const r = seeded(hash(id + '#card'));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const paper = Math.floor(r() * 4), kind = Math.floor(r() * 6);
  const word = subject(title), mark = sigil(meta.channel);
  // 0 when the length is unknown; a live video counts as the longest.
  const len = meta.live ? 1 : span(meta.duration);
  const steps = (most: number, unknown: number) => (len ? 1 + Math.round(len * (most - 1)) : unknown);
  const tilt = rr(-4, 4);
  const parts: string[] = [`<rect class="p0" width="${W}" height="${H}"/>`];
  let seal = true;

  switch (kind) {
    case 0: { // a fir: one tier per step of the length
      const n = steps(5, 3), tall = len ? 24 + len * 32 : 40, tier = tall / (1 + (n - 1) * 0.62), cx = 50, base = 73;
      let d = '', dots = '';
      for (let i = 0; i < n; i++) {
        const top = base - tall + i * tier * 0.62, hw = (0.44 + 0.2 * i) * tier;
        d += `M${cx} ${f1(top)}L${f1(cx + hw)} ${f1(top + tier)}H${f1(cx - hw)}z`;
        const side = i % 2 ? 1 : -1;
        dots += `<circle class="${i % 2 ? 'p2' : 'p3'}" cx="${f1(cx + side * hw * 0.42)}" cy="${f1(top + tier * 0.8)}" r="1.700"/>`;
      }
      parts.push(`<rect class="p3" x="${cx - 2.5}" y="${base - 0.5}" width="5" height="6"/><path class="p1" d="${d}"/>${dots}`,
        `<path class="p1" d="M${cx - 24} 80.500q24 -7 48 0z"/>`, star(cx, base - tall - 4, 4.6, 'p2', meta.live),
        ribbon(word, 112, 40, 76, tilt), star(rr(84, 100), rr(15, 21), 2.4), star(rr(126, 142), rr(58, 64), 2));
      break;
    }
    case 1: { // an advent candle: what is left of it is the length
      const tall = len ? 9 + len * 42 : 30, cx = 46, base = 73, top = base - tall;
      let rays = '', ticks = '';
      for (let k = 0; k < 9; k++) {
        const a = Math.PI * (1 + (k + 0.5) / 9), c = Math.cos(a), n = Math.sin(a), far = meta.live ? 19 : 15;
        rays += `M${f1(cx + c * 10)} ${f1(top - 7 + n * 10)}L${f1(cx + c * far)} ${f1(top - 7 + n * far)}`;
      }
      for (let y = top + 6; y < base - 3; y += 6) ticks += `M${cx - 6.5} ${f1(y)}h${y % 12 < 6 ? 5 : 3.2}`;
      parts.push(`<ellipse class="p3" cx="${cx}" cy="${base + 2}" rx="18" ry="4.200"/><path class="s3" d="M${cx + 17} ${base + 1}q7 -2 5 -7"/>`,
        `<rect class="p1" x="${cx - 6.5}" y="${f1(top)}" width="13" height="${f1(tall)}" rx="1.200"/>`,
        `<path class="p1" d="M${cx + 6.5} ${f1(top + 1)}v${f1(Math.min(9, tall * 0.5))}q2.200 2.600 2.200 -1v-${f1(Math.min(4, tall * 0.3))}z"/>`,
        `<path class="cut wide" d="${ticks}"/><path class="s3 thin" d="M${cx} ${f1(top)}v-3"/>`,
        `<path class="p2" d="M${cx} ${f1(top - 14)}c4.500 5.500 4.500 9.500 0 12c-4.500 -2.500 -4.500 -6.500 0 -12z"/><path class="s2 ray" d="${rays}"/>`,
        hungTag(word, 112, 24, 74, tilt * 0.8), star(rr(84, 92), rr(62, 70), 2.2), star(rr(20, 26), rr(18, 30), 2.2));
      break;
    }
    case 2: { // a pine garland: one bauble per step of the length
      const n = steps(7, 0), at = (t: number): [number, number] => [4.5 + 151 * t, 11 + 4 * 17 * t * (1 - t)];
      let needles = '', hung = '';
      for (let k = 1; k < 30; k++) {
        const [x, y] = at(k / 30), long = k % 2 ? 3.4 : 2.2;
        needles += `M${f1(x)} ${f1(y)}l-1.800 ${long}M${f1(x)} ${f1(y)}l1.800 ${long}`;
      }
      for (let i = 0; i < n; i++) {
        const [x, y] = at((i + 1) / (n + 1)), big = i % 2 === 0;
        hung += `<path class="s2 thin" d="M${f1(x)} ${f1(y)}v4"/><rect class="p2" x="${f1(x - 1.6)}" y="${f1(y + 3.4)}" width="3.200" height="2.400"/>` +
          `<circle class="${big ? 'p1' : 'p3'}" cx="${f1(x)}" cy="${f1(y + 11)}" r="${big ? 5.6 : 4.8}"/>` +
          `<path class="cut wide" d="M${f1(x - (big ? 4.6 : 3.8))} ${f1(y + 10.2)}h${big ? 9.2 : 7.6}"/>`;
      }
      parts.push(`<path class="s1 thin" d="M4.500 11Q80 45 155.500 11"/><path class="s1 thin" d="${needles}"/>${hung}`,
        ribbon(word, 80, 59, 88, tilt * 0.7), star(rr(22, 30), rr(44, 52), 2.4), star(rr(132, 140), rr(42, 50), 2.2, 'p2', meta.live));
      if (!n) parts.push(star(80, 34, 3.4));
      break;
    }
    case 3: { // a pile of parcels: one per step of the length
      const n = steps(4, 2), cx = 48;
      let y = 79, pile = '', topX = cx, topW = 0;
      for (let i = 0; i < n; i++) {
        const w = 42 - i * 8, h = 17 - i * 2, x = cx + (i ? rr(-4, 4) : 0) - w / 2, wrap = i % 2 ? 'p3' : 'p1', band = i % 2 ? 'p1' : 'p3';
        y -= h;
        pile += `<rect class="${wrap}" x="${f1(x)}" y="${f1(y)}" width="${w}" height="${h - 0.8}"/><rect class="${band}" x="${f1(x + w / 2 - 2.2)}" y="${f1(y)}" width="4.400" height="${h - 0.8}"/>` +
          `<path class="cut" d="M${f1(x)} ${f1(y + 4)}h${w}"/>`;
        topX = x + w / 2;
        topW = w;
      }
      parts.push(pile, `<path class="p2" d="M${f1(topX)} ${f1(y)}c-4 -9 -13 -7 -10 -1.500c1.500 2.500 6.500 2.200 10 1.500zM${f1(topX)} ${f1(y)}c4 -9 13 -7 10 -1.500c-1.500 2.500 -6.500 2.200 -10 1.500z"/>`,
        tiedTag(word, 80, 36, 72, tilt, topX + Math.min(3, topW / 4), y - 1), star(rr(92, 126), rr(60, 66), 2.4, 'p2', meta.live), star(rr(16, 24), rr(14, 24), 2.2));
      break;
    }
    case 4: { // a wood under the moon: one fir per step of the length
      const n = steps(6, 3);
      const hill = (base: number, amp: number, freq: number, phase: number, cls: string) => {
        let d = `M0 ${H}`;
        for (let x = 0; x <= W; x += 8) d += `L${x} ${f1(base + amp * Math.sin(x * freq + phase))}`;
        return `<path class="${cls}" d="${d}L${W} ${H}z"/>`;
      };
      let wood = '';
      for (let i = 0; i < n; i++) wood += fir(30 + (i + 0.5) * (86 / n) + rr(-3, 3), 70 + rr(-1, 2), rr(1.05, 1.5));
      parts.push(meta.live ? star(136, 21, 6.5, 'p2', true) : `<circle class="p2" cx="136" cy="21" r="8.500"/><circle class="p0" cx="${f1(139.5 + rr(0, 1.5))}" cy="18.500" r="7"/>`,
        hill(63, 3.5, rr(0.03, 0.05), rr(0, 6), 'p3'), wood, hill(74, 2.5, rr(0.04, 0.06), rr(0, 6), 'p1'),
        ribbon(word, 68, 31, 88, tilt * 0.7), star(rr(14, 22), rr(14, 20), 2.2), star(rr(112, 120), rr(40, 48), 2));
      break;
    }
    default: { // a knitted band: the channel's mark in stitches, one diamond per step of the length
      seal = false;
      const n = steps(7, 0), cells = mark.length ? mark : PLAIN;
      let zig = 'M10.500 17', dots = '', stitch = '', row = '';
      for (let x = 10.5, up = true; x < 148; x += 6.95, up = !up) {
        zig += `l6.950 ${up ? -6 : 6}`;
        if (up && x < 140) dots += `<circle class="p3" cx="${f1(x + 6.95)}" cy="18.200" r="1.300"/>`;
      }
      // Each cell of the mark is one knit stitch: a chevron, so a column of them reads as a wale.
      for (const [cx, cy] of cells) stitch += `M${f1(15 + cx * 6.4)} ${f1(28.5 + cy * 6.4)}l3.200 2.600l3.200 -2.600v3.900l-3.200 2.600l-3.200 -2.600z`;
      for (let i = 0; i < n; i++) row += `M${f1(15 + i * 13)} 68.500l4.500 -4.500l4.500 4.500l-4.500 4.500z`;
      const f = fit(word, 68, 12.5), lw = word ? Math.max(44, f.width + 16) : 48, lx = 60;
      parts.push(`<path class="s1 thin" d="${zig}"/>${dots}<path class="p1" d="${stitch}"/>`,
        `<path class="s1 thin dash" d="M9 68.500H151"/><path class="p2" d="${row}"/>`,
        `<g transform="rotate(${f1(tilt * 0.5)} ${f1(lx + lw / 2)} 45)"><rect class="p1" x="${lx}" y="35.500" width="${f1(lw)}" height="19"/>` +
        `<path class="s3 thin" d="M${lx + 2.6} 38v3M${lx + 2.6} 43.500v3M${lx + 2.6} 49v3M${f1(lx + lw - 2.6)} 38v3M${f1(lx + lw - 2.6)} 43.500v3M${f1(lx + lw - 2.6)} 49v3"/>` +
        (word ? letters(word, lx + lw / 2, 45, f) : blank(lx + lw / 2, 45)) + `</g>`);
      if (meta.live) parts.push(star(140, 28, 3.6, 'p2', true));
    }
  }
  // Chatter: the stray gouge marks a cutter leaves in the cleared ground.
  let marks = '';
  for (let i = 0; i < 5; i++) {
    const x = rr(12, 146), y = i % 2 ? rr(8.5, 12) : rr(80, 82.5), a = rr(-0.5, 0.5);
    if ((x < 30 && y > 60) || (x > 112 && y > 60)) continue;
    for (let k = 0; k < 3; k++) marks += `M${f1(x + k * 2.2)} ${f1(y)}l${f1(Math.cos(a) * 3.4)} ${f1(Math.sin(a) * 3.4 - 0.6 * k)}`;
  }
  parts.push(`<path class="ch" d="${marks}"/>`, `<rect class="fr" x="4.500" y="4.500" width="${W - 9}" height="${H - 9}" rx="2.500"/>`);
  if (seal) parts.push(chop(mark, 9.5, 64.5, rr(-5, 5)));
  return open(`art xc v${paper}`, 0) + parts.join('') + `</svg>`;
}
