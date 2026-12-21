// The local "account": history, subscriptions, playlists, queue and settings. There is
// no sign-in, so everything lives in localStorage and syncs between tabs.

import { thumbArt, type ArtMeta } from './art';
import { loadSkin, lookOf, type Skin } from './skins';
import type { Entry } from './api.svelte';

export interface Saved {
  id: string;
  title: string;
  author?: string;
  channelId?: string;
  duration?: number | null;
}
export interface HistoryItem extends Saved { at: number; pos: number }
export interface Sub { id: string; title: string; handle?: string; at: number }
export interface LocalList { id: string; title: string; items: Saved[]; at: number }

export const WATCH_LATER = 'WL';
export const LIKED = 'LL';
export const QUEUE = 'queue';
const HISTORY_MAX = 500;

const defaults = {
  history: [] as HistoryItem[],
  subs: [] as Sub[],
  lists: [
    { id: WATCH_LATER, title: 'Watch later', items: [], at: 0 },
    { id: LIKED, title: 'Liked videos', items: [], at: 0 }
  ] as LocalList[],
  queue: [] as Saved[],
  disliked: [] as string[],
  searches: [] as string[],
  settings: {
    autoplay: true, theater: false, volume: 100, muted: false, rate: 1, guide: true,
    theme: 'auto' as 'auto' | 'dark' | 'light', pauseHistory: false, resume: true, shortcuts: true, skin: '' as Skin, audio: false, effects: true
  }
};
export type { Skin } from './skins';
type Data = typeof defaults;
type Key = keyof Data;

const PREFIX = 'lt2.';
function load<K extends Key>(k: K): Data[K] {
  const def = structuredClone(defaults[k]);
  try {
    const raw = JSON.parse(localStorage.getItem(PREFIX + k) || 'null');
    if (raw == null) return def;
    if (Array.isArray(def)) return (Array.isArray(raw) ? raw : def) as Data[K];
    const out = { ...def, ...(typeof raw === 'object' ? raw : {}) } as Data[K];
    // The look is used as a key and as an attribute: only a known id gets past this point.
    if (k === 'settings') (out as Data['settings']).skin = lookOf(String((out as Data['settings']).skin)).id;
    return out;
  } catch {
    return def;
  }
}

export const lib = $state<Data>({
  history: load('history'), subs: load('subs'), lists: load('lists'), queue: load('queue'),
  disliked: load('disliked'), searches: load('searches'), settings: load('settings')
});
for (const id of [WATCH_LATER, LIKED]) {
  if (!lib.lists.some((l) => l.id === id)) lib.lists.unshift(structuredClone(defaults.lists.find((l) => l.id === id)!));
}

export function save(k: Key) {
  try {
    localStorage.setItem(PREFIX + k, JSON.stringify(lib[k]));
  } catch {
    /* storage full or blocked: the session still works */
  }
}
addEventListener('storage', (e) => {
  const k = e.key?.startsWith(PREFIX) ? (e.key.slice(PREFIX.length) as Key) : null;
  if (k && k in defaults) (lib[k] as unknown) = load(k);
  // Another tab changed the theme or the look. The look's stylesheet has to be here first.
  if (k === 'settings') void loadSkin(lib.settings.skin).then(applyTheme, applyTheme);
});

export const toSaved = (e: Partial<Entry> & { id: string }): Saved => ({
  id: e.id, title: e.title || '', author: e.author || '', channelId: e.channelId || '', duration: e.duration ?? null
});
export const toEntry = (s: Saved): Entry => ({ kind: 'video', ...s });

// ---------------------------------------------------------------- history

export function remember(v: Saved, pos = 0) {
  if (lib.settings.pauseHistory) return;
  const old = lib.history.find((h) => h.id === v.id);
  const item: HistoryItem = { ...toSaved({ ...old, ...clean(v), id: v.id }), at: Date.now(), pos: pos || old?.pos || 0 };
  lib.history = [item, ...lib.history.filter((h) => h.id !== v.id)].slice(0, HISTORY_MAX);
  save('history');
}
function clean<T extends object>(o: T): Partial<T> {
  return Object.fromEntries(Object.entries(o).filter(([, v]) => v != null && v !== '')) as Partial<T>;
}
export function setProgress(id: string, pos: number, duration?: number) {
  const h = lib.history.find((x) => x.id === id);
  if (!h) return;
  h.pos = Math.floor(pos);
  if (duration && duration > 0) h.duration = Math.floor(duration);
  save('history');
}
export const progressOf = (id: string) => lib.history.find((h) => h.id === id);
export function removeHistory(id: string) {
  lib.history = lib.history.filter((h) => h.id !== id);
  save('history');
}
export function clearHistory() {
  lib.history = [];
  save('history');
}

// ---------------------------------------------------------------- subscriptions

export const isSubscribed = (id: string) => lib.subs.some((s) => s.id === id);
export function toggleSub(ch: { id: string; title: string; handle?: string }): boolean {
  const on = !isSubscribed(ch.id);
  lib.subs = on
    ? [...lib.subs, { id: ch.id, title: ch.title, handle: ch.handle, at: Date.now() }].sort((a, b) => a.title.localeCompare(b.title))
    : lib.subs.filter((s) => s.id !== ch.id);
  save('subs');
  return on;
}

// ---------------------------------------------------------------- playlists

export const listById = (id: string) => lib.lists.find((l) => l.id === id);
export const isLocalList = (id: string) => id === WATCH_LATER || id === LIKED || id === QUEUE || id.startsWith('local-');
export const inList = (listId: string, videoId: string) => !!listById(listId)?.items.some((i) => i.id === videoId);

export function toggleInList(listId: string, v: Saved): boolean {
  const l = listById(listId);
  if (!l) return false;
  const had = l.items.some((i) => i.id === v.id);
  l.items = had ? l.items.filter((i) => i.id !== v.id) : listId === LIKED ? [toSaved(v), ...l.items] : [...l.items, toSaved(v)];
  l.at = Date.now();
  if (listId === LIKED && !had) lib.disliked = lib.disliked.filter((d) => d !== v.id);
  save('lists');
  save('disliked');
  return !had;
}
export function createList(title: string, first?: Saved | Saved[]): LocalList {
  const items = (Array.isArray(first) ? first : first ? [first] : []).map(toSaved);
  const l: LocalList = { id: 'local-' + Date.now().toString(36), title: title.trim().slice(0, 100) || 'Untitled playlist', items, at: Date.now() };
  lib.lists.push(l);
  save('lists');
  return l;
}
export function deleteList(id: string) {
  if (id === WATCH_LATER || id === LIKED) return;
  lib.lists = lib.lists.filter((l) => l.id !== id);
  save('lists');
}
export function renameList(id: string, title: string) {
  const l = listById(id);
  if (l && title.trim()) {
    l.title = title.trim().slice(0, 100);
    save('lists');
  }
}
export function moveInList(listId: string, from: number, to: number) {
  const items = listId === QUEUE ? lib.queue : listById(listId)?.items;
  if (!items || to < 0 || to >= items.length) return;
  items.splice(to, 0, ...items.splice(from, 1));
  save(listId === QUEUE ? 'queue' : 'lists');
}
export function toggleDislike(id: string): boolean {
  const on = !lib.disliked.includes(id);
  lib.disliked = on ? [...lib.disliked, id].slice(-2000) : lib.disliked.filter((d) => d !== id);
  const liked = listById(LIKED);
  if (on && liked) liked.items = liked.items.filter((i) => i.id !== id);
  save('disliked');
  save('lists');
  return on;
}

// ---------------------------------------------------------------- queue

export function enqueue(v: Saved, next = false): boolean {
  if (lib.queue.some((q) => q.id === v.id)) return false;
  if (next) lib.queue.unshift(toSaved(v));
  else lib.queue.push(toSaved(v));
  save('queue');
  return true;
}
export function dequeue(id: string) {
  lib.queue = lib.queue.filter((q) => q.id !== id);
  save('queue');
}
export function clearQueue() {
  lib.queue = [];
  save('queue');
}

// ---------------------------------------------------------------- searches, settings, backup

export function rememberSearch(q: string) {
  q = q.trim();
  if (!q || lib.settings.pauseHistory) return;
  lib.searches = [q, ...lib.searches.filter((s) => s.toLowerCase() !== q.toLowerCase())].slice(0, 30);
  save('searches');
}
export function forgetSearch(q: string) {
  lib.searches = lib.searches.filter((s) => s !== q);
  save('searches');
}
export function set<K extends keyof Data['settings']>(k: K, v: Data['settings'][K]) {
  lib.settings[k] = v;
  save('settings');
}

export function exportData(): string {
  return JSON.stringify({ app: 'VibeTube', version: 2, exported: new Date().toISOString(), ...$state.snapshot(lib) }, null, 2);
}
/** Replaces the library with a backup made by exportData. Returns an error message or ''. */
export function importData(text: string): string {
  let d: Partial<Data> & { app?: string };
  try {
    d = JSON.parse(text);
  } catch {
    return 'That file is not valid JSON.';
  }
  // Backups made under the app's first name still import.
  if (d?.app !== 'VibeTube' && d?.app !== 'LocalTube') return 'That file is not a VibeTube backup.';
  const okVideo = (v: unknown): v is Saved => !!v && typeof (v as Saved).id === 'string' && /^[A-Za-z0-9_-]{11}$/.test((v as Saved).id);
  const str = (s: unknown, n = 200) => (typeof s === 'string' ? s.slice(0, n) : '');
  const isStr = (x: unknown): x is string => typeof x === 'string';
  const vid = (v: Saved): Saved => ({ id: v.id, title: str(v.title, 300), author: str(v.author), channelId: /^UC[A-Za-z0-9_-]{22}$/.test(str(v.channelId, 30)) ? v.channelId : '', duration: typeof v.duration === 'number' ? v.duration : null });
  if (Array.isArray(d.history)) lib.history = d.history.filter(okVideo).slice(0, HISTORY_MAX).map((h) => ({ ...vid(h), at: +h.at || 0, pos: +h.pos || 0 }));
  if (Array.isArray(d.subs)) lib.subs = d.subs.filter((s) => isStr(s?.id) && /^UC[A-Za-z0-9_-]{22}$/.test(s.id)).slice(0, 1000).map((s) => ({ id: s.id, title: str(s.title), handle: str(s.handle, 70), at: +s.at || 0 }));
  if (Array.isArray(d.lists)) {
    lib.lists = d.lists.filter((l) => l && isStr(l.id) && /^(WL|LL|local-[a-z0-9]+)$/.test(l.id) && Array.isArray(l.items)).slice(0, 200)
      .map((l) => ({ id: l.id, title: str(l.title, 100) || 'Playlist', items: l.items.filter(okVideo).slice(0, 5000).map(vid), at: +l.at || 0 }));
    for (const def of defaults.lists) if (!lib.lists.some((l) => l.id === def.id)) lib.lists.unshift(structuredClone(def));
  }
  if (Array.isArray(d.queue)) lib.queue = d.queue.filter(okVideo).slice(0, 500).map(vid);
  if (Array.isArray(d.disliked)) lib.disliked = d.disliked.filter((x) => isStr(x) && /^[A-Za-z0-9_-]{11}$/.test(x)).slice(0, 2000);
  if (Array.isArray(d.searches)) lib.searches = d.searches.map((s) => str(s)).filter(Boolean).slice(0, 30);
  (Object.keys(defaults) as Key[]).filter((k) => k !== 'settings').forEach(save);
  return '';
}

// ---------------------------------------------------------------- theme

const dark = matchMedia('(prefers-color-scheme: dark)');
export function applyTheme() {
  const t = lib.settings.theme === 'auto' ? (dark.matches ? 'dark' : 'light') : lib.settings.theme;
  const root = document.documentElement;
  root.dataset.theme = t;
  const look = lookOf(lib.settings.skin), skin = look.id;
  if (skin) root.dataset.skin = skin;
  else delete root.dataset.skin;
  // Moving decoration (snowfall, twinkling lights) can be switched off in the settings.
  root.dataset.fx = lib.settings.effects ? 'on' : 'off';
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', look.bar[t === 'dark' ? 0 : 1]);
  document.querySelector('link[rel="icon"]')?.setAttribute('href', skin === 'office' ? '/favicon-office.svg' : '/favicon.svg');
}
dark.addEventListener('change', applyTheme);
applyTheme();

/** Special themes. Office worker mode dresses the page as a security team's spreadsheet; map mode as an antique travel chart. */
export const WORKBOOK = 'SOC_Findings_Tracker_Q4.xlsx';
export async function setSkin(skin: Skin) {
  await loadSkin(skin); // its stylesheet first, so the switch happens in one step
  set('skin', skin);
  applyTheme();
}
/** The browser-tab title. In office mode every page is the same workbook. */
/** Thumbnail markup for an id: a quiet pattern, or a chart in office mode, a small map in map mode. */
export const art = (id: string, title = '', meta?: ArtMeta) => thumbArt(id, title, lookOf(lib.settings.skin).art, meta);
export const pageTitle = (t = '') => (lib.settings.skin === 'office' ? WORKBOOK : t ? `${t} - VibeTube` : 'VibeTube');

// ---------------------------------------------------------------- toasts

export const toasts = $state<{ id: number; text: string; action?: { label: string; run: () => void } }[]>([]);
let toastSeq = 0;
export function toast(text: string, action?: { label: string; run: () => void }) {
  const id = ++toastSeq;
  toasts.push({ id, text, action });
  if (toasts.length > 3) toasts.shift();
  setTimeout(() => {
    const i = toasts.findIndex((t) => t.id === id);
    if (i >= 0) toasts.splice(i, 1);
  }, action ? 12000 : 4500);
}
