<script lang="ts">
  import { untrack } from 'svelte';
  import { api, track, Pager, type Entry, type Playlist } from '../lib/api.svelte';
  import { route, href, navigate, keepState, savedState } from '../lib/router.svelte';
  import { isLocalList, listById, toggleInList, moveInList, deleteList, renameList, createList, toEntry, toSaved, toast, WATCH_LATER, LIKED, pageTitle, art } from '../lib/store.svelte';
  import { playAll, type MenuItem } from '../lib/ui.svelte';
  import Entries from '../components/Entries.svelte';
  import Icon from '../components/Icon.svelte';

  let remote = $state<Playlist | null>(null);
  let error = $state('');
  let loading = $state(false);
  let run = 0;
  const pager = new Pager<Entry>((t) => api.more('browse', t));

  const id = $derived(route.list);
  const local = $derived(isLocalList(id) ? listById(id) : undefined);
  const isLocal = $derived(isLocalList(id));
  const items = $derived(local ? local.items.map(toEntry) : pager.items);
  const title = $derived(local?.title || remote?.title || '');
  const builtin = $derived(id === WATCH_LATER || id === LIKED);

  $effect(() => {
    const pid = id;
    const mine = ++run;
    remote = null;
    error = '';
    pager.reset();
    if (isLocalList(pid)) return void (loading = false);
    const was = untrack(() => savedState<{ remote: Playlist; items: Entry[]; token: string }>('playlist'));
    if (was?.remote?.id === pid) {
      loading = false;
      remote = was.remote;
      return untrack(() => pager.reset([...was.items], was.token));
    }
    loading = true;
    track(api.playlist(pid))
      .then((p) => mine === run && ((remote = p), pager.reset(p.items, p.continuation || '')))
      .catch((e) => mine === run && (error = (e as Error).message))
      .finally(() => mine === run && (loading = false));
  });

  $effect(() => keepState('playlist', () => remote && !loading && { remote, items: [...pager.items], token: pager.token }));

  function extra(e: Entry, i: number): MenuItem[] {
    if (!local) return [];
    return [
      { icon: 'up', label: 'Move up', run: () => moveInList(id, i, i - 1) },
      { icon: 'down', label: 'Move down', run: () => moveInList(id, i, i + 1) },
      { icon: 'trash', label: `Remove from ${local.title}`, danger: true, run: () => (toggleInList(id, toSaved(e)), toast(`Removed from ${local.title}`)) }
    ];
  }
  function rename() {
    const t = prompt('Playlist name', local?.title);
    if (t) renameList(id, t);
  }
  function remove() {
    if (!confirm(`Delete the playlist “${local?.title}”?`)) return;
    deleteList(id);
    navigate(href.feed('playlists'), { replace: true });
  }
  /** Copies a remote playlist into the local library. */
  function saveCopy() {
    if (!remote) return;
    const l = createList(remote.title, pager.items.filter((e) => e.kind === 'video').map(toSaved));
    toast(`Saved ${l.items.length} videos to your playlists`, { label: 'Open', run: () => navigate(href.playlist(l.id)) });
  }
</script>

<svelte:head><title>{pageTitle(title)}</title></svelte:head>

{#if isLocal && !local}
  <div class="msg err"><h3>Playlist not found</h3><p>It may have been deleted in this browser.</p></div>
{:else if error}
  <div class="msg err"><h3>Could not load this playlist</h3><p>{error}</p></div>
{:else}
  <div class="plpage">
    <aside class="plhead">
      <div class="plart" aria-hidden="true">{@html art(items[0]?.id || id, title)}</div>
      <h1>{title || ' '}</h1>
      {#if remote?.author}
        <p>{#if remote.channelId}<a class="oname" href={href.channel(remote.channelId)} data-nav>{remote.author}</a>{:else}{remote.author}{/if}</p>
      {:else if local}<p class="cmeta">Saved in this browser</p>{/if}
      <p class="cmeta">{[local ? `${local.items.length} videos` : remote?.count, remote?.views].filter(Boolean).join(' • ')}</p>
      {#if remote?.description}<p class="cdesc">{remote.description}</p>{/if}
      <div class="plactions">
        <button class="btn primary" type="button" disabled={!items.length} onclick={() => playAll(id, items)}><Icon name="play" size={19} /> Play all</button>
        <button class="btn" type="button" disabled={items.length < 2} onclick={() => playAll(id, items, true)}><Icon name="shuffle" size={19} /> Shuffle</button>
        {#if local && !builtin}
          <button class="btn" type="button" onclick={rename}><Icon name="edit" size={18} /> Rename</button>
          <button class="btn" type="button" onclick={remove}><Icon name="trash" size={18} /> Delete</button>
        {:else if remote}
          <button class="btn" type="button" onclick={saveCopy}><Icon name="save" size={18} /> Save a copy</button>
        {/if}
      </div>
    </aside>
    <div class="plitems">
      <Entries {items} pager={local ? null : pager} {loading} layout="row" list={id} numbered {extra} skeletons={8} />
      {#if !loading && !items.length}
        <div class="msg"><h3>No videos yet</h3><p>{local ? 'Use the menu on any video to add it here.' : 'This playlist is empty.'}</p></div>
      {/if}
    </div>
  </div>
{/if}
