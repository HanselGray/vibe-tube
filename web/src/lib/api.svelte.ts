// Server API client: typed fetchers, small promise caches, and a pager for endless lists.

import { untrack } from 'svelte';

export interface Entry {
  kind: 'video' | 'short' | 'channel' | 'playlist';
  id: string;
  title: string;
  author?: string;
  channelId?: string;
  duration?: number | null;
  views?: string | null;
  published?: string | null;
  live?: boolean;
  verified?: boolean;
  desc?: string;
  count?: string;
  subs?: string;
  handle?: string;
  firstVideo?: string;
}

export interface Page { items: Entry[]; continuation?: string }
export interface SortOption { title: string; token: string; selected: boolean }

export interface WatchInfo {
  id: string; title: string; author: string; channelId?: string; subs?: string; verified?: boolean;
  views?: string; date?: string; likes?: string; description: string; duration: number | null; live?: boolean;
  related: Entry[]; relatedMore?: string; commentsToken?: string;
}

export interface Comment {
  id: string; author: string; channelId?: string; text: string; time?: string; likes?: string;
  replies?: string; repliesToken?: string; pinned?: boolean; hearted?: boolean; creator?: boolean; verified?: boolean;
}
export interface CommentsPage { items: Comment[]; continuation?: string; count?: string; sort?: SortOption[] }

export interface Shelf { title: string; items: Entry[] }
export interface Channel {
  id: string; title: string; handle?: string; subs?: string; videoCount?: string; description?: string; verified?: boolean;
  tabs: { id: string; title: string }[]; tab: string; items: Entry[]; shelves?: Shelf[]; sort?: SortOption[]; continuation?: string;
}
export interface Playlist {
  id: string; title: string; author?: string; channelId?: string; count?: string; views?: string; description?: string;
  items: Entry[]; continuation?: string;
}

// A failure worth a second try: the server could not reach its backend, or the browser
// could not reach the server. On this machine the VPN client re-plans its routes now and
// then and drops every new connection for ten to thirty seconds (seen 2026-12-21).
const TRANSIENT = /timed out|network error/i;
const RETRY_AFTER = [1000, 2500, 4500, 8000]; // ms to wait before each further try: 16 s of waiting in all

const pause = (ms: number, signal?: AbortSignal) =>
  new Promise<void>((done, fail) => {
    const t = setTimeout(done, ms);
    signal?.addEventListener('abort', () => (clearTimeout(t), fail(signal.reason)), { once: true });
  });

async function getOnce<T>(url: string, signal?: AbortSignal): Promise<T> {
  const r = await fetch(url, { signal, headers: { Accept: 'application/json' } });
  let data: unknown = null;
  try {
    data = await r.json();
  } catch {
    /* not JSON */
  }
  if (!r.ok) throw new Error((data as { error?: string } | null)?.error || `The server answered with HTTP ${r.status}.`);
  return data as T;
}

/** Fetches JSON. A failure that looks like a short network outage is tried again a few times before it is reported. */
export async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  for (let n = 0; ; n++) {
    try {
      return await getOnce<T>(url, signal);
    } catch (e) {
      const transient = e instanceof TypeError || (e instanceof Error && TRANSIENT.test(e.message));
      if (signal?.aborted || !transient || n >= RETRY_AFTER.length) throw e;
      await pause(RETRY_AFTER[n], signal);
    }
  }
}

const qs = (o: Record<string, string | undefined>) => {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(o)) if (v) p.set(k, v);
  return p.toString();
};

// Promise cache: a second request for the same thing reuses the first, failures are dropped.
const cache = new Map<string, { at: number; p: Promise<unknown> }>();
function cached<T>(key: string, ttl: number, fn: () => Promise<T>): Promise<T> {
  const hit = cache.get(key);
  if (hit && Date.now() - hit.at < ttl) return hit.p as Promise<T>;
  const p = fn();
  cache.set(key, { at: Date.now(), p });
  p.catch(() => cache.get(key)?.p === p && cache.delete(key));
  if (cache.size > 300) for (const k of cache.keys()) { cache.delete(k); if (cache.size <= 200) break; }
  return p;
}
const MIN = 60_000;

/** Page loads in flight: drives the thin bar under the header. Prefetches do not count. */
export const busy = $state({ n: 0 });
export function track<T>(p: Promise<T>): Promise<T> {
  // Pages call this from inside an effect: counting must not make that effect depend on the counter.
  untrack(() => busy.n++);
  const done = () => void busy.n--;
  p.then(done, done);
  return p;
}

// Ask the server to open its upstream connections, at most once every 30 seconds.
let warmed = 0;
export function warm() {
  if (Date.now() - warmed < 30_000) return;
  warmed = Date.now();
  fetch('/api/warm').catch(() => {});
}

export const api = {
  search: (q: string, filter = '', signal?: AbortSignal) =>
    cached(`s:${filter}:${q.toLowerCase()}`, 30 * MIN, () => getJSON<Page & { source: string }>('/api/search?' + qs({ q, filter }), signal)),
  searchMore: (c: string) => getJSON<Page>('/api/search?' + qs({ c })),
  suggest: (q: string, signal?: AbortSignal) => cached('g:' + q.toLowerCase(), 30 * MIN, () => getJSON<string[]>('/api/suggest?' + qs({ q }), signal)),
  watch: (id: string) => cached('w:' + id, 10 * MIN, () => getJSON<WatchInfo>('/api/watch?' + qs({ id }))),
  more: (kind: 'next' | 'browse', c: string) => getJSON<Page>('/api/more?' + qs({ kind, c })),
  comments: (c: string) => getJSON<CommentsPage>('/api/comments?' + qs({ c })),
  channel: (id: string, tab = 'videos', q = '') => cached(`c:${id}:${tab}:${q}`, 10 * MIN, () => getJSON<Channel>('/api/channel?' + qs({ id, tab, q }))),
  playlist: (id: string) => cached('p:' + id, 10 * MIN, () => getJSON<Playlist>('/api/playlist?' + qs({ id }))),
  feed: (ids: string[]) => cached('f:' + ids.join(','), 5 * MIN, () => getJSON<{ items: Entry[]; failed?: string[] }>('/api/feed?' + qs({ ids: ids.join(',') }))),
  resolve: (id: string) => cached('r:' + id, MIN, () => getJSON<unknown>('/api/resolve?' + qs({ id })))
};

/** A list that loads more pages on demand. */
export class Pager<T extends { id: string; kind?: string }> {
  items = $state<T[]>([]);
  token = $state('');
  loading = $state(false);
  error = $state('');
  private seen = new Set<string>();
  private run = 0;

  constructor(private fetchMore: (token: string) => Promise<{ items: T[]; continuation?: string }>) {}

  reset(items: T[] = [], token = '') {
    this.run++;
    this.seen = new Set(items.map((i) => (i.kind || '') + i.id));
    this.items = items;
    this.token = token;
    this.loading = false;
    this.error = '';
  }

  async more() {
    if (this.loading || !this.token) return;
    const run = this.run;
    this.loading = true;
    this.error = '';
    try {
      const page = await this.fetchMore(this.token);
      if (run !== this.run) return;
      const fresh = page.items.filter((i) => !this.seen.has((i.kind || '') + i.id));
      fresh.forEach((i) => this.seen.add((i.kind || '') + i.id));
      this.items.push(...fresh);
      // An empty page with the same token would loop forever: stop instead.
      this.token = page.continuation && page.continuation !== this.token && (fresh.length || page.items.length === 0) ? page.continuation : '';
      if (!fresh.length && page.items.length) this.token = '';
    } catch (e) {
      if (run === this.run) this.error = (e as Error).message;
    } finally {
      if (run === this.run) this.loading = false;
    }
  }
}

export function fmtTime(s: number | null | undefined): string {
  if (s == null || !isFinite(s) || s < 0) return '';
  s = Math.floor(s);
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60;
  const p = (n: number) => String(n).padStart(2, '0');
  return h ? `${h}:${p(m)}:${p(sec)}` : `${m}:${p(sec)}`;
}

/** "views • published" line for a video entry. */
export function metaLine(e: Entry): string {
  return [e.views, e.published].filter(Boolean).join(' • ');
}
