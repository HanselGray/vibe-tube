// Shared pieces for the thumbnail generators: a stable hash, a seeded generator, escaping,
// the canvas size, and the three things every look draws in its own material:
// a subject taken from the title, a mark for the channel and a measure of the length.

export function hash(s: string): number {
  let x = 2166136261;
  for (let i = 0; i < s.length; i++) {
    x ^= s.charCodeAt(i);
    x = Math.imul(x, 16777619);
  }
  return x >>> 0;
}

export function seeded(seed: number) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** Escapes text for SVG markup. Every string that comes from a video or a channel goes through it. */
export const esc = (s: string) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
export const f1 = (n: number) => n.toFixed(1);
export const W = 160, H = 90;
export const FONT = `font-family="system-ui,-apple-system,'Segoe UI',Roboto,sans-serif"`;

/** What a generator knows about the video besides its id and title. */
export interface ArtMeta {
  /** Channel id or name, '' when unknown (a banner, a playlist cover). */
  channel: string;
  /** Length in seconds, null when unknown. */
  duration: number | null;
  live: boolean;
}
export const NO_META: ArtMeta = { channel: '', duration: null, live: false };
export type Generator = (id: string, title: string, meta: ArtMeta) => string;

export const open = (cls: string, hue: number) =>
  `<svg class="${cls}" style="--h:${hue}" viewBox="0 0 ${W} ${H}" preserveAspectRatio="xMidYMid slice" aria-hidden="true" focusable="false">`;

const STOP = new Set('a an and are as at be but by for from has have how i in is it its my of on or our that the this to was we what when why with you your vs ft feat official video full hd 4k'.split(' '));
/** The title's words in order, lower case, without punctuation. */
export const wordsOf = (title: string): string[] => title.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean);
/** The word that best stands for the title: the longest one that is not a filler word. '' for an empty title. */
export function keyword(title: string): string {
  const words = wordsOf(title);
  let best = '';
  for (const w of words) if (!STOP.has(w) && w.length > best.length) best = w;
  return best || words[0] || '';
}

/**
 * The channel's mark: a 5x5 grid of cells, mirrored left to right, the same for every
 * video of one channel. Returns the filled cells as [column, row] pairs (0 to 4), or
 * an empty list when the channel is unknown. Each look draws the cells in its own way.
 */
export function sigil(channel: string): [number, number][] {
  if (!channel) return [];
  const r = seeded(hash(channel + '#sigil'));
  const cells: [number, number][] = [];
  for (let y = 0; y < 5; y++)
    for (let x = 0; x < 3; x++) {
      if (r() < 0.48) continue;
      cells.push([x, y]);
      if (x < 2) cells.push([4 - x, y]);
    }
  return cells.length ? cells : [[2, 2]];
}
/** A hue for the channel, stable per channel; -1 when unknown. */
export const channelHue = (channel: string): number => (channel ? hash(channel) % 360 : -1);

/** The length on a 0 to 1 scale that spreads short clips and long films evenly (30 s is about 0.1, 3 h is 1). 0 when unknown. */
export function span(duration: number | null): number {
  if (!duration || duration <= 0) return 0;
  return Math.max(0.05, Math.min(1, Math.log(duration / 15) / Math.log(720)));
}
