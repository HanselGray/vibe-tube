// App-level UI state: the one popover menu, the one dialog, and the actions that
// cards and pages share.

import type { Entry } from './api.svelte';
import type { IconName } from '../components/Icon.svelte';
import { href, navigate } from './router.svelte';
import { enqueue, toggleInList, inList, toSaved, toast, WATCH_LATER, QUEUE, type Saved } from './store.svelte';
import { player, syncLocalList, shuffleNextList } from '../player/player.svelte';

export interface MenuItem { icon: IconName; label: string; run: () => void; danger?: boolean }

export const ui = $state({
  menu: null as null | { x: number; y: number; items: MenuItem[]; anchor: HTMLElement | null },
  dialog: null as null | { name: 'share' | 'save' | 'keys' | 'settings'; video?: Saved; time?: number },
  drawer: false, // guide shown as an overlay (small screens and the watch page)
  overlay: false // true while the guide is in drawer mode
});

export function openMenu(e: Event, items: MenuItem[]) {
  e.preventDefault();
  e.stopPropagation();
  const el = e.currentTarget as HTMLElement;
  const r = el.getBoundingClientRect();
  ui.menu = { x: r.right, y: r.bottom + 4, items, anchor: el };
}
// A menu is placed once, next to its button. When the page moves under it, close it.
for (const ev of ['scroll', 'resize']) addEventListener(ev, () => ui.menu && (ui.menu = null), { passive: true });
export function closeMenu() {
  const a = ui.menu?.anchor;
  ui.menu = null;
  a?.focus?.();
}
export const openDialog = (name: NonNullable<typeof ui.dialog>['name'], video?: Saved, time?: number) => (ui.dialog = { name, video, time });
export const closeDialog = () => (ui.dialog = null);

export function addToQueue(v: Saved, next = false) {
  const added = enqueue(v, next);
  syncLocalList();
  // Starting a queue while something plays outside a list attaches the queue to it.
  if (player.id && !player.list) (player.list = QUEUE), syncLocalList();
  toast(added ? (next ? 'Playing next' : 'Added to queue') : 'Already in the queue');
}

export function videoMenu(e: Entry | Saved, extra: MenuItem[] = []): MenuItem[] {
  const v = toSaved(e);
  const later = inList(WATCH_LATER, v.id);
  return [
    { icon: 'queue', label: 'Add to queue', run: () => addToQueue(v) },
    { icon: 'next', label: 'Play next', run: () => addToQueue(v, true) },
    { icon: 'clock', label: later ? 'Remove from Watch later' : 'Save to Watch later', run: () => toast(toggleInList(WATCH_LATER, v) ? 'Saved to Watch later' : 'Removed from Watch later') },
    { icon: 'save', label: 'Save to playlist', run: () => openDialog('save', v) },
    { icon: 'share', label: 'Share', run: () => openDialog('share', v) },
    ...(v.channelId ? [{ icon: 'user' as IconName, label: 'Go to channel', run: () => navigate(href.channel(v.channelId!)) }] : []),
    ...extra
  ];
}

export async function copyText(text: string, done = 'Copied to clipboard') {
  try {
    await navigator.clipboard.writeText(text);
    toast(done);
  } catch {
    toast('Copying failed. Select the text and copy it by hand.');
  }
}

export const playAll = (listId: string, items: { id: string }[], shuffle = false) => {
  if (!items.length) return;
  // The list may be the one already playing (then setList keeps its state) or a new one.
  if (player.list === listId) player.shuffle = shuffle;
  if (shuffle) shuffleNextList();
  const first = shuffle ? items[Math.floor(Math.random() * items.length)] : items[0];
  navigate(href.watch(first.id, { list: listId }));
};
