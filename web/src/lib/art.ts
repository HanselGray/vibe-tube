// Filler thumbnails generated from the video id: no image requests at all.
// The same id always gets the same picture. Each look has its own generator in art/;
// art/core.ts holds what they share. The markup carries classes only, and the
// stylesheets (styles/cards.css and each look's file) set the colours.
import { hash, NO_META, type ArtMeta, type Generator } from './art/core';
import { pattern } from './art/standard';
import { chart } from './art/office';
import { map } from './art/map';
import { xmas } from './art/xmas';
import { term } from './art/term';

export { findingOf } from './art/office';
export type { ArtMeta } from './art/core';
export type ArtStyle = 'art' | 'chart' | 'map' | 'xmas' | 'term';

const GENERATORS: Record<ArtStyle, Generator> = { art: pattern, chart, map, xmas, term };
const cache = new Map<string, string>();

/** Returns trusted SVG markup (the text that comes from outside, the title and the channel, is escaped). */
export function thumbArt(id: string, title = '', style: ArtStyle = 'art', meta: ArtMeta = NO_META): string {
  const key = [style, id, title, meta.channel, meta.duration ?? '', meta.live ? 1 : 0].join('\u0000');
  const hit = cache.get(key);
  if (hit) return hit;
  const svg = (GENERATORS[style] ?? pattern)(id, title, meta);
  if (cache.size > 600) cache.clear();
  cache.set(key, svg);
  return svg;
}

/** A hue and a letter for a channel avatar, stable per channel. */
export function avatarArt(id: string, title = ''): { hue: number; letter: string } {
  return { hue: hash(id || title) % 360, letter: ((title.trim().replace(/^@/, '').match(/[\p{L}\p{N}]/u) || ['?'])[0]).toUpperCase() };
}
