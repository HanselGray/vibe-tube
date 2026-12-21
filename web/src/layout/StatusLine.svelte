<script lang="ts">
  // Terminal look: the status line of a terminal multiplexer. The session name, one
  // numbered window per main page with a star on the current one, and on the right what
  // is playing. The windows are links.
  import { href, route } from '../lib/router.svelte';
  import { player } from '../player/player.svelte';
  import { fmtTime } from '../lib/api.svelte';
  import { openDialog } from '../lib/ui.svelte';

  const wins = [
    { label: 'home', to: href.home(), on: () => route.name === 'home' },
    { label: 'subs', to: href.feed('subscriptions'), on: () => route.name === 'feed' && route.feed === 'subscriptions' },
    { label: 'history', to: href.feed('history'), on: () => route.name === 'feed' && route.feed === 'history' },
    { label: 'lists', to: href.feed('playlists'), on: () => route.name === 'feed' && route.feed === 'playlists' },
    { label: 'you', to: href.feed('you'), on: () => route.name === 'feed' && route.feed === 'you' }
  ];
</script>

<nav class="tline" aria-label="Pages">
  <span class="tl-s" aria-hidden="true">[vibetube]</span>
  {#each wins as w, n (w.label)}
    <a class="tl-w" class:on={w.on()} href={w.to} data-nav aria-current={w.on() ? 'page' : undefined}>{n}:{w.label}{w.on() ? '*' : ''}</a>
  {/each}
  <span class="tl-sp"></span>
  {#if player.id}
    <span class="tl-now" aria-hidden="true">"{player.video?.title || player.id}"</span>
    <span class="tl-seg" aria-hidden="true">{player.state === 'playing' ? '>' : '||'} {fmtTime(player.time)}/{fmtTime(player.duration)}</span>
    <span class="tl-seg" aria-hidden="true">vol {player.muted ? 'off' : player.volume + '%'}</span>
  {/if}
  <button class="tl-w" type="button" onclick={() => openDialog('keys')}>?:help</button>
</nav>
