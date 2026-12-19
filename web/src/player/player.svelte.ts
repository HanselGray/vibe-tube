// The player's state and commands. One player lives for the whole session: it sits in
// the watch page, and shrinks to a miniplayer when you browse away.

import { api, type Entry } from '../lib/api.svelte';
import { href, navigate, route, canGoBack, pageBehindPlayer } from '../lib/router.svelte';
import { lib, listById, isLocalList, QUEUE, remember, setProgress, progressOf, set, toSaved, dequeue, toast, type Saved } from '../lib/store.svelte';

export type PlayState = 'idle' | 'loading' | 'playing' | 'paused' | 'ended';

export const player = $state({
  id: '',
  video: null as Saved | null,
  list: '', // playlist context: remote id, local id, or 'queue'
  listTitle: '',
  listItems: [] as Saved[],
  listError: false,
  startAt: 0,
  holdPaused: false, // the next backend start stays paused (a paused video moved between windows)
  loadKey: 0, // bumps on every explicit load so the backend restarts even for the same id
  state: 'idle' as PlayState,
  time: 0,
  duration: 0,
  volume: lib.settings.volume,
  muted: lib.settings.muted,
  rate: lib.settings.rate,
  captions: false,
  mini: false,
  fullscreen: false,
  // These three belong to what is playing, not to the settings: a new video drops the
  // video loop, a new list drops list loop and shuffle, and closing the player drops all.
  loop: false,
  listLoop: false,
  shuffle: false,
  upNext: null as Entry | null, // autoplay candidate, set by the watch page
  countdown: 0, // seconds left before autoplay moves on (0 = none)
  bezel: '', // short feedback text for keyboard actions ("+10s", "1.5x")
  bezelKey: 0,
  pulse: '' as '' | 'play' | 'pause', // the icon that flashes in the middle on play and pause
  pulseKey: 0
});

// The menus drawn inside the player: the gear menu with its panels, and the right-click
// menu. They live here so Escape (keys.ts) and a change of video or window can close them.
export const menus = $state({ gear: '' as '' | 'main' | 'speed' | 'sleep', ctx: null as { x: number; y: number } | null, stats: false });
export function closeMenus() {
  menus.gear = '';
  menus.ctx = null;
}

// Sleep timer: pause after a number of minutes, or when the current video ends.
export const sleep = $state({ at: 0, end: false });
let sleepTimer: ReturnType<typeof setTimeout> | undefined;
export function setSleep(v: number | 'end') {
  clearTimeout(sleepTimer);
  sleep.at = 0;
  sleep.end = v === 'end';
  if (typeof v === 'number' && v > 0) {
    sleep.at = Date.now() + v * 60_000;
    sleepTimer = setTimeout(sleepNow, v * 60_000);
  }
  flash(v === 'end' ? 'Sleep timer: end of video' : v ? `Sleep timer: ${v} min` : 'Sleep timer off');
}
function sleepNow() {
  clearTimeout(sleepTimer);
  sleep.at = 0;
  sleep.end = false;
  if (!player.id) return;
  pause();
  toast('Sleep timer ended. Playback is paused.');
}

/** What the active backend (embed or <video>) must implement. */
export interface Backend {
  play(): void;
  pause(): void;
  seek(t: number): void;
  setVolume(v: number, muted: boolean): void;
  setRate(r: number): void;
  setCaptions(on: boolean): void;
}
let backend: Backend | null = null;
export const setBackend = (b: Backend | null) => (backend = b);

export const RATES = [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];

export function flash(text: string) {
  player.bezel = text;
  player.bezelKey++;
}

// ---------------------------------------------------------------- loading

export function load(id: string, opts: { list?: string; t?: number; video?: Partial<Saved> } = {}) {
  cancelCountdown();
  const same = player.id === id && player.state !== 'idle' && player.state !== 'ended';
  if (player.id !== id) player.loop = false;
  const known = progressOf(id);
  player.video = { ...toSaved({ ...hints.get(id), ...known, id }), ...clean(opts.video || {}) } as Saved;
  if (!same || opts.t) {
    const resume = lib.settings.resume && known && known.pos > 10 && (!known.duration || known.pos < known.duration - 15) ? known.pos : 0;
    player.startAt = opts.t || resume;
    player.id = id;
    player.time = player.startAt;
    player.duration = known?.duration || 0;
    player.state = 'loading';
    player.holdPaused = false;
    player.loadKey++;
    player.upNext = null;
    if (!same) chapters.list = [];
  }
  player.mini = false;
  setList(opts.list || '');
  remember(player.video);
}
// What a card knew about its video, so the watch page has a title on the same frame as the click.
const hints = new Map<string, Saved>();
export function hint(v: Saved) {
  hints.delete(v.id);
  hints.set(v.id, v);
  if (hints.size > 60) hints.delete(hints.keys().next().value!);
}
function clean<T extends object>(o: T): Partial<T> {
  return Object.fromEntries(Object.entries(o).filter(([, v]) => v != null && v !== '')) as Partial<T>;
}

/** Fills in title/author once the watch page (or the embed) knows them. */
export function describe(v: Partial<Saved> & { id: string }) {
  if (v.id !== player.id) return;
  player.video = { ...(player.video as Saved), ...clean(v) };
  remember(player.video);
}

let shuffleNext = false;
/** The list that starts next plays shuffled (the Shuffle button on a playlist page). */
export const shuffleNextList = () => (shuffleNext = true);
async function setList(list: string) {
  if (list === player.list && (isLocalList(list) || player.listItems.length)) return void ((shuffleNext = false), syncLocalList());
  // The same list loading again (its first page failed or is still on the way) keeps its state.
  const sameList = list === player.list;
  player.list = list;
  if (!sameList) player.listLoop = false;
  player.shuffle = shuffleNext || (sameList && player.shuffle);
  shuffleNext = false;
  player.listTitle = '';
  player.listItems = [];
  player.listError = false;
  if (!list) return;
  if (isLocalList(list)) return syncLocalList();
  try {
    const pl = await api.playlist(list);
    if (player.list !== list) return;
    player.listTitle = pl.title;
    // A playlist may hold the same video twice; the panel and next/previous go by id.
    const seen = new Set<string>();
    const fresh = (items: Entry[]) => items.filter((e) => e.kind === 'video' && !seen.has(e.id) && seen.add(e.id)).map(toSaved);
    player.listItems = fresh(pl.items);
    // Long playlists: pull the remaining pages in the background so "next" keeps working.
    let token = pl.continuation, guard = 0;
    while (token && player.list === list && guard++ < 20) {
      const page = await api.more('browse', token);
      if (player.list !== list) return;
      player.listItems.push(...fresh(page.items));
      token = page.continuation;
    }
  } catch {
    if (player.list === list && !player.listItems.length) player.listError = true;
  }
}
export function syncLocalList() {
  if (!player.list || !isLocalList(player.list)) return;
  if (player.list === QUEUE) {
    player.listTitle = 'Queue';
    player.listItems = lib.queue;
  } else {
    const l = listById(player.list);
    player.listTitle = l?.title || 'Playlist';
    player.listItems = l?.items || [];
  }
}

export function close() {
  cancelCountdown();
  saveProgress();
  closeMenus();
  menus.stats = false;
  clearTimeout(sleepTimer);
  sleep.at = 0;
  sleep.end = false;
  Object.assign(player, { id: '', video: null, list: '', listItems: [], listTitle: '', state: 'idle', mini: false, time: 0, duration: 0, upNext: null, loop: false, listLoop: false, shuffle: false });
}

// ---------------------------------------------------------------- next / previous

function neighbour(step: 1 | -1): Saved | null {
  const items = player.listItems;
  if (!items.length) return null;
  const i = items.findIndex((v) => v.id === player.id);
  if (step === 1 && player.shuffle && items.length > 1) {
    let j = i;
    while (j === i) j = Math.floor(Math.random() * items.length);
    return items[j];
  }
  const j = i + step;
  if (j >= 0 && j < items.length) return items[j];
  return step === 1 && player.listLoop && items.length ? items[0] : null;
}

export function nextVideo(): { id: string; list: string; video: Partial<Saved> } | null {
  const n = neighbour(1);
  if (n) return { id: n.id, list: player.list, video: n };
  if (!player.list && lib.queue.length) return { id: lib.queue[0].id, list: QUEUE, video: lib.queue[0] };
  if (player.upNext) return { id: player.upNext.id, list: '', video: toSaved(player.upNext) };
  return null;
}

function go(target: { id: string; list: string; video: Partial<Saved> } | null) {
  if (!target) return false;
  // The queue is consumed as it plays, like the real one.
  if (player.list === QUEUE && player.id !== target.id) dequeue(player.id);
  if (target.id === player.id) {
    // Looping a one-item list: the URL does not change, so restart in place.
    cancelCountdown();
    seek(0);
    play();
    return true;
  }
  if (route.name === 'watch') navigate(href.watch(target.id, { list: target.list }));
  else {
    const wasMini = player.mini;
    load(target.id, { list: target.list, video: target.video });
    player.mini = wasMini;
  }
  return true;
}
export const playNext = () => go(nextVideo());
export function playPrevious() {
  if (player.time > 5) return seek(0);
  const p = neighbour(-1);
  if (p) go({ id: p.id, list: player.list, video: p });
  else if (canGoBack() && route.name === 'watch') history.back();
}

// ---------------------------------------------------------------- reports from the backend

let lastSave = 0;
export function report(update: Partial<Pick<typeof player, 'time' | 'duration' | 'state' | 'volume' | 'muted' | 'rate'>>) {
  const prev = player.state;
  Object.assign(player, update);
  if (update.volume != null && update.volume !== lib.settings.volume) set('volume', update.volume);
  if (update.muted != null && update.muted !== lib.settings.muted) set('muted', update.muted);
  if (update.time != null && Date.now() - lastSave > 5000) saveProgress();
  if (update.state === 'ended' && prev !== 'ended') onEnded();
  if (update.state === 'playing' && player.countdown) cancelCountdown();
}
export function saveProgress() {
  lastSave = Date.now();
  if (player.id && player.time > 0) setProgress(player.id, player.state === 'ended' ? 0 : player.time, player.duration);
}
addEventListener('pagehide', saveProgress);

// The countdown runs off a deadline, so a throttled timer (a hidden tab while the
// video plays in picture-in-picture) cannot stretch it. tickCountdown is safe to call
// from any timer.
let timer: ReturnType<typeof setInterval> | undefined;
let deadline = 0;
function onEnded() {
  saveProgress();
  if (sleep.end) return sleepNow();
  if (player.loop) return void (seek(0), play());
  const inList = !!player.list && !!neighbour(1);
  if (!inList && !(lib.settings.autoplay && nextVideo())) return;
  player.countdown = inList ? 3 : 8;
  deadline = Date.now() + player.countdown * 1000;
  clearInterval(timer);
  timer = setInterval(tickCountdown, 500);
}
export function tickCountdown() {
  if (!player.countdown) return;
  // Reading the comments with the player scrolled out of view: hold the countdown, as
  // YouTube does, and start it again when the player is back on screen.
  const docked = document.querySelector('.phost.docked:not(.away)');
  if (docked && docked.getBoundingClientRect().bottom < 120 && document.visibilityState === 'visible') return void (deadline = Date.now() + player.countdown * 1000);
  const left = Math.ceil((deadline - Date.now()) / 1000);
  if (left > 0) return void (player.countdown = left);
  cancelCountdown();
  playNext();
}
export function cancelCountdown() {
  clearInterval(timer);
  player.countdown = 0;
}

// ---------------------------------------------------------------- commands

export const play = () => backend?.play();
export const pause = () => backend?.pause();
export function togglePlay() {
  if (!player.id) return;
  // The icon in the middle says what happened, as on YouTube. No text is needed.
  player.pulse = player.state === 'playing' ? 'pause' : 'play';
  player.pulseKey++;
  if (player.state === 'playing') pause();
  else play();
}
export function seek(t: number) {
  if (!player.id) return;
  const max = player.duration || Infinity;
  player.time = Math.max(0, Math.min(t, max - 0.5 > 0 ? max - 0.5 : max));
  if (player.state === 'ended') cancelCountdown();
  backend?.seek(player.time);
}
export function seekBy(delta: number) {
  if (!player.id) return;
  seek(player.time + delta);
  flash((delta > 0 ? '+' : '−') + Math.abs(delta) + 's');
}
export function seekPercent(p: number) {
  if (player.duration) seek(player.duration * p);
}
export function setVolume(v: number, muted = false) {
  player.volume = Math.max(0, Math.min(100, Math.round(v)));
  player.muted = muted;
  backend?.setVolume(player.volume, muted);
  set('volume', player.volume);
  set('muted', muted);
  flash(muted ? 'Muted' : player.volume + '%');
}
export const volumeBy = (d: number) => player.id && setVolume(player.volume + d, false);
export const toggleMute = () => player.id && setVolume(player.volume, !player.muted);
export function setRate(r: number) {
  if (!player.id) return;
  player.rate = r;
  backend?.setRate(r);
  set('rate', r);
  flash(r + 'x');
}
export function rateBy(step: 1 | -1) {
  const i = RATES.indexOf(player.rate);
  setRate(RATES[Math.max(0, Math.min(RATES.length - 1, (i < 0 ? 3 : i) + step))]);
}
export function toggleCaptions() {
  if (!player.id) return;
  player.captions = !player.captions;
  backend?.setCaptions(player.captions);
  flash(player.captions ? 'Subtitles on' : 'Subtitles off');
}
export function toggleTheater() {
  set('theater', !lib.settings.theater);
}
export function toggleMini() {
  if (!player.id) return;
  if (route.name === 'watch') {
    // Not history.back(): the previous entry may be another watch page.
    player.mini = true;
    navigate(pageBehindPlayer());
  } else expand();
}
export function expand() {
  if (player.id) navigate(href.watch(player.id, { list: player.list }));
}

/** Chapters from "0:00 Intro" lines in a description. */
export function chaptersFrom(description: string, duration: number): { t: number; title: string }[] {
  const out: { t: number; title: string }[] = [];
  for (const line of description.split('\n')) {
    const m = line.match(/^\s*[-–•*]?\s*\(?((?:\d{1,2}:)?\d{1,2}:\d{2})\)?\s*[-–—:|]?\s*(.+?)\s*$/);
    if (!m) continue;
    const t = m[1].split(':').reduce((a, p) => a * 60 + +p, 0);
    if (duration && t >= duration) continue;
    out.push({ t, title: m[2].replace(/^[-–—:|]\s*/, '') });
  }
  const sorted = out.every((c, i) => i === 0 || c.t > out[i - 1].t);
  return out.length >= 3 && out[0].t === 0 && sorted ? out : [];
}
export const chapters = $state({ list: [] as { t: number; title: string }[] });
export function seekChapter(step: 1 | -1) {
  const cs = chapters.list;
  if (!cs.length) return seekBy(step * 60);
  let i = -1;
  cs.forEach((c, n) => c.t <= player.time + 0.5 && (i = n));
  const target = step === 1 ? cs[i + 1] : player.time - cs[Math.max(i, 0)].t > 3 ? cs[Math.max(i, 0)] : cs[Math.max(i - 1, 0)];
  if (target) (seek(target.t), flash(target.title));
}
