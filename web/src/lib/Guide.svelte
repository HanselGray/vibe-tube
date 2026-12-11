<script lang="ts">
  import { tick } from 'svelte';
  import { route, href } from './router.svelte';
  import { lib } from './store.svelte';
  import { ui } from './ui.svelte';
  import Icon, { type IconName } from './Icon.svelte';
  import Avatar from './Avatar.svelte';

  // The watch page and small screens show the guide as a drawer; elsewhere it is a rail.
  let narrow = $state(innerWidth < 1000);
  $effect(() => {
    const on = () => (narrow = innerWidth < 1000);
    addEventListener('resize', on);
    return () => removeEventListener('resize', on);
  });
  const overlay = $derived(route.name === 'watch' || narrow);
  $effect(() => void (ui.overlay = overlay));

  // An open drawer is modal: the page behind is inert, focus moves in, and it
  // returns to the Menu button on close.
  let nav = $state<HTMLElement>();
  $effect(() => {
    if (!(overlay && ui.drawer)) return;
    const main = document.getElementById('main');
    if (main) main.inert = true;
    tick().then(() => nav?.querySelector<HTMLElement>('a')?.focus());
    return () => {
      if (main) main.inert = false;
      if (nav?.contains(document.activeElement) || document.activeElement === document.body) document.querySelector<HTMLElement>('header.top button[aria-label="Menu"]')?.focus();
    };
  });
  const full = $derived(overlay ? ui.drawer : lib.settings.guide);
  const shown = $derived(overlay ? ui.drawer : true);

  // Any navigation closes the drawer.
  $effect(() => {
    void [route.name, route.v, route.q, route.channel, route.feed, route.list, route.chip];
    ui.drawer = false;
  });

  const main: { icon: IconName; label: string; link: string; on: boolean }[] = $derived([
    { icon: 'home', label: 'Home', link: href.home(), on: route.name === 'home' && !route.chip },
    { icon: 'subs', label: 'Subscriptions', link: href.feed('subscriptions'), on: route.feed === 'subscriptions' },
    { icon: 'user', label: 'You', link: href.feed('you'), on: route.feed === 'you' }
  ]);
  const you: { icon: IconName; label: string; link: string; on: boolean }[] = $derived([
    { icon: 'history', label: 'History', link: href.feed('history'), on: route.feed === 'history' },
    { icon: 'list', label: 'Playlists', link: href.feed('playlists'), on: route.feed === 'playlists' },
    { icon: 'clock', label: 'Watch later', link: href.playlist('WL'), on: route.name === 'playlist' && route.list === 'WL' },
    { icon: 'like', label: 'Liked videos', link: href.playlist('LL'), on: route.name === 'playlist' && route.list === 'LL' }
  ]);
  const explore: { icon: IconName; label: string; chip: string }[] = [
    { icon: 'flame', label: 'Trending', chip: 'trending' }, { icon: 'music', label: 'Music', chip: 'music' },
    { icon: 'game', label: 'Gaming', chip: 'gaming' }, { icon: 'news', label: 'News', chip: 'news' },
    { icon: 'trophy', label: 'Sports', chip: 'sports' }, { icon: 'learn', label: 'Learning', chip: 'learning' },
    { icon: 'live', label: 'Live', chip: 'live' }
  ];
</script>

{#if overlay && ui.drawer}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" onclick={() => (ui.drawer = false)}></div>
{/if}
{#if shown}
  <nav class="guide" class:full class:overlay aria-label="Main" bind:this={nav}>
    {#snippet item(icon: IconName, label: string, link: string, on: boolean)}
      <a class="gitem" class:on href={link} data-nav aria-current={on ? 'page' : undefined} title={full ? undefined : label}>
        <Icon name={icon} look={lib.settings.skin} /><span>{label}</span>
      </a>
    {/snippet}
    {#each main as m}{@render item(m.icon, m.label, m.link, m.on)}{/each}
    {#if full}
      <hr />
      <h2>You</h2>
      {#each you as m}{@render item(m.icon, m.label, m.link, m.on)}{/each}
      {#each lib.lists.filter((l) => l.id.startsWith('local-')).slice(0, 8) as l (l.id)}
        {@render item('list', l.title, href.playlist(l.id), route.name === 'playlist' && route.list === l.id)}
      {/each}
      <hr />
      <h2>Subscriptions</h2>
      {#each lib.subs.slice(0, 30) as s (s.id)}
        <a class="gitem" class:on={route.channel === s.id} href={href.channel(s.id)} data-nav>
          <Avatar id={s.id} title={s.title} size={24} /><span>{s.title}</span>
        </a>
      {:else}
        <p class="ghint">Channels you subscribe to appear here.</p>
      {/each}
      {#if lib.subs.length}{@render item('list', 'All subscriptions', href.feed('channels'), route.feed === 'channels')}{/if}
      <hr />
      <h2>Explore</h2>
      {#each explore as x}{@render item(x.icon, x.label, href.home(x.chip), route.name === 'home' && route.chip === x.chip)}{/each}
      <hr />
      <p class="ghint">VibeTube keeps your history, subscriptions and playlists in this browser only.</p>
    {:else}
      {#each you.slice(0, 2) as m}{@render item(m.icon, m.label, m.link, m.on)}{/each}
    {/if}
  </nav>
{/if}
