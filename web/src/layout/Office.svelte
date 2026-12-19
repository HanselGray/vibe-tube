<script lang="ts">
  // Office worker mode: the chrome that makes the page read as a spreadsheet. A formula
  // bar, column letters and row numbers, sheet tabs, and a status bar whose "zoom"
  // slider is the volume. All of it sits in fixed bars; the pages are unchanged.
  import { route, href } from '../lib/router.svelte';
  import { fmtTime } from '../lib/api.svelte';
  import { player, togglePlay, playNext, setVolume, expand } from '../player/player.svelte';
  import { findingOf } from '../lib/art';

  const ROW = 22;
  const COLS = Array.from({ length: 40 }, (_, i) => (i < 26 ? '' : String.fromCharCode(64 + Math.floor(i / 26))) + String.fromCharCode(65 + (i % 26)));

  let top = $state(scrollY);
  let rows = $state(Math.ceil(innerHeight / ROW) + 2);
  $effect(() => {
    let queued = false;
    const sync = () => {
      queued = false;
      top = Math.max(0, scrollY);
      rows = Math.ceil(innerHeight / ROW) + 2;
    };
    const on = () => !queued && ((queued = true), requestAnimationFrame(sync));
    addEventListener('scroll', on, { passive: true });
    addEventListener('resize', on);
    return () => (removeEventListener('scroll', on), removeEventListener('resize', on));
  });
  const first = $derived(Math.floor(top / ROW));

  const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
  // The formula bar reads like a findings tracker: every page is a lookup into it.
  const formula = $derived(
    route.name === 'watch' ? `=XLOOKUP(${q(findingOf(route.v).ref)},Findings!A:A,Findings!D:D)  →  ${player.video?.title || route.v}`
    : route.name === 'results' ? `=FILTER(Findings!A:F,ISNUMBER(SEARCH(${q(route.q)},Findings!D:D)))`
    : route.name === 'channel' ? `=FILTER(Findings!A:F,Findings!E:E=${q(route.channel)})`
    : route.name === 'playlist' ? `=Runbooks!A1:F200  (${route.list})`
    : route.name === 'feed' ? `=SORTBY(AuditLog!A:F,AuditLog!B:B,-1)  (${route.feed})`
    : `=SORTBY(Findings!A:F,Findings!C:C,-1)${route.chip ? `  (${route.chip})` : ''}`
  );
  const cell = $derived(route.name === 'watch' ? findingOf(route.v).ref : 'A1');

  // Sheet names a security team would have. The title attribute gives the real page.
  const sheets = $derived([
    { label: 'Findings', real: 'Home', link: href.home(), on: route.name === 'home' },
    { label: 'Watchlist', real: 'Subscriptions', link: href.feed('subscriptions'), on: route.feed === 'subscriptions' },
    { label: 'Audit log', real: 'History', link: href.feed('history'), on: route.feed === 'history' },
    { label: 'Runbooks', real: 'Playlists', link: href.feed('playlists'), on: route.feed === 'playlists' || route.name === 'playlist' },
    { label: 'Config', real: 'You and settings', link: href.feed('you'), on: route.feed === 'you' }
  ]);
  const done = $derived(player.duration ? Math.round((player.time / player.duration) * 100) : 0);
</script>

<div class="xl-fx" aria-hidden="true">
  <span class="xl-name">{cell}</span>
  <span class="xl-fxi">✕ ✓ <i>fx</i></span>
  <span class="xl-formula">{formula}</span>
</div>
<div class="xl-cols" aria-hidden="true"><span class="xl-corner"></span>{#each COLS as c}<span>{c}</span>{/each}</div>
<div class="xl-rows" aria-hidden="true" style:--shift="{-(top % ROW)}px">{#each Array(rows) as _, i}<span>{first + i + 1}</span>{/each}</div>

<nav class="xl-sheets" aria-label="Sheets">
  {#each sheets as s}
    <a class="xl-sheet" class:on={s.on} href={s.link} data-nav aria-current={s.on ? 'page' : undefined} aria-label={s.real} title={s.real}>{s.label}</a>
  {/each}
  <a class="xl-sheet add" href={href.feed('playlists')} data-nav aria-label="Playlists" title="Playlists">+</a>
</nav>
<div class="xl-status">
  {#if player.id}
    <button type="button" class="xl-sb" onclick={togglePlay} aria-label={player.state === 'playing' ? 'Pause' : 'Play'} title={player.state === 'playing' ? 'Pause (k)' : 'Play (k)'}>{player.state === 'playing' ? 'Scanning' : player.state === 'loading' ? 'Queued' : 'Scan paused'}</button>
    <button type="button" class="xl-sb xl-what" onclick={expand} title="Open the video">
      {player.video?.title || 'Video'}: {done}%  ({fmtTime(player.time)}{player.duration ? ` / ${fmtTime(player.duration)}` : ''})
    </button>
    <button type="button" class="xl-sb" onclick={() => void playNext()} title="Next video (Shift+N)">Next ▸</button>
  {:else}
    <span>Ready</span>
  {/if}
  <span class="xl-sp"></span>
  <span class="xl-label hide-s">Sensitivity: Internal</span>
  <label class="xl-zoom" title="Volume">
    <span aria-hidden="true">−</span>
    <input type="range" min="0" max="100" step="5" value={player.muted ? 0 : player.volume} aria-label="Volume" oninput={(e) => setVolume(+e.currentTarget.value, false)} />
    <span aria-hidden="true">+</span>
    <span class="xl-pct">{player.muted ? 0 : player.volume}%</span>
  </label>
</div>
