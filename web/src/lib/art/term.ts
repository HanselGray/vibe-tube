import { hash, seeded, esc, f1, W, H, open, wordsOf, keyword, sigil, span, type ArtMeta } from './core';

// Terminal: each thumbnail is a terminal screen with the output of one program a Linux
// user knows, run on this video. The picture is laid out on a character grid, 38 columns
// by 9 rows, and nothing leaves it. The three things every look draws:
//   subject  the title's keyword is the file, the command's argument or the banner
//   channel  the channel's mark printed in half blocks at the top right, as a shell
//            start-up script prints a small sprite, and as the logo in the system summary.
//            The prompt and the highlights take the channel's colour, one of the terminal's six.
//   length   whatever the program prints for it: a pv or wget bar that fills with the
//            length, a file size in ls and tree, an option in the man page, `time` output
//            under the cow, the ruler in vim.
// The colours are a terminal's sixteen and come from styles/skins/term.css.
const CW = 3.9, RH = 9.3, X0 = 5, Y0 = 10.5, COLS = 38;
// The chips of Thumb.svelte cover the bottom right corner (a large part of it on the small
// cards of a related list), so the last rows use only the first SAFE columns.
const SAFE = 23;
const MONO = `font-family="ui-monospace,'SF Mono','Cascadia Mono',Menlo,Consolas,'Liberation Mono',monospace"`;
const INKS = ['gr', 'cy', 'yl', 'mg', 'bl', 'rd'];
const BLOCKS: Record<string, string> = {
  A: '010101111101101', B: '110101110101110', C: '011100100100011', D: '110101101101110', E: '111100110100111', F: '111100110100100',
  G: '011100101101011', H: '101101111101101', I: '111010010010111', J: '001001001101010', K: '101101110101101', L: '100100100100111',
  M: '101111111101101', N: '110101101101101', O: '010101101101010', P: '110101110100100', Q: '010101101110011', R: '110101110101101',
  S: '011100010001110', T: '111010010010010', U: '101101101101111', V: '101101101101010', W: '101101111111101', X: '101101010101101',
  Y: '101101010010010', Z: '111001010100111', 0: '111101101101111', 1: '010110010010111', 2: '110001010100111', 3: '110001010001110',
  4: '101101111001001', 5: '111100110001110', 6: '011100110101010', 7: '111001010010010', 8: '111101111101111', 9: '111101111001110'
};

// A terminal gives CJK and full-width characters two cells.
const wide = (cp: number) =>
  cp >= 0x1100 && (cp <= 0x115f || (cp >= 0x2e80 && cp <= 0xa4cf) || (cp >= 0xac00 && cp <= 0xd7a3) || (cp >= 0xf900 && cp <= 0xfaff) || (cp >= 0xfe30 && cp <= 0xfe4f) || (cp >= 0xff00 && cp <= 0xff60) || (cp >= 0xffe0 && cp <= 0xffe6) || cp >= 0x1f300);
const cols = (s: string) => {
  let n = 0;
  for (const ch of s) n += wide(ch.codePointAt(0)!) ? 2 : 1;
  return n;
};
/** Cuts `s` to at most `max` cells. */
function clip(s: string, max: number): string {
  let n = 0, out = '';
  for (const ch of s) {
    n += wide(ch.codePointAt(0)!) ? 2 : 1;
    if (n > max) break;
    out += ch;
  }
  return out;
}
const clock = (sec: number) => {
  const s = Math.round(sec), h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), p = (n: number) => String(n).padStart(2, '0');
  return h ? `${h}:${p(m)}:${p(s % 60)}` : `${m}:${p(s % 60)}`;
};
/** A file size for a video of this length, as `ls -h` prints it. */
const sizeOf = (sec: number) => {
  const mb = Math.max(1, sec * 0.4);
  return mb < 1000 ? `${Math.round(mb)}M` : `${(mb / 1024).toFixed(1)}G`;
};
/** The words of the title that a 3x5 block font can print, upper case, accents dropped. */
const plain = (w: string) => w.normalize('NFD').toUpperCase().replace(/[^A-Z0-9]/g, '');

export function term(id: string, title: string, meta: ArtMeta): string {
  const r = seeded(hash(id));
  const words = wordsOf(title);
  const kw = clip(keyword(title) || 'video', 12);
  const others = words.filter((w) => w !== keyword(title));
  const flat = title.replace(/\s+/g, ' ').trim();
  const mark = sigil(meta.channel);
  // The channel's colour when there is a channel, the video's own otherwise.
  const ink = INKS[Math.floor((meta.channel ? seeded(hash(meta.channel + '#ink')) : r)() * INKS.length)];
  const dur = meta.duration && meta.duration > 0 && Number.isFinite(meta.duration) ? meta.duration : 0;
  const len = span(dur);

  const parts: string[] = [`<rect class="b0" width="${W}" height="${H}"/>`];
  const x = (col: number) => X0 + col * CW;
  const top = (row: number) => Y0 - 7.2 + row * RH;
  // Text is set to its width on the grid, so any monospace face lands on the same cells.
  const t = (col: number, row: number, s: string, cls = 'fg', extra = '') => {
    if (s) parts.push(`<text class="${cls}" x="${f1(x(col))}" y="${f1(Y0 + row * RH)}" font-size="6.5" textLength="${f1(cols(s) * CW)}" lengthAdjust="spacingAndGlyphs" xml:space="preserve" ${extra}${MONO}>${esc(s)}</text>`);
    return col + cols(s);
  };
  const bold = 'font-weight="700" ';
  const box = (col: number, row: number, w: number, h = 1, inset = 0.35) => `M${f1(x(col))} ${f1(top(row) + inset)}h${f1(w * CW)}v${f1(h * RH - inset * 2)}h${f1(-w * CW)}z`;
  const fill = (cls: string, d: string) => d && parts.push(`<path class="${cls}" d="${d}"/>`);
  const prompt = (row: number, cmd: string) => (t(0, row, '$', ink, bold), t(2, row, cmd));
  const cursor = (col: number, row: number) => parts.push(`<rect class="fg cur" x="${f1(x(col))}" y="${f1(top(row) + 1)}" width="${CW}" height="7.4"/>`);
  const idle = (row: number) => (t(0, row, '$', ink, bold), cursor(2, row));
  /** A progress bar of `n` cells, as pv and wget draw it: the filled part grows with the length. */
  const bar = (col: number, row: number, n: number) => {
    const on = Math.max(1, Math.round(len * n));
    let full = '', rest = '';
    for (let k = 0; k < n; k++) {
      const cx = x(col + k) + 0.3;
      if (k < on) full += `M${f1(cx)} ${f1(top(row) + 2)}h3.3v5.6h-3.3z`;
      else rest += `M${f1(cx)} ${f1(top(row) + 4.4)}h3.3v0.8h-3.3z`;
    }
    fill(ink, full);
    fill('dm', rest);
  };
  /** The channel's mark in half blocks, five cells by two and a half rows, top right. */
  const sprite = () => fill(ink, mark.map(([cx, cy]) => `M${f1(x(COLS - 5 + cx))} ${f1(top(0) + 0.6 + cy * 4.65)}h${CW}v4.65h${-CW}z`).join(''));

  // The word for the banner: the keyword when the block font can print it, the longest printable word otherwise.
  const bare = !meta.channel && !dur; // a channel banner, a playlist cover, the cover of the sound only mode
  // A longer word does not fit beside the channel's mark, so a shorter one is preferred to a cut one.
  const most = bare ? 9 : 8;
  let big = plain(keyword(title));
  if (big.length < 2 || big.length > most) {
    const fit = words.map(plain).filter((w) => w.length <= most).reduce((a, b) => (b.length > a.length ? b : a), '');
    big = fit.length >= 3 ? fit : big.slice(0, most);
  }
  const all = ['figlet', 'sysinfo', 'ls', 'man', 'cowsay', 'wget', 'vim', 'tree'];
  let kind = meta.live ? 'ping' : bare ? 'figlet' : all[Math.floor(r() * all.length)];
  if (kind === 'sysinfo' && !mark.length) kind = 'wget';
  if (kind === 'wget' && !dur) kind = 'tree';
  if (kind === 'figlet' && big.length < 2 && !bare) kind = 'vim';

  if (kind === 'figlet') {
    // $ figlet word, then the file piped through pv. Without a channel and a length the
    // word sits in the middle, because a channel banner shows only the middle band.
    // The bare picture is also a channel banner, which shows only the middle band and no
    // text, so there the word is set in half blocks, centred, small enough for the band.
    const px = big.length <= 4 ? 2 : 1;
    const cell = (col: number, row: number, w: number) => (bare ? `M${f1(x(col))} ${f1(H / 2 + (row - 2.5) * 4.65)}h${f1(w * CW)}v4.3h${f1(-w * CW)}z` : box(col, 1 + row, w));
    if (big.length >= 2) {
      // figlet prints from the left edge.
      const c0 = bare ? Math.floor((COLS - (big.length * 4 - 1) * px) / 2) : 0;
      let d = '';
      [...big].forEach((ch, n) => [...BLOCKS[ch]].forEach((bit, k) => bit === '1' && (d += cell(c0 + (n * 4 + (k % 3)) * px, Math.floor(k / 3), px))));
      prompt(0, 'figlet ' + big.toLowerCase());
      fill(ink, d);
    } else {
      // No word the block font can print (a title in another script): the video's own mark, large.
      const own = mark.length ? mark : sigil(id);
      prompt(0, clip(kw, 24));
      fill(ink, own.map(([cx, cy]) => cell(14 + cx * 2, cy, 2)).join(''));
    }
    if (bare) t(0, 8, clip(flat, SAFE), 'dm');
    if (dur) {
      prompt(7, `pv ${kw}.mkv`);
      const c = t(0, 8, clock(dur), 'wh', bold);
      t(c + 1, 8, '[', 'dm');
      bar(c + 2, 8, SAFE - c - 3);
      t(SAFE - 1, 8, ']', 'dm');
    } else if (!bare) idle(7);
    if (!bare && big.length >= 2) sprite();
  } else if (kind === 'sysinfo') {
    // A system summary as neofetch prints it: the channel's mark is the logo.
    fill(ink, mark.map(([cx, cy]) => box(cx * 2, 1 + cy, 2)).join(''));
    const c = 12;
    const at = t(c, 0, kw, ink, bold);
    t(t(at, 0, '@'), 0, 'vibetube', ink, bold);
    t(c, 1, '-'.repeat(cols(kw) + 9), 'dm');
    const fact = (row: number, k: string, v: string) => t(t(t(c, row, k, ink, bold), row, ': '), row, clip(v, COLS - c - k.length - 2));
    fact(2, 'title', flat || kw);
    let row = 3;
    if (dur) {
      const e = fact(row++, 'length', clock(dur));
      bar(e + 1, 3, COLS - e - 1);
    }
    fact(row++, 'words', String(words.length));
    fact(row++, 'id', hash(id).toString(16).padStart(8, '0'));
    ['dm', 'rd', 'gr', 'yl', 'bl', 'mg', 'cy', 'fg'].forEach((cls, n) => fill(cls, box(c + n * 1.375, 7, 1.375, 1, 0)));
  } else if (kind === 'ls') {
    // $ ls -lh: the video is the big file, and its size follows its length.
    const dir = clip(words.slice(0, 3).join('_') || 'video', 20);
    prompt(0, `ls -lh ${dir}/`);
    const size = dur ? sizeOf(dur) : `${Math.round(40 + r() * 900)}M`;
    t(0, 1, `total ${size}`, 'dm');
    const rows: [string, string, string, string][] = [['-rw-r--r--', size, `${kw}.mkv`, ink]];
    rows.push(['-rw-r--r--', `${Math.round(8 + r() * 80)}K`, `${kw}.srt`, 'fg']);
    if (others[0]) rows.push(['drwxr-xr-x', '4.0K', clip(others[0], 10) + '/', 'bl']);
    rows.push(['-rw-r--r--', `${(1 + r() * 8).toFixed(1)}K`, `${clip(others[1] || 'readme', 6)}.txt`, 'fg']);
    rows.forEach(([perm, sz, name, cls], n) => {
      t(0, 2 + n, perm, 'dm');
      t(15 - sz.length, 2 + n, sz, n ? 'fg' : 'wh', n ? '' : bold);
      t(16, 2 + n, clip(name, n > 2 ? 11 : 16), cls, n ? '' : bold);
    });
    idle(2 + rows.length + 1);
    sprite();
  } else if (kind === 'man') {
    // The manual page of a command named after the video.
    const head = `${kw.toUpperCase()}(1)`;
    t(0, 0, head, 'wh', bold);
    if (cols(head) < 14) t(16, 0, 'User Commands', 'dm');
    t(0, 1, 'NAME', 'wh', bold);
    const rest = clip(flat, 31 - 4 - cols(kw) - 3);
    t(t(t(4, 2, kw, 'fg', bold), 2, rest ? ' - ' : ''), 2, rest);
    t(0, 3, 'SYNOPSIS', 'wh', bold);
    let c = t(4, 4, kw, 'fg', bold);
    if (dur) c = t(t(t(c + 1, 4, '[--length='), 4, clock(dur), ink, 'text-decoration="underline" '), 4, ']');
    if (c + 5 <= COLS) t(c + 1, 4, 'FILE', 'fg', 'text-decoration="underline" ');
    t(0, 5, 'DESCRIPTION', 'wh', bold);
    t(4, 6, clip(others.slice(0, 5).join(' ') || 'plays the file', SAFE - 5));
    const foot = cols(kw) > 6 ? ` ${kw}(1) line 1` : ` Manual page ${kw}(1)`;
    fill('rv', box(0, 8, SAFE, 1, 0));
    t(0, 8, foot, 'ink');
    sprite();
  } else if (kind === 'cowsay') {
    // The cow says the title, and `time` reports how long it took her.
    // Whole words where they fit: a bubble that stops inside a word reads as a fault.
    let say = '';
    for (const word of flat.split(' ')) {
      if (cols(say) + 1 + cols(word) > 20) break;
      say = say ? say + ' ' + word : word;
    }
    say = say || clip(flat || 'moo', 20);
    const n = cols(say);
    t(1, 0, '_'.repeat(n + 2));
    t(t(t(0, 1, '< '), 1, say, 'wh', bold), 1, ' >');
    t(1, 2, '-'.repeat(n + 2));
    t(5, 3, '\\   ^__^');
    t(6, 4, '\\  (');
    t(10, 4, 'oo', ink, bold);
    t(12, 4, ')\\_______');
    t(9, 5, '(__)\\       )\\/\\');
    t(13, 6, '||----w |');
    t(13, 7, '||     ||');
    if (dur) {
      const s = Math.round(dur), hh = Math.floor(s / 3600), mm = Math.floor((s % 3600) / 60);
      t(t(0, 8, 'real ', 'dm'), 8, `${hh ? hh + 'h' : ''}${mm}m${s % 60}s`, ink, bold);
    } else idle(8);
    sprite();
  } else if (kind === 'wget') {
    // $ wget: the bar fills with the length, and wget's own "Length" line names it.
    const file = `${clip(kw, 10)}.mkv`;
    prompt(0, `wget localhost/${file}`);
    t(0, 1, 'HTTP request sent... 200 OK', 'dm');
    t(t(t(0, 2, 'Length: '), 2, clock(dur), 'wh', bold), 2, ' [video/mp4]', 'dm');
    t(0, 3, `Saving to: '${file}'`);
    t(0, 5, file, ink, bold);
    t(SAFE - clock(dur).length, 5, clock(dur), 'wh', bold);
    t(0, 6, '[', 'dm');
    bar(1, 6, SAFE - 2);
    t(SAFE - 1, 6, ']', 'dm');
    sprite();
  } else if (kind === 'vim') {
    // The title open in vim. The ruler reads minutes,seconds.
    const lines: string[] = [];
    let line = '';
    for (const word of flat.split(' ').filter(Boolean)) {
      const w = clip(word, 26);
      if (line && cols(line) + 1 + cols(w) > 26) (lines.push(line), (line = w));
      else line = line ? line + ' ' + w : w;
    }
    if (line) lines.push(line);
    if (!lines.length) lines.push('video');
    lines.length = Math.min(lines.length, 4);
    for (let n = 0; n < 7; n++) {
      if (n < lines.length) (t(2 - String(n + 1).length, n, String(n + 1), 'yl'), t(4, n, lines[n], n ? 'fg' : 'wh', n ? '' : bold));
      else t(0, n, '~', 'bl');
    }
    cursor(4 + cols(lines[lines.length - 1]), lines.length - 1);
    fill('rv', `M0 ${f1(top(7))}h${W}v${RH}h${-W}z`);
    t(0, 7, `${clip(kw, 8)}.txt`, 'ink', bold);
    const ruler = dur ? `${Math.floor(Math.round(dur) / 60)},${String(Math.round(dur) % 60).padStart(2, '0')}` : `${lines.length},1`;
    t(SAFE - 3 - ruler.length, 7, ruler, 'ink'); // clear of the chip on the small cards too
    t(0, 8, '-- INSERT --', 'wh', bold);
    sprite();
  } else if (kind === 'tree') {
    // $ tree -h: the video and what would sit beside it, sizes from the length.
    prompt(0, `tree -h ${kw}`);
    t(0, 1, kw, 'bl', bold);
    const size = (dur ? sizeOf(dur) : `${Math.round(40 + r() * 900)}M`).padStart(4);
    const entry = (row: number, branch: string, sz: string, name: string, cls: string, b = '') => {
      const c = t(0, row, branch, 'dm');
      t(sz ? t(c, row, `[${sz}]  `, 'dm') : c, row, name, cls, b);
    };
    entry(2, '├── ', size, `${kw}.mkv`, ink, bold);
    entry(3, '├── ', `${Math.round(10 + r() * 80)}K`.padStart(4), `${kw}.srt`, 'fg');
    entry(4, '├── ', '', clip(others[0] || 'extras', 12), 'bl', bold);
    entry(5, '│   └── ', `${(1 + r() * 8).toFixed(1)}K`, `${clip(others[1] || 'notes', 6)}.txt`, 'fg');
    entry(6, '└── ', `${Math.round(100 + r() * 800)}K`, 'cover.png', 'mg');
    t(0, 8, '1 directory, 4 files', 'dm');
    sprite();
  } else {
    // Live: a ping that has not been stopped yet.
    prompt(0, `ping ${kw}`);
    const host = `10.0.${Math.floor(r() * 250)}.${1 + Math.floor(r() * 250)}`;
    t(0, 1, `PING ${kw} (${host})`, 'dm');
    const first = 1 + Math.floor(r() * 900), base = 8 + r() * 40;
    for (let n = 0; n < 4; n++) t(t(0, 2 + n, `icmp_seq=${first + n} time=`), 2 + n, `${(base + r() * 6).toFixed(1)} ms`, ink, bold);
    cursor(0, 6);
    sprite();
  }
  return open('art tu', 0) + parts.join('') + `</svg>`;
}
