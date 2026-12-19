// The floating player. "pip" is a Document Picture-in-Picture window: it stays on top
// of every other window. "popup" is an ordinary small window that can go behind others.
// The player component is mounted inside that window, so it keeps the same state,
// queue and shortcuts as the one in the page.

import { mount, unmount } from 'svelte';
import Player from './Player.svelte';
import { player, expand } from './player.svelte';
import { toast } from '../lib/store.svelte';
import { attachKeys } from '../lib/keys';

export type FloatKind = 'pip' | 'popup';

interface DocumentPiP { requestWindow(o?: { width?: number; height?: number; disallowReturnToOpener?: boolean }): Promise<Window> }
const dpip = (window as unknown as { documentPictureInPicture?: DocumentPiP }).documentPictureInPicture;
export const pinSupported = !!dpip;

export const pip = $state({ win: null as Window | null, kind: '' as '' | FloatKind });

let app: Record<string, unknown> | null = null;
let switching = false;

/** The video restarts in its new window: carry the position and the paused state over. */
function handoff() {
  player.startAt = player.time;
  player.holdPaused = player.state === 'paused';
}

// The player is mounted in a page of our own (/float.html), never in about:blank: the
// embed needs a referrer, and a blank document sends none. A pop-up loads that page
// directly; a picture-in-picture window is always blank, so it gets a full-size frame.
let inner: Window | null = null;

function dress(w: Window) {
  const d = w.document, root = document.documentElement;
  for (const a of ['data-theme', 'data-skin']) {
    const v = root.getAttribute(a);
    if (v == null) d.documentElement.removeAttribute(a);
    else d.documentElement.setAttribute(a, v);
  }
  const title = player.video?.title || 'VibeTube';
  d.title = title;
  if (pip.win && pip.win !== w) pip.win.document.title = title;
  d.documentElement.dataset.fx = root.dataset.fx || 'on';
  // Copy the page's stylesheets once each. A look switched on later adds one more.
  const have = new Set([...d.head.querySelectorAll<HTMLElement>('[data-lt]')].map((n) => n.dataset.lt));
  for (const n of document.head.querySelectorAll<HTMLElement>('link[rel="stylesheet"], style')) {
    const key = n.getAttribute('href') || 'inline:' + (n.textContent || '').length;
    if (have.has(key)) continue;
    const c = d.importNode(n, true) as HTMLElement;
    c.dataset.lt = key;
    d.head.append(c);
  }
}
/** Keeps the floating window's theme and title in step with the page. */
export const redress = () => inner && dress(inner);

function drop() {
  if (app) unmount(app);
  app = null;
  inner = null;
}

const PAGE = '/float.html';
async function loaded(get: () => Window | null | undefined, outer: Window): Promise<Window | null> {
  for (let i = 0; i < 120 && !outer.closed; i++) {
    try {
      const x = get();
      if (x && x.location.pathname === PAGE && x.document.readyState === 'complete') return x;
    } catch {
      /* mid-navigation */
    }
    await new Promise((r) => setTimeout(r, 50));
  }
  return null;
}

export async function openFloat(kind: FloatKind = pinSupported ? 'pip' : 'popup') {
  // One floating window at a time: a second request while one is open does nothing.
  if (!player.id || switching || pip.win) return;
  switching = true;
  let w: Window | null = null, host: Window | null = null;
  try {
    // Both calls need the click or key press that got us here, so nothing awaits before them.
    if (kind === 'pip' && dpip) {
      // The browser draws this window's title strip and no page can remove it. The option drops
      // the strip's "back to tab" button, since the player has its own.
      w = await dpip.requestWindow({ width: 480, height: 270, disallowReturnToOpener: true });
      const d = w.document;
      d.body.style.cssText = 'margin:0;background:#000;overflow:hidden';
      const f = d.createElement('iframe');
      f.title = 'Player';
      f.allow = 'autoplay; encrypted-media; fullscreen';
      f.style.cssText = 'position:fixed;inset:0;width:100%;height:100%;border:0';
      f.src = location.origin + PAGE;
      d.body.append(f);
      host = await loaded(() => f.contentWindow, w);
    } else {
      // A fresh name each time: reusing a window could hand back its old document mid-navigation.
      const opened = (w = window.open(location.origin + PAGE, 'vibetube-player-' + Date.now(), 'popup,width=480,height=300'));
      host = opened && (await loaded(() => opened, opened));
    }
  } catch {
    host = null;
  }
  if (!w || !host || w.closed) {
    switching = false;
    if (w?.closed) return; // the user closed the new window before it was ready
    w?.close();
    return void toast(kind === 'pip' ? 'The browser refused to open a picture-in-picture window.' : 'The browser blocked the pop-up window.');
  }
  handoff();
  drop();
  stopKeys?.();
  pip.win = w;
  pip.kind = kind;
  inner = host;
  dress(host);
  app = mount(Player, { target: host.document.body, props: { win: host, floating: kind } });
  stopKeys = host === w ? null : attachKeys(w); // keys pressed before the frame has focus
  switching = false;
  // A pop-up fires pagehide on its own page; a picture-in-picture window on the blank one.
  (host === w ? host : w).addEventListener('pagehide', () => pip.win === w && !switching && reset());
}

let stopKeys: (() => void) | null = null;
/** The floating window is gone: the page's own player mounts again and picks up from here. */
function reset() {
  stopKeys?.();
  stopKeys = null;
  handoff();
  drop();
  pip.win = null;
  pip.kind = '';
  // Coming back always lands on the video's own page, even if the page had it as a miniplayer.
  if (player.id && !leaving) {
    expand();
    window.focus();
  }
}
// A window can close without its pagehide reaching us (closed mid-switch, or before the
// listener was attached). Without this the page would wait for it forever.
// It runs only while a floating window is open.
let watcher: ReturnType<typeof setInterval> | undefined;
$effect.root(() => {
  $effect(() => {
    if (!pip.win) return;
    watcher = setInterval(() => pip.win?.closed && !switching && reset(), 1000);
    return () => clearInterval(watcher);
  });
});

export function closeFloat() {
  if (pip.win?.closed) reset();
  else pip.win?.close();
}
// A <video> (stream mode) can use the browser's own picture in picture, which has no
// frame at all. The embed cannot: its video lives in a cross-origin iframe.
function ownVideo(): HTMLVideoElement | null {
  const v = document.querySelector<HTMLVideoElement>('.phost video');
  return v && document.pictureInPictureEnabled ? v : null;
}
export function toggleFloat() {
  if (document.pictureInPictureElement) return void document.exitPictureInPicture();
  if (pip.win) return closeFloat();
  const v = ownVideo();
  if (!v) return void openFloat();
  v.addEventListener('leavepictureinpicture', () => player.id && expand(), { once: true });
  v.requestPictureInPicture().catch(() => void openFloat());
}
// A floating window must not outlive the page that drives it.
let leaving = false;
addEventListener('pagehide', () => ((leaving = true), closeFloat()));
addEventListener('pageshow', () => (leaving = false));
