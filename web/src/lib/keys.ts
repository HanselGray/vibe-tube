import { lib, set } from './store.svelte';
import { pip, toggleFloat, closeFloat } from '../player/pip.svelte';
// Global keyboard shortcuts, matching the real site's set where it makes sense here.

import { route, href, navigate } from './router.svelte';
import { ui, closeMenu, openDialog } from './ui.svelte';
import {
  player, togglePlay, seekBy, seek, seekPercent, seekChapter, volumeBy, toggleMute, toggleCaptions, toggleTheater, toggleMini,
  rateBy, playNext, playPrevious, close, pause, cancelCountdown, flash, menus, closeMenus
} from '../player/player.svelte';

export interface KeyHooks { focusSearch(): void; fullscreen(): void }

// Sliders, checkboxes and buttons are inputs too, but nobody types in them: after a drag
// on the seek bar or a click on the Autoplay switch the shortcuts must still work.
const NOT_TEXT = new Set(['range', 'checkbox', 'radio', 'button', 'submit', 'reset', 'file', 'color', 'image']);
// The constructors are taken from the element's own window: the floating player's
// elements are not instances of this window's classes.
const typing = (el: Element | null) => {
  if (!el) return false;
  const tag = el.tagName;
  if (tag === 'INPUT') return !NOT_TEXT.has((el as HTMLInputElement).type);
  return tag === 'TEXTAREA' || tag === 'SELECT' || (el as HTMLElement).isContentEditable;
};

let handler: ((e: KeyboardEvent) => void) | null = null;
/** Makes the shortcuts work in another window of this app (the floating player). */
export function attachKeys(w: Window) {
  const h = (e: KeyboardEvent) => handler?.(e);
  w.addEventListener('keydown', h);
  return () => w.removeEventListener('keydown', h);
}

export function installKeys(hooks: KeyHooks) {
  let gAt = 0; // time of a pending "g" prefix

  const onKey = (e: KeyboardEvent) => {
    if (e.defaultPrevented || e.altKey || e.metaKey) return;
    const doc = (e.target as Node | null)?.ownerDocument ?? document;
    const inFloat = doc !== document; // the key was pressed in the floating player
    const el = doc.activeElement;
    if (e.key === 'Escape') {
      if (menus.gear || menus.ctx) return closeMenus();
      if (inFloat) return player.countdown ? cancelCountdown() : closeFloat();
      if (ui.menu) return closeMenu();
      if (ui.dialog) return; // <dialog> closes itself
      if (ui.drawer) return void (ui.drawer = false);
      if (typing(el)) return (el as HTMLElement).blur();
      if (player.countdown) return cancelCountdown();
      if (player.id && route.name !== 'watch') return close();
      return;
    }
    if (typing(el) || ui.dialog || ui.menu) return;
    // Single-key shortcuts can be switched off (You > Settings); Ctrl chords stay.
    if (!lib.settings.shortcuts && !e.ctrlKey) return;
    const k = e.key;
    const done = () => e.preventDefault();

    if (e.ctrlKey) {
      if (player.id && (k === 'ArrowLeft' || k === 'ArrowRight')) (done(), seekChapter(k === 'ArrowRight' ? 1 : -1));
      return;
    }
    if (!inFloat && k === '/') return (done(), hooks.focusSearch());
    if (!inFloat && k === '?') return (done(), openDialog('keys'));

    if (!inFloat && Date.now() - gAt < 1200) {
      gAt = 0;
      const to = { h: href.home(), s: href.feed('subscriptions'), y: href.feed('history'), l: href.feed('playlists') }[k.toLowerCase()];
      if (to) return (done(), navigate(to));
    }
    if (!inFloat && k === 'g') return void (gAt = Date.now());

    if (!player.id) return;
    // Space and arrows keep their normal job on a focused control, and arrows/Home/End
    // only drive the player while it is on screen; otherwise they scroll the page.
    const onControl = !!el && el !== doc.body && el.matches('button, a, summary, input, [role="button"], [role="tab"], [role="menuitem"]');
    // A focused slider keeps its own arrow keys, except the seek bar: there the arrows
    // jump five seconds like everywhere else.
    if (el?.matches('input[type="range"]:not(.pc-main)') && /^(Arrow|Home|End|Page)/.test(k)) return;
    const playerInView = inFloat || (route.name === 'watch' ? scrollY < innerHeight * 0.6 : false);

    const onSeekBar = !!el?.matches('.pc-main');

    if (e.shiftKey) {
      if (k === 'N') return (done(), void playNext());
      if (k === 'P') return (done(), playPrevious());
      if (k === '>') return (done(), rateBy(1));
      if (k === '<') return (done(), rateBy(-1));
      return;
    }
    switch (k) {
      case ' ':
        if (onControl) return;
      // falls through
      case 'k': return (done(), togglePlay());
      case 'j': return (done(), seekBy(-10));
      case 'l': return (done(), seekBy(10));
      case 'ArrowLeft': return (done(), seekBy(-5));
      case 'ArrowRight': return (done(), seekBy(5));
      // On the focused seek bar these never fall through to the slider's own handling.
      case 'ArrowUp': if (playerInView) (done(), volumeBy(5)); else if (onSeekBar) done(); return;
      case 'ArrowDown': if (playerInView) (done(), volumeBy(-5)); else if (onSeekBar) done(); return;
      case 'Home': if (playerInView || onSeekBar) (done(), seek(0)); return;
      case 'End': if ((playerInView || onSeekBar) && player.duration) (done(), seek(player.duration - 1)); return;
      case 'm': return (done(), void toggleMute());
      case 'c': return (done(), toggleCaptions());
      case 'f': if (!inFloat && !pip.win) (done(), hooks.fullscreen()); return;
      case 't': if (!inFloat && route.name === 'watch') (done(), toggleTheater()); return;
      case 'i': if (!inFloat && !pip.win) (done(), toggleMini()); return;
      case 'p': return (done(), toggleFloat());
      case 'a': return (done(), set('audio', !lib.settings.audio), flash(lib.settings.audio ? 'Sound only' : 'Video'));
      case ',': if (player.state === 'paused') (done(), seek(player.time - 1 / 30)); return;
      case '.': if (player.state === 'paused') (done(), seek(player.time + 1 / 30)); return;
    }
    if (/^[0-9]$/.test(k)) (done(), seekPercent(+k / 10));
  };
  handler = onKey;
  addEventListener('keydown', onKey);
  // Media keys and lock-screen controls.
  if ('mediaSession' in navigator) {
    const ms = navigator.mediaSession;
    ms.setActionHandler('play', togglePlay);
    ms.setActionHandler('pause', pause);
    ms.setActionHandler('nexttrack', () => void playNext());
    ms.setActionHandler('previoustrack', playPrevious);
    ms.setActionHandler('seekbackward', () => seekBy(-10));
    ms.setActionHandler('seekforward', () => seekBy(10));
  }
  return () => (removeEventListener('keydown', onKey), (handler = null));
}
