<script lang="ts">
  import { tick } from 'svelte';
  import { fly, fade } from 'svelte/transition';
  import { route, href } from '../lib/router.svelte';
  import { lib, WORKBOOK } from '../lib/store.svelte';
  import { ui } from '../lib/ui.svelte';
  import Icon, { type IconName } from '../components/Icon.svelte';
  import Avatar from '../components/Avatar.svelte';
  import Logo from '../components/Logo.svelte';

  // Wide screens: the guide sits beside the page, full or as a rail. The watch page and
  // screens under 1000px open it as a drawer instead; from 800px up the rail stays put underneath.
  let width = $state(innerWidth);
  $effect(() => {
    const on = () => (width = innerWidth);
    addEventListener('resize', on);
    return () => removeEventListener('resize', on);
  });
  const watching = $derived(route.name === 'watch');
  const overlay = $derived(watching || width < 1000);
  $effect(() => void (ui.overlay = overlay));
  const drawer = $derived(overlay && ui.drawer);
  const docked = $derived(!overlay || (!watching && width >= 800));
  const dockedFull = $derived(!overlay && lib.settings.guide);

  // An open drawer is modal: the page behind is inert and does not scroll, focus
  // moves in, and it returns to the Menu button on close.
  let nav = $state<HTMLElement>();
  $effect(() => {
    if (!drawer) return;
    const main = document.getElementById('main');
    const root = document.documentElement;
    if (main) main.inert = true;
    root.style.overflow = 'hidden';
    tick().then(() => nav?.querySelector<HTMLElement>('.gitem')?.focus());
    return () => {
      if (main) main.inert = false;
      root.style.overflow = '';
      if (nav?.contains(document.activeElement) || document.activeElement === document.body) document.querySelector<HTMLElement>('header.top button[aria-label="Menu"]')?.focus();
    };
  });

  // The drawer slides in and out in 200 ms, as YouTube's does.
  const ms = matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 200;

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

{#snippet item(icon: IconName, label: string, link: string, on: boolean, tip: boolean)}
  <a class="gitem" class:on href={link} data-nav aria-current={on ? 'page' : undefined} title={tip ? label : undefined}>
    <Icon name={icon} size={24} look={lib.settings.skin} /><span>{label}</span>
  </a>
{/snippet}
{#snippet body(full: boolean)}
  {#each full ? main.slice(0, 2) : main as m}{@render item(m.icon, m.label, m.link, m.on, !full)}{/each}
  {#if full}
    <hr />
    <h2><a class="ghead" class:on={main[2].on} href={main[2].link} data-nav aria-current={main[2].on ? 'page' : undefined}>You <Icon name="right" size={16} /></a></h2>
    {#each you as m}{@render item(m.icon, m.label, m.link, m.on, false)}{/each}
    {#each lib.lists.filter((l) => l.id.startsWith('local-')).slice(0, 8) as l (l.id)}
      {@render item('list', l.title, href.playlist(l.id), route.name === 'playlist' && route.list === l.id, true)}
    {/each}
    <hr />
    <h2>Subscriptions</h2>
    {#each lib.subs.slice(0, 30) as s (s.id)}
      <a class="gitem" class:on={route.channel === s.id} href={href.channel(s.id)} data-nav aria-current={route.channel === s.id ? 'page' : undefined} title={s.title}>
        <Avatar id={s.id} title={s.title} size={24} /><span>{s.title}</span>
      </a>
    {:else}
      <p class="ghint">Channels you subscribe to appear here.</p>
    {/each}
    {#if lib.subs.length}{@render item('list', 'All subscriptions', href.feed('channels'), route.feed === 'channels', false)}{/if}
    <hr />
    <h2>Explore</h2>
    {#each explore as x}{@render item(x.icon, x.label, href.home(x.chip), route.name === 'home' && route.chip === x.chip, false)}{/each}
    <hr />
    <p class="ghint">VibeTube keeps your history, subscriptions and playlists in this browser only.</p>
  {:else}
    {#each you.slice(0, 2) as m}{@render item(m.icon, m.label, m.link, m.on, true)}{/each}
  {/if}
{/snippet}

{#if docked}
  <nav class="guide" class:full={dockedFull} aria-label="Main" inert={drawer}>{@render body(dockedFull)}</nav>
{/if}
{#if drawer}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" onclick={() => (ui.drawer = false)} transition:fade={{ duration: ms }}></div>
  <nav class="guide full overlay" aria-label="Main" bind:this={nav} transition:fly={{ x: -240, duration: ms, opacity: 1 }}>
    <!-- The drawer covers the page header, so it repeats the menu button and the logo in the same place. -->
    <div class="ghd">
      <button class="ibtn" type="button" onclick={() => (ui.drawer = false)} aria-label="Close menu"><Icon name="menu" /></button>
      <a class="logo" href={href.home()} data-nav aria-label="VibeTube home">
        <Logo size={32} />
        {#if lib.settings.skin === 'office'}<span class="wb">{WORKBOOK}</span>{:else}<span>Vibe<b>Tube</b></span>{/if}
      </a>
    </div>
    {@render body(true)}
  </nav>
{/if}
