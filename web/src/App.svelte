<script lang="ts">
  import { untrack, tick } from 'svelte';
  import { route, navigate, href } from './lib/router.svelte';
  import { lib, art } from './lib/store.svelte';
  import { pip, closeFloat } from './player/pip.svelte';
  import Office from './layout/Office.svelte';
  import StatusLine from './layout/StatusLine.svelte';
  import { player, load, close, nextVideo } from './player/player.svelte';
  import { api, warm, busy } from './lib/api.svelte';
  import { installKeys } from './lib/keys';
  import Header from './layout/Header.svelte';
  import Guide from './layout/Guide.svelte';
  import Player from './player/Player.svelte';
  import Home from './pages/Home.svelte';
  import Results from './pages/Results.svelte';
  import Watch from './pages/Watch.svelte';
  import Channel from './pages/Channel.svelte';
  import PlaylistPage from './pages/PlaylistPage.svelte';
  import Feed from './pages/Feed.svelte';
  import Overlays from './layout/Overlays.svelte';
  import { syncFx } from './lib/fx';

  let header = $state<ReturnType<typeof Header>>();
  let playerEl = $state<ReturnType<typeof Player>>();

  // The URL drives the player: a watch URL loads its video; leaving the watch page
  // keeps a playing video in the miniplayer and closes a stopped one.
  $effect(() => {
    const { name, v, list, t } = route;
    untrack(() => {
      if (name === 'watch') {
        load(v, { list, t });
        // A start time applies once. Left in the URL, Back would seek there again.
        if (t) navigate(href.watch(v, { list }), { replace: true });
      }
      else if (player.id && (player.mini || pip.win || player.state === 'playing' || player.state === 'loading')) player.mini = true;
      else if (player.id) close();
    });
  });

  // After a page change, move focus to the content and tell screen readers where they are.
  let announce = $state('');
  let firstRoute = true;
  $effect(() => {
    void [route.name, route.v, route.q, route.channel, route.tab, route.list, route.feed, route.chip];
    if (firstRoute) return void (firstRoute = false);
    tick().then(() => {
      const a = document.activeElement;
      if (!a || a === document.body || !a.isConnected || a.closest('main, .guide')) document.getElementById('main')?.focus({ preventScroll: true });
      setTimeout(() => (announce = document.title), 400);
    });
  });

  // The look's code-drawn effect follows the look and the `effects` setting.
  $effect(() => void syncFx(lib.settings.skin, lib.settings.effects));
  $effect(() => installKeys({ focusSearch: () => header?.focusSearch(), fullscreen: () => playerEl?.toggleFullscreen() }));

  // Open the server's upstream connections now and whenever the tab comes back, so
  // the first search or video after a pause does not wait for a handshake.
  $effect(() => {
    warm();
    const on = () => document.visibilityState === 'visible' && warm();
    document.addEventListener('visibilitychange', on);
    return () => document.removeEventListener('visibilitychange', on);
  });

  // In the last 20 seconds of a video, fetch the next one's page so autoplay and
  // Shift+N open it without a wait.
  const nearEnd = $derived(player.duration > 60 && player.duration - player.time < 20);
  $effect(() => {
    if (!nearEnd) return;
    const next = untrack(nextVideo);
    if (next) api.watch(next.id).catch(() => {});
  });

  // The thin bar at the top of the window while a page loads. Loads that finish at once
  // never show it.
  let bar = $state<'' | 'run' | 'done'>('');
  let barTimer: ReturnType<typeof setTimeout> | undefined;
  let barSince = 0;
  $effect(() => {
    const on = busy.n > 0;
    untrack(() => {
      clearTimeout(barTimer);
      if (on) {
        if (bar !== 'run') barSince = Date.now();
        bar = 'run';
      } else if (bar === 'run') {
        bar = Date.now() - barSince > 150 ? 'done' : '';
        barTimer = setTimeout(() => (bar = ''), 450);
      }
    });
  });

  // Media-key metadata.
  $effect(() => {
    if (!('mediaSession' in navigator)) return;
    navigator.mediaSession.metadata = player.video?.title ? new MediaMetadata({ title: player.video.title, artist: player.video.author || '' }) : null;
  });
</script>

<a class="skip" href="#main">Skip to content</a>
<div class="sr-only" role="status">{announce}</div>
<div class="loadbar {bar}" aria-hidden="true"></div>
<Header bind:this={header} />
<div class="shell" class:watching={route.name === 'watch'} class:rail={!lib.settings.guide}>
  {#if lib.settings.skin === 'office'}<Office />{/if}
  {#if lib.settings.skin === 'term'}<StatusLine />{/if}
  <Guide />
  <main id="main" tabindex="-1" class:watch={route.name === 'watch'} class:theater={route.name === 'watch' && lib.settings.theater}>
    {#if !pip.win}
      <Player bind:this={playerEl} />
    {:else if route.name === 'watch'}
      <div class="phost docked away">
        <div class="player">
          {@html art(player.id, player.video?.title || '')}
          <div class="away-msg">
            <p>{pip.kind === 'pip' ? 'Playing in picture-in-picture' : 'Playing in a separate window'}</p>
            <button class="btn" type="button" onclick={closeFloat}>Bring it back</button>
          </div>
        </div>
      </div>
    {/if}
    {#if route.name === 'watch'}
      <Watch />
    {:else if route.name === 'home'}
      <Home />
    {:else if route.name === 'results'}
      <Results />
    {:else if route.name === 'channel'}
      <Channel />
    {:else if route.name === 'playlist'}
      <PlaylistPage />
    {:else if route.name === 'feed'}
      <Feed />
    {:else}
      <div class="msg"><h3>Page not found</h3><p>That address does not match anything in VibeTube.</p><a class="btn primary" href="/" data-nav>Go home</a></div>
    {/if}
  </main>
</div>
<Overlays />
