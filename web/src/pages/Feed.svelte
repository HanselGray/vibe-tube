<script lang="ts">
  import { LOOKS } from '../lib/skins';
  // The account-style pages, all backed by this browser's storage:
  // subscriptions feed, history, playlists, the channel list, and "You".
  import { api, type Entry } from '../lib/api.svelte';
  import { route, href } from '../lib/router.svelte';
  import { lib, set, toEntry, removeHistory, clearHistory, toggleSub, exportData, importData, toast, applyTheme, type HistoryItem, type Skin, pageTitle, art, setSkin } from '../lib/store.svelte';
  import type { MenuItem } from '../lib/ui.svelte';
  import { openDialog } from '../lib/ui.svelte';
  import Entries from '../components/Entries.svelte';
  import Card from '../components/Card.svelte';
  import Avatar from '../components/Avatar.svelte';
  import Icon from '../components/Icon.svelte';

  const TITLES: Record<string, string> = { subscriptions: 'Subscriptions', history: 'Watch history', playlists: 'Playlists', channels: 'All subscriptions', you: 'You' };

  // ---- subscriptions feed
  let feed = $state<Entry[]>([]);
  let feedLoading = $state(false);
  let feedError = $state('');
  let failed = $state(0);
  let run = 0;
  $effect(() => {
    if (route.feed !== 'subscriptions') return;
    const ids = lib.subs.map((s) => s.id).slice(0, 100);
    const mine = ++run;
    feedError = '';
    if (!ids.length) return void (feed = []);
    feedLoading = true;
    api.feed(ids)
      .then((f) => mine === run && ((feed = f.items), (failed = f.failed?.length || 0)))
      .catch((e) => mine === run && (feedError = (e as Error).message))
      .finally(() => mine === run && (feedLoading = false));
  });

  // ---- history, grouped by day
  let hq = $state('');
  const groups = $derived.by(() => {
    const q = hq.trim().toLowerCase();
    const out: { label: string; items: HistoryItem[] }[] = [];
    const day = (t: number) => new Date(t).toDateString();
    const today = day(Date.now()), yesterday = day(Date.now() - 86400000);
    for (const h of lib.history) {
      if (q && !`${h.title} ${h.author}`.toLowerCase().includes(q)) continue;
      const d = day(h.at);
      const label = d === today ? 'Today' : d === yesterday ? 'Yesterday' : new Date(h.at).toLocaleDateString(undefined, { weekday: 'long', month: 'short', day: 'numeric' });
      if (out.at(-1)?.label !== label) out.push({ label, items: [] });
      out.at(-1)!.items.push(h);
    }
    return out;
  });
  const histExtra = (e: Entry): MenuItem[] => [{ icon: 'trash', label: 'Remove from watch history', danger: true, run: () => removeHistory(e.id) }];

  // ---- backup
  let file = $state<HTMLInputElement>();
  function download() {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([exportData()], { type: 'application/json' }));
    a.download = `vibetube-backup-${new Date().toISOString().slice(0, 10)}.json`;
    a.click();
    URL.revokeObjectURL(a.href);
  }
  async function restore() {
    const f = file?.files?.[0];
    if (!f) return;
    if (f.size > 5_000_000) return toast('That file is too large to be a VibeTube backup.');
    const err = importData(await f.text());
    toast(err || 'Library restored from the backup.');
    if (file) file.value = '';
  }
</script>

<svelte:head><title>{pageTitle(TITLES[route.feed])}</title></svelte:head>

{#snippet playlistGrid(limit: number)}
  <div class="grid">
    {#each lib.lists.slice(0, limit) as l (l.id)}
      <a class="card grid plcard" href={href.playlist(l.id)} data-nav>
        <div class="thumb stack">{@html art(l.items[0]?.id || l.id, l.title)}<span class="dur">{l.items.length} videos</span></div>
        <span class="cinfo"><span class="ctitle">{l.title}</span><span class="cmeta">View full playlist</span></span>
      </a>
    {/each}
  </div>
{/snippet}

{#if route.feed === 'subscriptions'}
  <div class="pagehead"><h1>Latest</h1><a class="btn" href={href.feed('channels')} data-nav>Manage</a></div>
  {#if !lib.subs.length}
    <div class="msg"><h3>No subscriptions yet</h3><p>Open a channel and press Subscribe. New videos from your channels then show up here.</p></div>
  {:else if feedError}
    <div class="msg err"><h3>Could not load your subscriptions</h3><p>{feedError}</p></div>
  {:else}
    {#if failed}<p class="notice"><Icon name="server" size={16} /> {failed} of your channels could not be loaded just now.</p>{/if}
    <Entries items={feed} loading={feedLoading} />
  {/if}
{:else if route.feed === 'history'}
  <div class="pagehead">
    <h1>Watch history</h1>
    <label class="hsearch"><Icon name="search" size={17} /><input type="search" bind:value={hq} placeholder="Search watch history" aria-label="Search watch history" /></label>
    <label class="switch"><input type="checkbox" checked={lib.settings.pauseHistory} onchange={(e) => set('pauseHistory', e.currentTarget.checked)} /><span>Pause history</span></label>
    <button class="btn" type="button" disabled={!lib.history.length} onclick={() => confirm('Clear your whole watch history?') && (clearHistory(), toast('Watch history cleared'))}><Icon name="trash" size={18} /> Clear all</button>
  </div>
  {#each groups as g (g.label)}
    <h2 class="section">{g.label}</h2>
    <Entries items={g.items.map(toEntry)} layout="row" extra={histExtra} />
  {:else}
    <div class="msg"><h3>{hq ? 'No matches' : 'Nothing watched yet'}</h3><p>{hq ? 'No video in your history matches that.' : 'Videos you watch are listed here.'}</p></div>
  {/each}
{:else if route.feed === 'playlists'}
  <div class="pagehead"><h1>Playlists</h1><button class="btn" type="button" onclick={() => openDialog('save')}><Icon name="plus" size={18} /> New playlist</button></div>
  {@render playlistGrid(999)}
{:else if route.feed === 'channels'}
  <div class="pagehead"><h1>All subscriptions</h1></div>
  {#each lib.subs as s (s.id)}
    <div class="chan row">
      <a class="chan-link" href={href.channel(s.id)} data-nav>
        <Avatar id={s.id} title={s.title} size={64} />
        <span class="chan-info"><b class="ctitle">{s.title}</b><span class="cmeta">{s.handle || ''}</span></span>
      </a>
      <button class="btn sub on" type="button" onclick={() => (toggleSub(s), toast(`Unsubscribed from ${s.title}`, { label: 'Undo', run: () => toggleSub(s) }))}>Subscribed</button>
    </div>
  {:else}
    <div class="msg"><h3>No subscriptions yet</h3><p>Open a channel and press Subscribe.</p></div>
  {/each}
{:else}
  <div class="pagehead"><h1>You</h1></div>
  <p class="cmeta youintro">There is no sign-in. Your history, subscriptions and playlists are stored in this browser only.</p>

  <h2 class="section"><Icon name="history" size={20} /> History <a class="btn small" href={href.feed('history')} data-nav>View all</a></h2>
  {#if lib.history.length}
    <div class="shelf">{#each lib.history.slice(0, 8) as h (h.id)}<Card e={toEntry(h)} />{/each}</div>
  {:else}<p class="cmeta">Videos you watch are listed here.</p>{/if}

  <h2 class="section"><Icon name="list" size={20} /> Playlists <a class="btn small" href={href.feed('playlists')} data-nav>View all</a></h2>
  {@render playlistGrid(6)}

  <h2 class="section"><Icon name="server" size={20} /> Settings</h2>
  <div class="settings">
    <label class="switch"><input type="checkbox" checked={lib.settings.autoplay} onchange={(e) => set('autoplay', e.currentTarget.checked)} /><span>Autoplay the next video</span></label>
    <label class="switch"><input type="checkbox" checked={lib.settings.resume} onchange={(e) => set('resume', e.currentTarget.checked)} /><span>Resume videos where I left off</span></label>
    <label class="switch"><input type="checkbox" checked={lib.settings.pauseHistory} onchange={(e) => set('pauseHistory', e.currentTarget.checked)} /><span>Pause watch and search history</span></label>
    <label class="switch"><input type="checkbox" checked={lib.settings.shortcuts} onchange={(e) => set('shortcuts', e.currentTarget.checked)} /><span>Single-key keyboard shortcuts (k, j, l, m, …)</span></label>
    <label class="switch"><input type="checkbox" checked={lib.settings.effects} onchange={(e) => (set('effects', e.currentTarget.checked), applyTheme())} /><span>Moving decoration. Each special look has one you can play with: snow that piles up and snowballs, a compass needle that swings, terminal fireworks, colleagues' cell cursors. Press an empty part of the page to try it.</span></label>
    <label class="switch"><input type="checkbox" checked={lib.settings.audio} onchange={(e) => set('audio', e.currentTarget.checked)} /><span>Sound only: play the sound and show the thumbnail in place of the video</span></label>
    <label class="field">Look
      <select value={lib.settings.skin} onchange={(e) => setSkin(e.currentTarget.value as Skin)}>
        {#each LOOKS as l}<option value={l.id}>{l.label}{l.note ? ` (${l.note})` : ''}</option>{/each}
      </select>
    </label>
    <label class="field">Theme
      <select value={lib.settings.theme} onchange={(e) => (set('theme', e.currentTarget.value as 'auto'), applyTheme())}>
        <option value="auto">Match the system</option><option value="dark">Dark</option><option value="light">Light</option>
      </select>
    </label>
    <div class="plactions">
      <button class="btn" type="button" onclick={download}><Icon name="download" size={18} /> Export library</button>
      <button class="btn" type="button" onclick={() => file?.click()}><Icon name="upload" size={18} /> Import library</button>
      <input bind:this={file} type="file" accept="application/json,.json" hidden onchange={restore} />
      <button class="btn" type="button" onclick={() => openDialog('keys')}><Icon name="keyboard" size={18} /> Keyboard shortcuts</button>
    </div>
  </div>
{/if}
