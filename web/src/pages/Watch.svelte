<script lang="ts">
  import { untrack, tick } from 'svelte';
  import { api, track, Pager, fmtTime, type Entry, type WatchInfo } from '../lib/api.svelte';
  import { route, href, keepState, savedState } from '../lib/router.svelte';
  import { lib, set, isSubscribed, toggleSub, inList, toggleInList, toggleDislike, toSaved, toast, LIKED, pageTitle } from '../lib/store.svelte';
  import { player, describe, chapters, chaptersFrom, seek, play } from '../player/player.svelte';
  import { openDialog, openMenu, addToQueue } from '../lib/ui.svelte';
  import Entries from '../components/Entries.svelte';
  import Avatar from '../components/Avatar.svelte';
  import Icon from '../components/Icon.svelte';
  import RichText from '../components/RichText.svelte';
  import Comments from '../components/Comments.svelte';
  import ListPanel from '../player/ListPanel.svelte';

  let info = $state<WatchInfo | null>(null);
  let error = $state('');
  let loading = $state(false);
  let expanded = $state(false);
  let descEl = $state<HTMLDivElement>();
  // Closing a long description leaves the page far below it: bring its top back into view.
  async function showLess() {
    expanded = false;
    await tick();
    const top = descEl?.getBoundingClientRect().top ?? 0;
    const header = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--header-h')) || 56;
    if (top < header) scrollTo({ top: Math.max(0, scrollY + top - header - 12) });
  }
  let run = 0;
  const related = new Pager<Entry>((t) => api.more('next', t));

  const id = $derived(route.v);
  const v = $derived(player.id === id ? player.video : null);
  const title = $derived(info?.title || v?.title || '');
  const author = $derived(info?.author || v?.author || '');
  const channelId = $derived(info?.channelId || v?.channelId || '');
  const liked = $derived(inList(LIKED, id));
  const disliked = $derived(lib.disliked.includes(id));
  const subbed = $derived(!!channelId && isSubscribed(channelId));
  const saved = $derived(() => toSaved({ id, title, author, channelId, duration: info?.duration ?? v?.duration }));

  $effect(() => {
    const vid = id;
    const mine = ++run;
    untrack(() => {
      info = null;
      error = '';
      expanded = false;
      loading = true;
      related.reset();
      chapters.list = [];
      player.upNext = null;
    });
    // Back to this video: keep the related list as far as it was loaded.
    const was = untrack(() => savedState<{ info: WatchInfo; items: Entry[]; token: string }>('watch'));
    (was?.info.id === vid ? Promise.resolve(was.info) : track(api.watch(vid)))
      .then((w) => {
        if (mine !== run) return;
        info = w;
        if (was?.info === w) related.reset([...was.items], was.token);
        else related.reset(w.related, w.relatedMore || '');
        describe({ id: vid, title: w.title, author: w.author, channelId: w.channelId, duration: w.duration });
        chapters.list = chaptersFrom(w.description || '', w.duration || 0);
        player.upNext = w.related.find((e) => e.kind === 'video' && !e.live) ?? null;
      })
      .catch((e) => mine === run && (error = (e as Error).message))
      .finally(() => mine === run && (loading = false));
  });

  $effect(() => keepState('watch', () => info && { info, items: [...related.items], token: related.token }));

  function like() {
    const on = toggleInList(LIKED, saved());
    toast(on ? 'Added to Liked videos' : 'Removed from Liked videos');
  }
  function moreMenu(e: Event) {
    openMenu(e, [
      { icon: 'queue', label: 'Add to queue', run: () => addToQueue(saved()) },
      { icon: 'repeat', label: player.loop ? 'Stop looping' : 'Loop this video', run: () => (player.loop = !player.loop) },
      { icon: 'history', label: lib.settings.resume ? 'Stop resuming where I left off' : 'Resume where I left off', run: () => set('resume', !lib.settings.resume) },
      { icon: 'keyboard', label: 'Keyboard shortcuts', run: () => openDialog('keys') }
    ]);
  }
</script>

<svelte:head><title>{pageTitle(title)}</title></svelte:head>

<div class="below">
  <h1 class="wtitle">{title || (error ? 'Video' : ' ')}</h1>

  <div class="wbar">
    <div class="owner">
      {#if channelId}
        <a href={href.channel(channelId)} data-nav tabindex="-1" aria-hidden="true"><Avatar id={channelId} title={author} size={40} /></a>
      {:else}<Avatar id={author} title={author} size={40} />{/if}
      <div class="owner-text">
        {#if channelId}<a class="oname" href={href.channel(channelId)} data-nav>{author}{#if info?.verified}<span class="vmark"><Icon name="verified" size={14} /><span class="sr-only">Verified</span></span>{/if}</a>
        {:else}<span class="oname">{author}</span>{/if}
        {#if info?.subs}<span class="cmeta">{info.subs}</span>{/if}
      </div>
      {#if channelId}
        <button class="btn sub" class:on={subbed} type="button" aria-pressed={subbed}
          onclick={() => toast(toggleSub({ id: channelId, title: author }) ? `Subscribed to ${author}` : `Unsubscribed from ${author}`)}>
          {subbed ? 'Subscribed' : 'Subscribe'}
        </button>
      {/if}
    </div>
    <div class="actions">
      <div class="seg">
        <button class="btn" class:on={liked} type="button" aria-pressed={liked} title="Like" onclick={like}><Icon name="like" size={19} /> {#if info?.likes}<span class="sr-only">Like, </span>{info.likes}{:else}Like{/if}</button>
        <button class="btn" class:on={disliked} type="button" aria-pressed={disliked} aria-label="Dislike" title="Dislike" onclick={() => toggleDislike(id)}><Icon name="dislike" size={19} /></button>
      </div>
      <button class="btn" type="button" onclick={() => openDialog('share', saved(), player.time)}><Icon name="share" size={19} /> Share</button>
      <button class="btn" type="button" onclick={() => openDialog('save', saved())}><Icon name="save" size={19} /> Save</button>
      <button class="btn icon" type="button" aria-label="More actions" aria-haspopup="menu" onclick={moreMenu}><Icon name="more" size={19} /></button>
    </div>
  </div>

  {#if error}
    <div class="msg err"><h3>Could not load the video details</h3><p>{error}</p></div>
  {:else}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="desc" class:expanded bind:this={descEl} onclick={() => !expanded && (expanded = true)}>
      <p class="dmeta">
        {#if info?.live}<span class="livepill"><Icon name="live" size={13} /> LIVE</span>{/if}
        {[info?.views, info?.date].filter(Boolean).join('  •  ') || (loading ? 'Loading…' : '')}
      </p>
      {#if info}
        <div class="dtext"><RichText text={info.description || 'No description.'} /></div>
        {#if expanded && chapters.list.length}
          <h3>Chapters</h3>
          <ol class="chapters">
            {#each chapters.list as c, i}
              {@const on = player.time >= c.t && (i === chapters.list.length - 1 || player.time < chapters.list[i + 1].t)}
              <li><button type="button" class:on onclick={(e) => (e.stopPropagation(), seek(c.t), play())}><span class="tlink">{fmtTime(c.t)}</span> {c.title}</button></li>
            {/each}
          </ol>
        {/if}
        <button class="btn link" type="button" aria-expanded={expanded} onclick={(e) => (e.stopPropagation(), expanded ? showLess() : (expanded = true))}>{expanded ? 'Show less' : '...more'}</button>
      {/if}
    </div>
    {#if info?.commentsToken}
      {#key id}<Comments token={info.commentsToken} owner={author} />{/key}
    {:else if info}
      <p class="cmeta comments-off">Comments are turned off or unavailable for this video.</p>
    {/if}
  {/if}
</div>

<aside class="side">
  {#if player.list}<ListPanel />{/if}
  <div class="side-head">
    <h2>{player.list ? 'Related' : 'Up next'}</h2>
    <label class="switch" title="When a video ends, play the next one">
      <input type="checkbox" checked={lib.settings.autoplay} onchange={(e) => set('autoplay', e.currentTarget.checked)} />
      <span>Autoplay</span>
    </label>
  </div>
  {#if error}
    <p class="cmeta">Related videos are unavailable.</p>
  {:else}
    <Entries items={related.items} pager={related} loading={loading && !related.items.length} layout="compact" skeletons={8} />
  {/if}
</aside>
