<script lang="ts">
  // One list entry: a video, a Short, a channel or a playlist, in grid or row layout.
  import { api, metaLine, type Entry } from '../lib/api.svelte';
  import { href, route, navigate } from '../lib/router.svelte';
  import { isSubscribed, toggleSub, toast, toSaved } from '../lib/store.svelte';
  import { hint } from '../player/player.svelte';
  import { openMenu, videoMenu, type MenuItem } from '../lib/ui.svelte';
  import Thumb from './Thumb.svelte';
  import Avatar from './Avatar.svelte';
  import Icon from './Icon.svelte';

  let { e, layout = 'grid', list = '', current = false, index = 0, extra = [], desc = false }:
    { e: Entry; layout?: 'grid' | 'row' | 'compact'; list?: string; current?: boolean; index?: number; extra?: MenuItem[]; desc?: boolean } = $props();

  const isVideo = $derived(e.kind === 'video' || e.kind === 'short');
  const link = $derived(
    e.kind === 'channel' ? href.channel(e.id)
    : e.kind === 'playlist' ? (e.firstVideo ? href.watch(e.firstVideo, { list: e.id }) : href.playlist(e.id))
    : href.watch(e.id, { list })
  );
  const subbed = $derived(e.kind === 'channel' && isSubscribed(e.id));

  // Fetch the watch page's data while the pointer rests on a card, so the page is
  // ready by the click. In stream mode the stream address is resolved too.
  let warm: ReturnType<typeof setTimeout> | undefined;
  // A press or keyboard focus fetches at once: the click follows within a moment.
  function warmUp(wait = 90) {
    if (!isVideo) return;
    if (!wait) hint(toSaved(e));
    clearTimeout(warm);
    warm = setTimeout(() => {
      api.watch(e.id).catch(() => {});
      if (route.mode === 'stream') api.resolve(e.id).catch(() => {});
    }, wait);
  }
</script>

{#if e.kind === 'channel'}
  <div class="chan {layout}" data-k={e.kind + e.id}>
    <a class="chan-link" href={link} data-nav>
      <Avatar id={e.id} title={e.title} size={layout === 'grid' ? 96 : 112} />
      <span class="chan-info">
        <b class="ctitle">{e.title}{#if e.verified}<span class="vmark"><Icon name="verified" size={14} /><span class="sr-only">Verified</span></span>{/if}</b>
        <span class="cmeta">{[e.handle, e.subs].filter(Boolean).join(' • ')}</span>
        {#if e.desc && layout !== 'grid'}<span class="cdesc">{e.desc}</span>{/if}
      </span>
    </a>
    <button class="btn sub" class:on={subbed} type="button" onclick={() => toast(toggleSub(e) ? `Subscribed to ${e.title}` : `Unsubscribed from ${e.title}`)}>
      {subbed ? 'Subscribed' : 'Subscribe'}
    </button>
  </div>
{:else}
  <div class="card {layout}" class:current class:short={e.kind === 'short'} data-k={e.kind + e.id}>
    <a class="card-link" href={link} data-nav onpointerenter={() => warmUp()} onpointerleave={() => clearTimeout(warm)} onpointerdown={() => warmUp(0)} onfocus={() => warmUp(0)} aria-current={current ? 'true' : undefined}>
      {#if index > 0}<span class="idx">{current ? '▶' : index}</span>{/if}
      <Thumb id={e.kind === 'playlist' ? e.firstVideo || e.id : e.id} title={e.title} duration={e.duration} live={e.live} channel={e.channelId || e.author || ''}
        badge={e.kind === 'playlist' ? e.count || 'Playlist' : e.kind === 'short' ? 'Short' : ''} stack={e.kind === 'playlist'} />
      <span class="cinfo">
        <span class="ctitle">{e.title}</span>
        {#if layout !== 'grid'}
          {#if e.author}
            <!-- In a results row the channel name opens the channel, as on YouTube. It sits inside the video's link, so it is a click target, not a second link. -->
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
            <span class="cauthor" class:golink={layout === 'row' && !!e.channelId} onclick={(ev) => layout === 'row' && e.channelId && (ev.preventDefault(), ev.ctrlKey || ev.metaKey || ev.shiftKey ? window.open(href.channel(e.channelId), '_blank', 'noopener') : navigate(href.channel(e.channelId)))}>{e.author}{#if e.verified}<span class="vmark"><Icon name="verified" size={12} /><span class="sr-only">Verified</span></span>{/if}</span>
          {/if}
          <span class="cmeta">{e.kind === 'playlist' ? 'Playlist' : metaLine(e)}</span>
          {#if desc && e.desc}<span class="cdesc">{e.desc}</span>{/if}
        {/if}
      </span>
    </a>
    {#if layout === 'grid'}
      <div class="cbyline">
        {#if e.author}
          {#if e.channelId}
            <a class="cauthor" href={href.channel(e.channelId)} data-nav>{e.author}{#if e.verified}<span class="vmark"><Icon name="verified" size={12} /><span class="sr-only">Verified</span></span>{/if}</a>
          {:else}<span class="cauthor">{e.author}</span>{/if}
        {/if}
        <span class="cmeta">{e.kind === 'playlist' ? 'View full playlist' : metaLine(e)}</span>
      </div>
    {/if}
    {#if isVideo}
      <button class="ibtn cmenu" type="button" aria-label="More actions for {e.title}" aria-haspopup="menu" onclick={(ev) => openMenu(ev, videoMenu(e, extra))}>
        <Icon name="more" size={18} />
      </button>
    {:else if e.kind === 'playlist'}
      <a class="ibtn cmenu" href={href.playlist(e.id)} data-nav aria-label="Open playlist {e.title}" title="Open playlist"><Icon name="list" size={18} /></a>
    {/if}
  </div>
{/if}
