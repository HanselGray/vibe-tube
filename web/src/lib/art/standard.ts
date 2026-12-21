// The standard look's thumbnails: a printed poster in the Swiss manner, the kind a record
// label runs as a series. Two flat inks of one hue on tinted stock. Three things carry
// what the video is:
//   the subject  the title's keyword, set large in a heavy grotesque and cut by the edge
//   the channel  its 5x5 mark in the top left corner, and the hue of the stock: one channel
//                prints all its sleeves on the same paper (Avatar.svelte draws the same mark)
//   the length   a ruled scale along the top edge with a bar up to the running time. The
//                ticks sit at 1, 2, 5, 10, 20 and 30 minutes and 1, 2 and 3 hours.
// styles/cards.css sets the inks (.art.sw), so one markup serves dark and light.
import { hash, seeded, esc, f1, W, H, open, keyword, wordsOf, sigil, span, type ArtMeta } from './core';

const CELL = 2.4, EDGE = 8;                 // the mark's cell, and the margin all round
const HEAD = EDGE + CELL * 5;               // where the header row ends (y = 20)
const TICKS: [number, boolean][] = [[60, true], [120, false], [300, false], [600, true], [1200, false], [1800, false], [3600, true], [7200, false], [10800, true]];

/** The channel's mark as one path of square cells. */
function mark(channel: string): string {
  let d = '';
  for (const [x, y] of sigil(channel)) d += `M${f1(EDGE + x * CELL)} ${f1(EDGE + y * CELL)}h${CELL}v${CELL}h-${CELL}z`;
  return d ? `<path class="k" d="${d}"/>` : '';
}

/** The ruled scale: a hairline with ticks, and a bar one cell high that ends at the video's length. */
function scale(x0: number, meta: ArtMeta): string {
  const x1 = W - EDGE, len = x1 - x0, y = EDGE + CELL * 2;
  let d = `M${x0} ${f1(y)}h${len}v.7h-${len}z`;
  for (const [sec, major] of TICKS) d += `M${f1(x0 + span(sec) * len - 0.35)} ${f1(y)}h.7v${major ? 3.6 : 2}h-.7z`;
  let bar = '';
  if (meta.live) {
    // No end to measure: the bar runs the whole scale in dashes.
    for (let x = x0; x < x1 - 0.1; x += CELL * 2) bar += `M${f1(x)} ${EDGE}h${f1(Math.min(CELL, x1 - x))}v${CELL}h-${f1(Math.min(CELL, x1 - x))}z`;
  } else {
    const s = span(meta.duration);
    if (s > 0) bar = `M${x0} ${EDGE}h${f1(s * len)}v${CELL}h-${f1(s * len)}z`;
  }
  return `<path class="k r" d="${d}"/>` + (bar ? `<path class="k" d="${bar}"/>` : '');
}

/** The keyword, cut to what can show, and its width in ems (wide scripts count one em a letter). */
function subject(title: string): { text: string; ems: number; rtl: boolean } {
  // "Artist - Song (Official Video)" and "Subject | Channel": the part that tells this video
  // from the channel's others is after the dash, before the bar, and outside the brackets.
  const bare = title.replace(/[([{（【][^)\]}）】]*[)\]}）】]?/g, ' ');
  const dash = bare.split(/\s[-\u2013\u2014:]\s|:\s/);
  let word = keyword((dash.length > 1 ? dash.slice(1).join(' ') : bare).split(/\s[|\u2022\u00b7/]\s/)[0]) || keyword(bare) || keyword(title);
  // A title without spaces (Chinese, Japanese, Thai) comes back whole: a few letters are enough.
  const wide = /[\u0e00-\u0eff\u1100-\u11ff\u2e80-\u9fff\uac00-\ud7af\uf900-\ufaff\uff00-\uffef]/.test(word);
  word = Array.from(word).slice(0, wide ? 5 : 12).join('');
  let ems = 0;
  for (const ch of word) ems += wide ? 1 : /[ijlrtf1.]/.test(ch) ? 0.36 : /[mw]/.test(ch) ? 0.86 : 0.58;
  // Hebrew and Arabic are anchored at the right edge and cut by the left one.
  return { text: word, ems, rtl: /[\u0590-\u08ff\ufb1d-\ufdff\ufe70-\ufeff]/.test(word) };
}

export function pattern(id: string, title: string, meta: ArtMeta): string {
  const r = seeded(hash(id + '#sw'));
  const rr = (lo: number, hi: number) => lo + r() * (hi - lo);
  const pick = (n: number) => Math.floor(r() * n);
  const hue = hash(meta.channel || id) % 360;
  const kind = pick(7), flood = r() < 0.34, low = r() < 0.5;
  // The figure is printed in the stock's hue or in a neighbour of it.
  const turn = [0, 0, 28, -28][pick(4)];
  const uid = 'sw' + hash(id + title).toString(36);

  const parts: string[] = [`<rect class="g" width="${W}" height="${H}"/>`];
  const sub = subject(title);
  // Large enough to run off the right edge when the word is long, never so small it reads as a label.
  let size = sub.ems ? Math.max(30, Math.min(58, 176 / sub.ems)) : 0;
  let wx = EDGE - 1.5, wy = low ? H + 1 : H - 9;      // sitting on the bottom edge, or cut by it
  let over = '';                                       // what prints on top of the word

  switch (kind) {
    case 0: { // a disc with a spindle hole, as on a sleeve
      const cx = rr(98, 126), cy = rr(52, 64), R = rr(30, 40);
      parts.push(`<circle class="f" cx="${f1(cx)}" cy="${f1(cy)}" r="${f1(R)}"/><circle class="g" cx="${f1(cx)}" cy="${f1(cy)}" r="${f1(R * 0.09)}"/>`);
      break;
    }
    case 1: { // rings from the corner, each band wider than the last
      const n = 4, g = rr(1.32, 1.5);
      let R = rr(15, 21), w = rr(3, 4.4);
      for (let i = 0; i < n; i++) {
        parts.push(`<circle class="fs" cx="${W}" cy="${H}" r="${f1(R + w / 2)}" stroke-width="${f1(w)}"/>`);
        R += w * 2.1; w *= g;
      }
      break;
    }
    case 2: { // a rank of bars, widths in a progression; the word stands above them
      const n = 6 + pick(3), top = 60, up = r() < 0.5;
      let x = EDGE, w = 2.2;
      const g = Math.pow((W - EDGE * 2) / (w * 2 * n), 1 / (n - 1)) * 1.19;
      let d = '';
      for (let i = 0; i < n && x < W; i++) {
        const h = 8 + (up ? i : n - 1 - i) * ((H - top - 8) / (n - 1));
        d += `M${f1(x)} ${H}v-${f1(h)}h${f1(w)}v${f1(h)}z`;
        x += w * 2; w *= g;
      }
      parts.push(`<path class="f" d="${d}"/>`);
      size = Math.min(size, 40); wy = 55;
      break;
    }
    case 3: { // one diagonal: the sheet cut corner to corner
      const a = rr(40, 84), b = rr(HEAD + 2, 44);
      parts.push(r() < 0.5
        ? `<path class="f" d="M${f1(a)} ${H}L${W} ${f1(b)}V${H}z"/>`
        : `<path class="f" d="M${f1(a)} ${H}L${W} ${f1(b)}v${f1(rr(16, 24))}L${f1(a + rr(34, 50))} ${H}z"/>`);
      break;
    }
    case 4: { // a screen of dots that swells to one side
      const step = 11, x0 = rr(52, 70), grow = r() < 0.5;
      let d = '';
      for (let j = 0, y = HEAD + 9; y < H + 4; y += step, j++)
        for (let i = 0, x = x0 + (j % 2) * step / 2; x < W + 4; x += step, i++) {
          const t = Math.min(1, (x - x0) / (W - x0)), q = f1(0.8 + (grow ? t : 1 - t) * 4.2);
          d += `M${f1(x)} ${f1(y)}m-${q} 0a${q} ${q} 0 1 0 ${f1(+q * 2)} 0a${q} ${q} 0 1 0 -${f1(+q * 2)} 0z`;
        }
      parts.push(`<path class="f" d="${d}"/>`);
      break;
    }
    case 5: { // a band of the key ink across the foot; the word stands half in it and changes colour there
      wy = H - rr(8, 12);
      const y = sub.text ? wy - size * 0.27 : rr(60, 70);
      const band = `<rect class="k" y="${f1(y)}" width="${W}" height="${f1(H - y)}"/>`;
      parts.push(`<rect class="f" x="${f1(rr(70, 110))}" y="${f1(y - rr(16, 30))}" width="${W}" height="${H}"/>`, band);
      if (sub.text) over = `<clipPath id="${uid}">${band}</clipPath>`;
      break;
    }
    default: { // two half discs, one turned over
      const R = rr(21, 27), cx = rr(96, 118), cy = rr(50, 58), dx = R * (r() < 0.5 ? 1 : -1);
      parts.push(`<path class="f" d="M${f1(cx - R)} ${f1(cy)}a${f1(R)} ${f1(R)} 0 0 1 ${f1(R * 2)} 0zM${f1(cx - R + dx)} ${f1(cy)}a${f1(R)} ${f1(R)} 0 0 0 ${f1(R * 2)} 0z"/>`);
    }
  }

  if (sub.text) {
    if (sub.rtl) wx = W - EDGE + 1.5;
    const word = `${sub.rtl ? 'text-anchor="end" ' : ''}x="${f1(wx)}" y="${f1(wy)}" font-size="${f1(size)}">${esc(sub.text)}</text>`;
    parts.push(`<text class="w k" ${word}`);
    if (over) parts.push(over, `<text class="w g" clip-path="url(#${uid})" ${word}`);
  } else if (wordsOf(title).length === 0 && meta.channel) {
    // Nothing to set: the mark stands in for the subject, large.
    let d = '';
    for (const [x, y] of sigil(meta.channel)) d += `M${EDGE + x * 9} ${HEAD + 14 + y * 9}h9v9h-9z`;
    parts.push(`<path class="k" d="${d}"/>`);
  }

  // The header row prints last, over the figure: mark, then the scale.
  const m = mark(meta.channel);
  parts.push(`<g class="hd">`, m, scale(m ? HEAD + CELL * 2 : EDGE, meta), `</g>`);
  // Yellow, green and cyan print lighter than red, blue and violet at the same ink
  // strength. A flooded sheet in those hues gets a heavier flood on light pages (.by
  // in cards.css), or its light word would not stand off the ground.
  const cls = !flood ? 'art sw' : hue >= 20 && hue <= 215 ? 'art sw fl by' : 'art sw fl';
  return open(cls, hue).replace(`--h:${hue}`, `--h:${hue};--f:${(hue + turn + 360) % 360}`) + parts.join('') + `</svg>`;
}
